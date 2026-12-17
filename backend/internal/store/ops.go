package store

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/panaceavista/sovereignty-suite/internal/engine"
	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

const windowDays = 7

// ---------------------------------------------------------------- transmissions

// IngestTransmissions meters, evaluates and records a batch of events for one app.
// Hard quota: events beyond the limit are rejected (returned in rejected).
func (s *Store) IngestTransmissions(appID string, evs []m.TransmissionEvent, principal string) (accepted []m.TransmissionFlagEvent, qerr *QuotaError, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return nil, nil, ErrNotFound
	}
	now := s.Now()
	for _, ev := range evs {
		over, qe := s.consumeLocked(a, []string{CEventsDay, CEventsMonth, CFlowEvals}, 1, principal, now)
		if qe != nil {
			qerr = qe
			break
		}
		r := s.ingestLocked(a, ev, principal, now)
		r.OverQuota = over
		accepted = append(accepted, r)
	}
	if len(accepted) > 0 {
		s.recomputeLocked(appID, now, false)
	}
	return accepted, qerr, nil
}

// ingestLocked evaluates one event and records flags (no quota, no recompute).
func (s *Store) ingestLocked(a *m.App, ev m.TransmissionEvent, principal string, now time.Time) m.TransmissionFlagEvent {
	d := s.appData(a.AppID)
	if ev.EventID == "" {
		ev.EventID = NewID("tx")
	}
	ev.AppID = a.AppID
	if ev.Timestamp.IsZero() {
		ev.Timestamp = now
	}
	if ev.Reporter == "" {
		ev.Reporter = principal
	}
	if ev.Packets == 0 && ev.Bytes > 0 {
		ev.Packets = ev.Bytes/1400 + 1
	}
	inheritATAGLocked(d, &ev)
	r := engine.EvaluateTransmission(a.Policy, a.Tags, ev, routeHistory{d}, ev.Timestamp)
	normFlow(&r)
	route := engine.RouteKey(r.Event.Source, r.Event.Dest)
	where := r.Event.Source.Label + " → " + r.Event.Dest.Label
	label := route
	if r.Event.DatasetTag != "" {
		label = route + " [" + r.Event.DatasetTag + "]"
	}
	for _, h := range r.Hits {
		subject := route + "|" + r.Event.DatasetTag
		id := s.recordHitLocked(a.AppID, h, "transmission", subject, label, where, r.Event.EventID, r.Event.Bytes, ev.Timestamp, principal)
		r.FlagIDs = append(r.FlagIDs, id)
	}
	// route memory for downgrade / volume baselines
	if r.Event.TLSVersion != "" && r.Event.Encrypted {
		d.RouteTLS[route] = r.Event.TLSVersion
	}
	rb := append(d.RouteBytes[route], r.Event.Bytes)
	if len(rb) > routeSamples {
		rb = rb[len(rb)-routeSamples:]
	}
	d.RouteBytes[route] = rb
	d.Flows = append(d.Flows, r)
	if len(d.Flows) > maxFlowsPerApp {
		d.Flows = d.Flows[len(d.Flows)-maxFlowsPerApp:]
	}
	if r.Verdict == "BLOCKED" {
		s.auditLocked(ev.Timestamp, a.AppID, principal, "transmission.blocked", fmt.Sprintf("%s %s (%s)", r.Event.EventID, route, r.MaxSeverity))
	}
	s.touch()
	return r
}

// TxFilter selects transmissions.
type TxFilter struct {
	Verdict  []string
	Severity []string
	RuleID   string
	Category string
	Query    string
	From, To time.Time
	Limit    int
	Offset   int
}

// TxPage is a page of transmissions.
type TxPage struct {
	Total int                       `json:"total"`
	Items []m.TransmissionFlagEvent `json:"items"`
	Stats map[string]int            `json:"stats"`
}

// Transmissions lists evaluated transmissions, newest first, without traces.
func (s *Store) Transmissions(appID string, f TxFilter) TxPage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	page := TxPage{Stats: map[string]int{}, Items: []m.TransmissionFlagEvent{}}
	d := s.data[appID]
	if d == nil {
		return page
	}
	q := strings.ToLower(f.Query)
	for i := len(d.Flows) - 1; i >= 0; i-- {
		x := d.Flows[i]
		t := x.Event.Timestamp
		if !f.From.IsZero() && t.Before(f.From) || !f.To.IsZero() && t.After(f.To) {
			continue
		}
		page.Stats[x.Verdict]++
		page.Stats["all"]++
		if !inList(f.Verdict, x.Verdict) {
			continue
		}
		if len(f.Severity) > 0 && !inList(f.Severity, string(x.MaxSeverity)) {
			continue
		}
		if f.RuleID != "" || f.Category != "" {
			found := false
			for _, h := range x.Hits {
				if (f.RuleID == "" || h.RuleID == f.RuleID) && (f.Category == "" || h.Category == f.Category) {
					found = true
				}
			}
			if !found {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(x.Event.EventID + " " + x.Event.Source.Label + " " + x.Event.Dest.Label + " " + x.Event.Dest.Endpoint + " " + x.Event.DatasetTag + " " + x.Event.Protocol + " " + x.Event.Kind)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		page.Total++
		if page.Total > f.Offset && len(page.Items) < f.Limit {
			c := x
			c.Trace = nil
			page.Items = append(page.Items, c)
		}
	}
	return page
}

// Transmission returns one evaluated event with its full trace.
func (s *Store) Transmission(appID, id string) (m.TransmissionFlagEvent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data[appID]
	if d == nil {
		return m.TransmissionFlagEvent{}, ErrNotFound
	}
	for i := len(d.Flows) - 1; i >= 0; i-- {
		if d.Flows[i].Event.EventID == id {
			return d.Flows[i], nil
		}
	}
	return m.TransmissionFlagEvent{}, ErrNotFound
}

// ---------------------------------------------------------------- storage

// UpsertAsset adds or updates storage metadata. New assets count against max_monitored_assets.
func (s *Store) UpsertAsset(appID string, as m.StorageAsset, principal string) (m.StorageAsset, *QuotaError, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return as, nil, ErrNotFound
	}
	d := s.appData(appID)
	now := s.Now()
	if as.Name == "" || as.Provider == "" || as.Region == "" {
		return as, nil, fmt.Errorf("name, provider and region are required")
	}
	if as.AssetID == "" {
		as.AssetID = NewID("ast")
	}
	as.AppID = appID
	as.UpdatedAt = now
	if as.Source == "" {
		as.Source = "connector:" + principal
	}
	if _, exists := d.Assets[as.AssetID]; !exists {
		if _, qe := s.consumeLocked(a, []string{CAssets, CEventsDay, CEventsMonth}, 1, principal, now); qe != nil {
			return as, qe, nil
		}
		s.auditLocked(now, appID, principal, "storage.asset_added", as.Name+" ("+as.Provider+":"+as.Region+")")
	} else {
		if _, qe := s.consumeLocked(a, []string{CEventsDay, CEventsMonth}, 1, principal, now); qe != nil {
			return as, qe, nil
		}
		as.LastAuditID = d.Assets[as.AssetID].LastAuditID
	}
	normAsset(&as)
	c := as
	d.Assets[as.AssetID] = &c
	s.touch()
	return as, nil, nil
}

// DeleteAsset stops monitoring an asset (frees a monitored-asset slot).
func (s *Store) DeleteAsset(appID, assetID, principal string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return ErrNotFound
	}
	d := s.appData(appID)
	as, ok := d.Assets[assetID]
	if !ok {
		return ErrNotFound
	}
	delete(d.Assets, assetID)
	if a.Quota.Usage.MonitoredAssets > 0 {
		a.Quota.Usage.MonitoredAssets--
	}
	now := s.Now()
	for _, f := range d.Flags {
		if f.SubjectType == "storage" && f.SubjectID == assetID && f.Status != "RESOLVED" {
			s.resolveFlagLocked(appID, f, now, principal, "asset removed from monitoring", true)
		}
	}
	s.auditLocked(now, appID, principal, "storage.asset_removed", as.Name)
	s.recomputeLocked(appID, now, true)
	return nil
}

// RunScan audits assets (all when ids is empty). One run = one scan-quota unit.
func (s *Store) RunScan(appID string, ids []string, principal string) (ScanRun, []m.StorageAssetAudit, *QuotaError, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return ScanRun{}, nil, nil, ErrNotFound
	}
	now := s.Now()
	if _, qe := s.consumeLocked(a, []string{CScansDay}, 1, principal, now); qe != nil {
		return ScanRun{}, nil, qe, nil
	}
	run, audits := s.scanLocked(a, ids, principal, now)
	s.recomputeLocked(appID, now, true)
	return run, audits, nil, nil
}

func (s *Store) scanLocked(a *m.App, ids []string, principal string, now time.Time) (ScanRun, []m.StorageAssetAudit) {
	d := s.appData(a.AppID)
	run := ScanRun{ID: NewID("scan"), At: now, By: principal}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	keys := make([]string, 0, len(d.Assets))
	for k := range d.Assets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var audits []m.StorageAssetAudit
	for _, k := range keys {
		as := d.Assets[k]
		if len(ids) > 0 && !want[as.AssetID] {
			continue
		}
		au := engine.AuditStorage(a.Policy, a.Tags, *as, run.ID, now)
		au.AuditID = NewID("aud")
		where := engine.ProviderName(as.Provider) + " " + as.Region
		for _, c := range au.Checks {
			fp := a.AppID + "|" + c.CheckID + "|" + as.AssetID
			if c.Status == "pass" {
				if id, ok := d.fpIndex[fp]; ok {
					f := d.Flags[id]
					if f.Status == "OPEN" || f.Status == "ACKNOWLEDGED" {
						s.resolveFlagLocked(a.AppID, f, now, principal, "storage rescan "+run.ID+" passed: "+c.Detail, true)
						run.Resolved++
					}
				}
				continue
			}
			before := len(d.Flags)
			s.recordHitLocked(a.AppID, m.RuleHit{RuleID: c.CheckID, Category: c.Category, Severity: c.Severity, Title: c.Title + " — failed",
				Reason: c.Detail, Evidence: c.Evidence, Remedy: c.Remediation}, "storage", as.AssetID, as.Name, where, au.AuditID, 0, now, principal)
			if len(d.Flags) > before {
				run.Opened++
			}
		}
		as.LastAuditID = au.AuditID
		list := append(d.Audits[as.AssetID], au)
		if len(list) > maxAuditsPerAsset {
			list = list[len(list)-maxAuditsPerAsset:]
		}
		d.Audits[as.AssetID] = list
		audits = append(audits, au)
		run.Assets++
		if au.Verdict == "SECURE" {
			run.Secure++
		} else {
			run.Insecure++
		}
	}
	d.ScanRuns = append(d.ScanRuns, run)
	if len(d.ScanRuns) > 200 {
		d.ScanRuns = d.ScanRuns[len(d.ScanRuns)-200:]
	}
	s.auditLocked(now, a.AppID, principal, "storage.scan", fmt.Sprintf("%s: %d assets, %d SECURE, %d INSECURE, %d flags opened, %d resolved", run.ID, run.Assets, run.Secure, run.Insecure, run.Opened, run.Resolved))
	s.touch()
	return run, audits
}

// RemediateAsset applies recommended fixes (simulated change), then rescans that asset.
func (s *Store) RemediateAsset(appID, assetID string, checks []string, principal string) (m.StorageAsset, []string, *QuotaError, error) {
	s.mu.Lock()
	a, ok := s.apps[appID]
	if !ok {
		s.mu.Unlock()
		return m.StorageAsset{}, nil, nil, ErrNotFound
	}
	d := s.appData(appID)
	as, ok := d.Assets[assetID]
	if !ok {
		s.mu.Unlock()
		return m.StorageAsset{}, nil, nil, ErrNotFound
	}
	fixed, done := engine.RemediateAsset(a.Policy, a.Tags, *as, checks)
	fixed.UpdatedAt = s.Now()
	normAsset(&fixed)
	*as = fixed
	s.auditLocked(s.Now(), appID, principal, "storage.remediated", fmt.Sprintf("%s: applied %s", as.Name, strings.Join(done, ", ")))
	s.touch()
	s.mu.Unlock()
	_, _, qe, err := s.RunScan(appID, []string{assetID}, principal)
	return fixed, done, qe, err
}

// AssetView is an asset with its latest verdict.
type AssetView struct {
	Asset m.StorageAsset       `json:"asset"`
	Audit *m.StorageAssetAudit `json:"audit,omitempty"`
	Open  int                  `json:"open_flags"`
}

// Assets lists assets with their latest audit.
func (s *Store) Assets(appID string) []AssetView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data[appID]
	if d == nil {
		return nil
	}
	open := map[string]int{}
	for _, f := range d.Flags {
		if f.SubjectType == "storage" && (f.Status == "OPEN" || f.Status == "ACKNOWLEDGED") {
			open[f.SubjectID]++
		}
	}
	out := []AssetView{}
	for _, as := range d.Assets {
		v := AssetView{Asset: *as, Open: open[as.AssetID]}
		if l := d.Audits[as.AssetID]; len(l) > 0 {
			au := l[len(l)-1]
			v.Audit = &au
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		si, sj := 0, 0
		if out[i].Audit != nil {
			si = out[i].Audit.PostureScore
		}
		if out[j].Audit != nil {
			sj = out[j].Audit.PostureScore
		}
		if si != sj {
			return si < sj
		}
		return out[i].Asset.Name < out[j].Asset.Name
	})
	return out
}

// Asset returns one asset with its audit history (newest first).
func (s *Store) Asset(appID, id string) (m.StorageAsset, []m.StorageAssetAudit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data[appID]
	if d == nil {
		return m.StorageAsset{}, nil, ErrNotFound
	}
	as, ok := d.Assets[id]
	if !ok {
		return m.StorageAsset{}, nil, ErrNotFound
	}
	l := d.Audits[id]
	out := make([]m.StorageAssetAudit, 0, len(l))
	for i := len(l) - 1; i >= 0; i-- {
		out = append(out, l[i])
	}
	return *as, out, nil
}

// ScanRuns returns recent runs, newest first.
func (s *Store) ScanRuns(appID string) []ScanRun {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data[appID]
	if d == nil {
		return nil
	}
	out := make([]ScanRun, 0, len(d.ScanRuns))
	for i := len(d.ScanRuns) - 1; i >= 0; i-- {
		out = append(out, d.ScanRuns[i])
	}
	return out
}

// ---------------------------------------------------------------- assessment

func (s *Store) assessInputLocked(appID string, now time.Time) engine.AssessInput {
	a := s.apps[appID]
	d := s.appData(appID)
	in := engine.AssessInput{App: *a, Audits: map[string]m.StorageAssetAudit{}, Now: now, Window: windowDays}
	for _, as := range d.Assets {
		in.Assets = append(in.Assets, *as)
		if l := d.Audits[as.AssetID]; len(l) > 0 {
			in.Audits[as.AssetID] = l[len(l)-1]
		}
	}
	sort.Slice(in.Assets, func(i, j int) bool { return in.Assets[i].AssetID < in.Assets[j].AssetID })
	cut := now.Add(-windowDays * 24 * time.Hour)
	for i := len(d.Flows) - 1; i >= 0; i-- {
		t := d.Flows[i].Event.Timestamp
		if t.Before(cut) {
			break
		}
		if !t.After(now) {
			in.Flows = append(in.Flows, d.Flows[i])
		}
	}
	for _, f := range d.Flags {
		if (f.Status == "OPEN" || f.Status == "ACKNOWLEDGED") && f.SubjectType != "quota" && !f.FirstSeen.After(now) {
			in.OpenFlags = append(in.OpenFlags, *f)
		}
	}
	return in
}

// recomputeLocked recalculates the Degree of Sovereignty; a snapshot is kept
// when the score moved by >= 0.5, an hour passed, or force is set.
func (s *Store) recomputeLocked(appID string, now time.Time, force bool) m.SovereigntyAssessment {
	d := s.appData(appID)
	as := engine.Assess(s.assessInputLocked(appID, now))
	as.AssessmentID = NewID("asm")
	keep := force || d.latest == nil
	if !keep {
		diff := as.Score - d.latest.Score
		if diff < 0 {
			diff = -diff
		}
		keep = diff >= 0.5 || now.Sub(d.latest.ComputedAt) >= time.Hour
	}
	if keep {
		d.Assessments = append(d.Assessments, as)
		if len(d.Assessments) > maxAssessmentsPerApp {
			d.Assessments = d.Assessments[len(d.Assessments)-maxAssessmentsPerApp:]
		}
		if d.latest != nil && d.latest.Tier != as.Tier {
			s.auditLocked(now, appID, "engine", "assessment.tier_changed", fmt.Sprintf("%s → %s (%.1f → %.1f)", d.latest.Tier, as.Tier, d.latest.Score, as.Score))
		}
		s.touch()
	}
	d.latest = &as
	return as
}

// Assessment recomputes and returns the current assessment.
func (s *Store) Assessment(appID string, force bool) (m.SovereigntyAssessment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.apps[appID]; !ok {
		return m.SovereigntyAssessment{}, ErrNotFound
	}
	return s.recomputeLocked(appID, s.Now(), force), nil
}

// AssessmentHistory returns assessments since a time (one per hour max for charts).
func (s *Store) AssessmentHistory(appID string, since time.Time) []m.SovereigntyAssessment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data[appID]
	if d == nil {
		return nil
	}
	out := []m.SovereigntyAssessment{}
	lastHour := ""
	for _, a := range d.Assessments {
		if a.ComputedAt.Before(since) {
			continue
		}
		h := a.ComputedAt.UTC().Format("2006-01-02T15")
		c := a
		c.Reasons = nil
		if h == lastHour && len(out) > 0 {
			out[len(out)-1] = c
			continue
		}
		lastHour = h
		out = append(out, c)
	}
	return out
}

// inheritATAGLocked propagates an asset's ATAG to a flow that names the asset
// it was read from (source_asset) but carries no tag of its own. It also fills
// the source endpoint from the asset's location when the connector left it out.
func inheritATAGLocked(d *AppData, ev *m.TransmissionEvent) {
	if ev.SourceAsset == "" {
		return
	}
	var as *m.StorageAsset
	if x, ok := d.Assets[ev.SourceAsset]; ok {
		as = x
	} else {
		for _, x := range d.Assets {
			if strings.EqualFold(x.Name, ev.SourceAsset) {
				as = x
				break
			}
		}
	}
	if as == nil {
		return
	}
	ev.SourceAsset = as.AssetID
	if ev.Source.Provider == "" && ev.Source.Endpoint == "" {
		ev.Source = m.Endpoint{Provider: as.Provider, Region: as.Region}
	}
	if ev.DatasetTag == "" && as.DatasetTag != "" {
		ev.DatasetTag, ev.ATAGInherited = as.DatasetTag, true
	}
}

// PrepareEvent applies ATAG inheritance for a dry run (no state change).
func (s *Store) PrepareEvent(appID string, ev *m.TransmissionEvent) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if d := s.data[appID]; d != nil && d.Assets != nil {
		inheritATAGLocked(d, ev)
	}
}

// rescanTaggedLocked re-audits every asset carrying an ATAG after the ATAG
// changes, so violations appear (or resolve) immediately. It is not metered.
func (s *Store) rescanTaggedLocked(a *m.App, tag, actor string) {
	d := s.appData(a.AppID)
	var ids []string
	for id, as := range d.Assets {
		if strings.EqualFold(as.DatasetTag, tag) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		s.recomputeLocked(a.AppID, s.Now(), true)
		return
	}
	s.scanLocked(a, ids, actor, s.Now())
	s.recomputeLocked(a.AppID, s.Now(), true)
}
