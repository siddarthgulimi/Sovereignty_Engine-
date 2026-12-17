package store

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/panaceavista/sovereignty-suite/internal/engine"
	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

var appIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,40}$`)

// DefaultPolicy returns a sensible starting policy for a jurisdiction.
func DefaultPolicy(country string) m.SovereigntyPolicy {
	p := m.SovereigntyPolicy{
		AllowedCountries: []string{country}, KeyCustody: "in_jurisdiction_kms", MinTLS: "1.2",
		RequiredTags: []string{"residency"}, SensitiveClasses: []string{"PII", "PHI", "FINANCIAL", "GOV_SECRET"},
		Enforcement: "monitor", VolumeAnomalyFactor: 4, VolumeAnomalyMinMB: 512, UntaggedHighVolumeMB: 1024,
	}
	switch country {
	case "IN":
		p.JurisdictionName, p.AllowedProviders, p.ComplianceProfile = "India", []string{"aws", "azure", "meghraj"}, []string{"DPDP-2023", "MeitY-Cloud-Empanelment"}
	case "EU":
		p.JurisdictionName, p.AllowedCountries, p.AllowedProviders, p.ComplianceProfile = "European Union", []string{"DE", "IE", "FR", "NL", "BE"}, []string{"aws", "azure"}, []string{"GDPR"}
	default:
		p.JurisdictionName, p.AllowedProviders = engine.CountryNames[country], []string{"aws", "azure", "gcp"}
	}
	return p
}

// DefaultQuota returns limits for a plan.
func DefaultQuota(plan string) m.UsageQuota {
	l := map[string]m.QuotaLimits{
		"Sandbox":    {EventsPerDay: 200, EventsPerMonth: 2000, ScanRunsPerDay: 5, FlowEvaluationsPerMonth: 2000, MaxMonitoredAssets: 5, RatePerMinute: 60},
		"Starter":    {EventsPerDay: 1000, EventsPerMonth: 15000, ScanRunsPerDay: 10, FlowEvaluationsPerMonth: 15000, MaxMonitoredAssets: 15, RatePerMinute: 120},
		"Standard":   {EventsPerDay: 5000, EventsPerMonth: 100000, ScanRunsPerDay: 48, FlowEvaluationsPerMonth: 100000, MaxMonitoredAssets: 50, RatePerMinute: 600},
		"Enterprise": {EventsPerDay: 50000, EventsPerMonth: 1000000, ScanRunsPerDay: 288, FlowEvaluationsPerMonth: 1000000, MaxMonitoredAssets: 500, RatePerMinute: 3000},
	}[plan]
	if l.EventsPerDay == 0 {
		plan, l = "Starter", m.QuotaLimits{EventsPerDay: 1000, EventsPerMonth: 15000, ScanRunsPerDay: 10, FlowEvaluationsPerMonth: 15000, MaxMonitoredAssets: 15, RatePerMinute: 120}
	}
	return m.UsageQuota{Plan: plan, Mode: "hard", Limits: l, WarningsFired: map[string]bool{}}
}

// CreateApp provisions a new app workspace and grants the creator owner access.
func (s *Store) CreateApp(actor string, a m.App) (m.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a.AppID = strings.ToLower(strings.TrimSpace(a.AppID))
	if a.AppID == "" {
		a.AppID = strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(a.AppName), "-"), "-")
	}
	if !appIDRe.MatchString(a.AppID) {
		return a, fmt.Errorf("app id must be 3-41 lowercase letters, digits or dashes")
	}
	if strings.TrimSpace(a.AppName) == "" {
		return a, fmt.Errorf("app name is required")
	}
	if _, exists := s.apps[a.AppID]; exists {
		return a, fmt.Errorf("an app with id %q already exists", a.AppID)
	}
	now := s.Now()
	a.CreatedAt, a.UpdatedAt = now, now
	if len(a.Policy.AllowedCountries) == 0 {
		a.Policy = DefaultPolicy("IN")
	}
	if a.Quota.Plan == "" {
		a.Quota = DefaultQuota("Starter")
	}
	if a.Quota.WarningsFired == nil {
		a.Quota.WarningsFired = map[string]bool{}
	}
	if a.Color == "" {
		a.Color = "#2563eb"
	}
	normApp(&a)
	s.apps[a.AppID] = &a
	s.appData(a.AppID)
	if u, ok := s.users[actor]; ok && !u.TeamAdmin {
		grant(u, a.AppID, m.RoleAppOwner, now)
	}
	s.auditLocked(now, a.AppID, actor, "app.provisioned", fmt.Sprintf("%s (%s), jurisdiction %s, plan %s", a.AppName, a.AppID, a.Policy.JurisdictionName, a.Quota.Plan))
	s.recomputeLocked(a.AppID, now, true)
	return a, nil
}

// AppPatch holds editable app spec fields.
type AppPatch struct {
	AppName     *string `json:"app_name"`
	Description *string `json:"description"`
	Owner       *string `json:"owner"`
	Team        *string `json:"team"`
	Environment *string `json:"environment"`
	AppType     *string `json:"app_type"`
	Color       *string `json:"color"`
}

// UpdateApp changes app specifications.
func (s *Store) UpdateApp(appID, actor string, p AppPatch) (m.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return m.App{}, ErrNotFound
	}
	var changed []string
	set := func(dst *string, v *string, name string) {
		if v != nil && *v != *dst {
			*dst = strings.TrimSpace(*v)
			changed = append(changed, name)
		}
	}
	set(&a.AppName, p.AppName, "app_name")
	set(&a.Description, p.Description, "description")
	set(&a.Owner, p.Owner, "owner")
	set(&a.Team, p.Team, "team")
	set(&a.Environment, p.Environment, "environment")
	set(&a.AppType, p.AppType, "app_type")
	set(&a.Color, p.Color, "color")
	if a.AppName == "" {
		return m.App{}, fmt.Errorf("app name is required")
	}
	if len(changed) > 0 {
		a.UpdatedAt = s.Now()
		s.auditLocked(a.UpdatedAt, appID, actor, "app.spec_updated", strings.Join(changed, ", "))
	}
	return *a, nil
}

// UpdatePolicy replaces the sovereignty policy and re-scores the app.
func (s *Store) UpdatePolicy(appID, actor string, p m.SovereigntyPolicy) (m.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return m.App{}, ErrNotFound
	}
	norm := func(l []string, upper bool) []string {
		var out []string
		seen := map[string]bool{}
		for _, x := range l {
			x = strings.TrimSpace(x)
			if upper {
				x = strings.ToUpper(x)
			}
			if x != "" && !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
		return out
	}
	p.AllowedCountries = norm(p.AllowedCountries, true)
	p.SensitiveClasses = norm(p.SensitiveClasses, true)
	p.AllowedProviders = norm(p.AllowedProviders, false)
	p.AllowedRegions = norm(p.AllowedRegions, false)
	p.AllowedStates = norm(p.AllowedStates, false)
	p.ApprovedProcessors = norm(p.ApprovedProcessors, false)
	p.RequiredTags = norm(p.RequiredTags, false)
	p.ComplianceProfile = norm(p.ComplianceProfile, false)
	if len(p.AllowedCountries) == 0 {
		return m.App{}, fmt.Errorf("at least one allowed country is required")
	}
	if p.Enforcement != "enforce" {
		p.Enforcement = "monitor"
	}
	if engine.TLSRank(p.MinTLS) < 1 {
		p.MinTLS = "1.2"
	}
	normPolicy(&p)
	a.Policy = p
	a.UpdatedAt = s.Now()
	s.auditLocked(a.UpdatedAt, appID, actor, "policy.updated", fmt.Sprintf("jurisdiction %s %v; providers %v; enforcement %s; min TLS %s; key custody %s",
		p.JurisdictionName, p.AllowedCountries, p.AllowedProviders, p.Enforcement, p.MinTLS, p.KeyCustody))
	s.recomputeLocked(appID, a.UpdatedAt, true)
	return *a, nil
}

// UpsertTag adds or updates a dataset tag.
func (s *Store) UpsertTag(appID, actor string, t m.DatasetTag) (m.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return m.App{}, ErrNotFound
	}
	engine.NormalizeATAG(appID, a.Policy, &t)
	if probs := engine.ValidateATAG(t); len(probs) > 0 {
		return m.App{}, fmt.Errorf("invalid ATAG: %s", strings.Join(probs, "; "))
	}
	t.UpdatedAt = s.Now()
	for i := range a.Tags {
		if a.Tags[i].Tag == t.Tag {
			t.CreatedAt = a.Tags[i].CreatedAt
			t.ATagID = a.Tags[i].ATagID
			a.Tags[i] = t
			s.auditLocked(s.Now(), appID, actor, "atag.updated", atagSummary(t))
			s.rescanTaggedLocked(a, t.Tag, actor)
			return *a, nil
		}
	}
	t.CreatedAt = s.Now()
	a.Tags = append(a.Tags, t)
	s.auditLocked(t.CreatedAt, appID, actor, "atag.created", atagSummary(t))
	s.rescanTaggedLocked(a, t.Tag, actor)
	return *a, nil
}

// DeleteTag removes a tag.
func (s *Store) DeleteTag(appID, actor, tag string) (m.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return m.App{}, ErrNotFound
	}
	for i := range a.Tags {
		if a.Tags[i].Tag == tag {
			a.Tags = append(a.Tags[:i], a.Tags[i+1:]...)
			s.auditLocked(s.Now(), appID, actor, "atag.deleted", tag)
			return *a, nil
		}
	}
	return m.App{}, ErrNotFound
}

// ---------------------------------------------------------------- overview

// Overview is the home dashboard payload for one app.
type Overview struct {
	App        m.App                   `json:"app"`
	Assessment m.SovereigntyAssessment `json:"assessment"`
	Previous   *float64                `json:"previous_score,omitempty"` // 7 days ago
	Quota      []QuotaStatus           `json:"quota"`
	QuotaMode  string                  `json:"quota_mode"`
	QuotaPlan  string                  `json:"quota_plan"`
	FlowDays   []map[string]any        `json:"flow_days"`
	TopFlags   []m.FlagHistoryRecord   `json:"top_flags"`
	OpenBySev  map[string]int          `json:"open_by_severity"`
	TopRoutes  []map[string]any        `json:"top_routes"`
	Trend      []map[string]any        `json:"trend"`
	LastScan   *ScanRun                `json:"last_scan,omitempty"`
	LiveFeed   bool                    `json:"live_feed"`
}

// Overview builds the dashboard payload.
func (s *Store) Overview(appID string) (Overview, error) {
	as, err := s.Assessment(appID, false)
	if err != nil {
		return Overview{}, err
	}
	q, uq, _ := s.QuotaView(appID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	a := s.apps[appID]
	d := s.data[appID]
	now := s.Now()
	ov := Overview{App: *a, Assessment: as, Quota: q, QuotaMode: uq.Mode, QuotaPlan: uq.Plan, OpenBySev: map[string]int{}, LiveFeed: s.live[appID] != nil,
		FlowDays: []map[string]any{}, TopFlags: []m.FlagHistoryRecord{}, TopRoutes: []map[string]any{}, Trend: []map[string]any{}}
	// flows per day, 14 days
	days := map[string]map[string]any{}
	var order []string
	for i := 13; i >= 0; i-- {
		k := now.UTC().AddDate(0, 0, -i).Format("2006-01-02")
		days[k] = map[string]any{"day": k, "compliant": 0, "flagged": 0, "blocked": 0, "bytes": int64(0)}
		order = append(order, k)
	}
	routes := map[string]map[string]any{}
	cut := now.Add(-14 * 24 * time.Hour)
	for i := len(d.Flows) - 1; i >= 0; i-- {
		f := d.Flows[i]
		if f.Event.Timestamp.Before(cut) {
			break
		}
		b := days[f.Event.Timestamp.UTC().Format("2006-01-02")]
		if b == nil {
			continue
		}
		b[strings.ToLower(f.Verdict)] = b[strings.ToLower(f.Verdict)].(int) + 1
		b["bytes"] = b["bytes"].(int64) + f.Event.Bytes
		if len(f.Hits) > 0 {
			k := engine.RouteKey(f.Event.Source, f.Event.Dest)
			r := routes[k]
			if r == nil {
				r = map[string]any{"route": k, "from": f.Event.Source.Label, "to": f.Event.Dest.Label, "count": 0, "severity": string(m.SevNone)}
				routes[k] = r
			}
			r["count"] = r["count"].(int) + 1
			r["severity"] = string(m.MaxSeverity(m.Severity(r["severity"].(string)), f.MaxSeverity))
		}
	}
	for _, k := range order {
		ov.FlowDays = append(ov.FlowDays, days[k])
	}
	for _, r := range routes {
		ov.TopRoutes = append(ov.TopRoutes, r)
	}
	sort.Slice(ov.TopRoutes, func(i, j int) bool { return ov.TopRoutes[i]["count"].(int) > ov.TopRoutes[j]["count"].(int) })
	if len(ov.TopRoutes) > 5 {
		ov.TopRoutes = ov.TopRoutes[:5]
	}
	open := []m.FlagHistoryRecord{}
	for _, f := range d.Flags {
		if f.Status == "OPEN" || f.Status == "ACKNOWLEDGED" {
			ov.OpenBySev[string(f.Severity)]++
			c := *f
			c.Timeline = nil
			open = append(open, c)
		}
	}
	sort.Slice(open, func(i, j int) bool {
		if open[i].Severity.Rank() != open[j].Severity.Rank() {
			return open[i].Severity.Rank() > open[j].Severity.Rank()
		}
		return open[i].LastSeen.After(open[j].LastSeen)
	})
	if len(open) > 6 {
		open = open[:6]
	}
	ov.TopFlags = open
	// trend: last score per day for 30 days, plus score 7 days ago
	trend := map[string]float64{}
	weekAgo := now.Add(-7 * 24 * time.Hour)
	for _, x := range d.Assessments {
		if x.ComputedAt.After(now.Add(-30 * 24 * time.Hour)) {
			trend[x.ComputedAt.UTC().Format("2006-01-02")] = x.Score
		}
		if !x.ComputedAt.After(weekAgo) {
			v := x.Score
			ov.Previous = &v
		}
	}
	for i := 29; i >= 0; i-- {
		k := now.UTC().AddDate(0, 0, -i).Format("2006-01-02")
		if v, ok := trend[k]; ok {
			ov.Trend = append(ov.Trend, map[string]any{"day": k, "score": v})
		}
	}
	if n := len(d.ScanRuns); n > 0 {
		r := d.ScanRuns[n-1]
		ov.LastScan = &r
	}
	return ov, nil
}

// AdminOverview summarises every app for team admins.
func (s *Store) AdminOverview() []map[string]any {
	var out []map[string]any
	for _, a := range s.Apps() {
		as, _ := s.Assessment(a.AppID, false)
		q, _, _ := s.QuotaView(a.AppID)
		worst := 0.0
		for _, x := range q {
			if x.Counter != CRate && x.Percent > worst {
				worst = x.Percent
			}
		}
		out = append(out, map[string]any{"app": a, "score": as.Score, "tier": as.Tier, "tier_label": as.TierLabel, "stats": as.Stats, "quota": q, "worst_quota_percent": worst})
	}
	return out
}

func atagSummary(t m.DatasetTag) string {
	return fmt.Sprintf("%s (%s) %s origin=%s allowed=%s clouds=%s enc=%t kms=%t", t.Tag, t.ATagID, t.DataClass, t.OriginJurisdiction,
		strings.Join(t.AllowedJurisdictions, ","), strings.Join(t.AllowedClouds, ","), t.RequiresEncryptionInTransit, t.RequiresSovereignKMS)
}
