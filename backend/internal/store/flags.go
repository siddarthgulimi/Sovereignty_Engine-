package store

import (
	"fmt"
	"sort"
	"strings"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

const maxTimeline = 60

func (s *Store) scoreNow(appID string) float64 {
	if d := s.data[appID]; d != nil && d.latest != nil {
		return d.latest.Score
	}
	return 0
}

func addTimeline(f *m.FlagHistoryRecord, e m.TimelineEntry) {
	f.Timeline = append(f.Timeline, e)
	if len(f.Timeline) > maxTimeline {
		// keep the opening entry and the most recent history
		f.Timeline = append(f.Timeline[:1], f.Timeline[len(f.Timeline)-maxTimeline+1:]...)
	}
}

// recordHitLocked creates or updates the FlagHistoryRecord for a rule hit.
// Same rule + same subject = same flag (fingerprint), so recurrence is counted.
func (s *Store) recordHitLocked(appID string, h m.RuleHit, subjectType, subjectID, label, where, eventID string, bytes int64, at time.Time, actor string) string {
	d := s.appData(appID)
	fp := appID + "|" + h.RuleID + "|" + subjectID
	score := s.scoreNow(appID)
	if id, ok := d.fpIndex[fp]; ok {
		f := d.Flags[id]
		f.Occurrences++
		if at.After(f.LastSeen) {
			f.LastSeen = at
		}
		f.BytesInvolved += bytes
		if eventID != "" {
			f.LastEventID = eventID
		}
		f.Severity = m.MaxSeverity(f.Severity, h.Severity)
		f.RootCause, f.Evidence = h.Reason, h.Evidence
		switch f.Status {
		case "RESOLVED":
			f.Status = "OPEN"
			f.Reopened++
			f.ResolvedAt, f.ScoreAtResolve = nil, nil
			addTimeline(f, m.TimelineEntry{At: at, Action: "REOPENED", Actor: actor, Note: "the condition occurred again after resolution (regression)", Score: score})
			s.auditLocked(at, appID, actor, "flag.reopened", f.FlagID+" "+f.RuleID+" on "+f.SubjectLabel)
		case "SUPPRESSED":
			// stays suppressed; occurrences still counted
		default:
			last := f.Timeline[len(f.Timeline)-1]
			if last.Action != "RECURRED" || at.Sub(last.At) > 6*time.Hour {
				addTimeline(f, m.TimelineEntry{At: at, Action: "RECURRED", Actor: actor, Note: fmt.Sprintf("occurrence #%d", f.Occurrences), Score: score})
			} else {
				f.Timeline[len(f.Timeline)-1].Note = fmt.Sprintf("occurrence #%d", f.Occurrences)
			}
		}
		s.touch()
		return id
	}
	f := &m.FlagHistoryRecord{FlagID: NewID("flg"), AppID: appID, Fingerprint: fp, RuleID: h.RuleID, Category: h.Category, Severity: h.Severity,
		Title: h.Title, SubjectType: subjectType, SubjectID: subjectID, SubjectLabel: label, Where: where, RootCause: h.Reason,
		Remediation: h.Remedy, Evidence: h.Evidence, Status: "OPEN", FirstSeen: at, LastSeen: at, Occurrences: 1,
		BytesInvolved: bytes, LastEventID: eventID, ScoreAtOpen: score}
	addTimeline(f, m.TimelineEntry{At: at, Action: "OPENED", Actor: actor, Note: h.Reason, Score: score})
	d.Flags[f.FlagID] = f
	d.fpIndex[fp] = f.FlagID
	s.auditLocked(at, appID, actor, "flag.opened", fmt.Sprintf("%s %s [%s] %s", f.FlagID, h.RuleID, h.Severity, label))
	s.touch()
	return f.FlagID
}

func (s *Store) resolveFlagLocked(appID string, f *m.FlagHistoryRecord, at time.Time, actor, note string, auto bool) {
	f.Status = "RESOLVED"
	f.ResolvedAt, f.ResolvedBy, f.ResolutionNote = &at, actor, note
	sc := s.scoreNow(appID)
	f.ScoreAtResolve = &sc
	act := "RESOLVED"
	if auto {
		act = "AUTO_RESOLVED"
	}
	addTimeline(f, m.TimelineEntry{At: at, Action: act, Actor: actor, Note: note, Score: sc})
	s.auditLocked(at, appID, actor, "flag."+strings.ToLower(act), f.FlagID+" "+f.RuleID+": "+note)
	s.touch()
}

// SetFlagStatus changes a flag's status (ACKNOWLEDGED, RESOLVED, SUPPRESSED, OPEN).
func (s *Store) SetFlagStatus(appID, flagID, status, actor, note string) (m.FlagHistoryRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.appData(appID)
	f, ok := d.Flags[flagID]
	if !ok {
		return m.FlagHistoryRecord{}, ErrNotFound
	}
	now := s.Now()
	switch status {
	case "RESOLVED":
		if note == "" {
			note = "resolved manually"
		}
		s.resolveFlagLocked(appID, f, now, actor, note, false)
	case "ACKNOWLEDGED", "SUPPRESSED", "OPEN":
		f.Status = status
		if status == "OPEN" {
			f.ResolvedAt, f.ScoreAtResolve = nil, nil
		}
		addTimeline(f, m.TimelineEntry{At: now, Action: status, Actor: actor, Note: note, Score: s.scoreNow(appID)})
		s.auditLocked(now, appID, actor, "flag."+strings.ToLower(status), f.FlagID+" "+f.RuleID+": "+note)
	case "NOTE":
		addTimeline(f, m.TimelineEntry{At: now, Action: "NOTE", Actor: actor, Note: note})
	default:
		return m.FlagHistoryRecord{}, fmt.Errorf("unknown status %q", status)
	}
	s.touch()
	s.recomputeLocked(appID, now, false)
	return *f, nil
}

// FlagFilter selects flags for the history page.
type FlagFilter struct {
	From, To time.Time
	Severity []string
	Category []string
	Status   []string
	RuleID   string
	Subject  string
	Query    string
	Limit    int
}

func inList(list []string, v string) bool {
	if len(list) == 0 {
		return true
	}
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

// Flags returns matching flags, newest activity first.
func (s *Store) Flags(appID string, f FlagFilter) []m.FlagHistoryRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data[appID]
	if d == nil {
		return nil
	}
	q := strings.ToLower(f.Query)
	out := []m.FlagHistoryRecord{}
	for _, x := range d.Flags {
		if !f.From.IsZero() && x.LastSeen.Before(f.From) {
			continue
		}
		if !f.To.IsZero() && x.FirstSeen.After(f.To) {
			continue
		}
		if !inList(f.Severity, string(x.Severity)) || !inList(f.Category, x.Category) || !inList(f.Status, x.Status) {
			continue
		}
		if f.RuleID != "" && x.RuleID != f.RuleID {
			continue
		}
		if f.Subject != "" && x.SubjectType != f.Subject {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(x.Title+" "+x.RuleID+" "+x.SubjectLabel+" "+x.RootCause+" "+x.Where+" "+x.FlagID), q) {
			continue
		}
		c := *x
		c.Timeline = nil
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out
}

// Flag returns one flag with its full timeline and related events.
func (s *Store) Flag(appID, flagID string) (m.FlagHistoryRecord, []m.TransmissionFlagEvent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := s.data[appID]
	if d == nil {
		return m.FlagHistoryRecord{}, nil, ErrNotFound
	}
	f, ok := d.Flags[flagID]
	if !ok {
		return m.FlagHistoryRecord{}, nil, ErrNotFound
	}
	related := []m.TransmissionFlagEvent{}
	if f.SubjectType == "transmission" {
		for i := len(d.Flows) - 1; i >= 0 && len(related) < 25; i-- {
			for _, id := range d.Flows[i].FlagIDs {
				if id == flagID {
					related = append(related, d.Flows[i])
					break
				}
			}
		}
	}
	return *f, related, nil
}

// ---------------------------------------------------------------- analytics

// DayBucket is one day of flag activity.
type DayBucket struct {
	Day      string         `json:"day"`
	Opened   map[string]int `json:"opened"` // by severity
	Occurred int            `json:"occurrences"`
	Resolved int            `json:"resolved"`
	Score    *float64       `json:"score,omitempty"`
}

// RuleStat aggregates one rule.
type RuleStat struct {
	RuleID       string  `json:"rule_id"`
	Title        string  `json:"title"`
	Category     string  `json:"category"`
	Severity     string  `json:"severity"`
	Flags        int     `json:"flags"`
	Occurrences  int     `json:"occurrences"`
	Open         int     `json:"open"`
	Reopened     int     `json:"reopened"`
	AvgScoreGain float64 `json:"avg_score_gain"`
}

// Analytics is the flag-history analysis for a window.
type Analytics struct {
	From        time.Time          `json:"from"`
	To          time.Time          `json:"to"`
	Days        []DayBucket        `json:"days"`
	ByCategory  map[string]int     `json:"by_category"`
	BySeverity  map[string]int     `json:"by_severity"`
	ByStatus    map[string]int     `json:"by_status"`
	TopRules    []RuleStat         `json:"top_rules"`
	TopSubjects []map[string]any   `json:"top_subjects"`
	MTTRHours   map[string]float64 `json:"mttr_hours"` // by severity
	Total       int                `json:"total"`
	Active      int                `json:"active"`
	Resolved    int                `json:"resolved"`
	Reopened    int                `json:"reopened"`
	Occurrences int                `json:"occurrences"`
	ScoreStart  *float64           `json:"score_start,omitempty"`
	ScoreEnd    *float64           `json:"score_end,omitempty"`
}

// FlagAnalytics computes trends over [from, to].
func (s *Store) FlagAnalytics(appID string, from, to time.Time) Analytics {
	s.mu.RLock()
	defer s.mu.RUnlock()
	an := Analytics{From: from, To: to, ByCategory: map[string]int{}, BySeverity: map[string]int{}, ByStatus: map[string]int{}, MTTRHours: map[string]float64{},
		Days: []DayBucket{}, TopRules: []RuleStat{}, TopSubjects: []map[string]any{}}
	d := s.data[appID]
	if d == nil {
		return an
	}
	days := map[string]*DayBucket{}
	for t := from.UTC().Truncate(24 * time.Hour); !t.After(to); t = t.Add(24 * time.Hour) {
		k := t.Format("2006-01-02")
		days[k] = &DayBucket{Day: k, Opened: map[string]int{}}
		an.Days = append(an.Days, DayBucket{Day: k})
	}
	rules := map[string]*RuleStat{}
	subjects := map[string]map[string]any{}
	mttrSum, mttrN := map[string]float64{}, map[string]int{}
	gain := map[string][]float64{}
	for _, f := range d.Flags {
		if f.LastSeen.Before(from) || f.FirstSeen.After(to) {
			continue
		}
		an.Total++
		an.ByCategory[f.Category]++
		an.BySeverity[string(f.Severity)]++
		an.ByStatus[f.Status]++
		an.Occurrences += f.Occurrences
		an.Reopened += f.Reopened
		if f.Status == "RESOLVED" {
			an.Resolved++
		} else if f.Status != "SUPPRESSED" {
			an.Active++
		}
		for _, e := range f.Timeline {
			if e.At.Before(from) || e.At.After(to) {
				continue
			}
			b := days[e.At.UTC().Format("2006-01-02")]
			if b == nil {
				continue
			}
			switch e.Action {
			case "OPENED", "REOPENED":
				b.Opened[string(f.Severity)]++
				b.Occurred++
			case "RECURRED":
				b.Occurred++
			case "RESOLVED", "AUTO_RESOLVED":
				b.Resolved++
			}
		}
		r := rules[f.RuleID]
		if r == nil {
			r = &RuleStat{RuleID: f.RuleID, Title: f.Title, Category: f.Category, Severity: string(f.Severity)}
			rules[f.RuleID] = r
		}
		r.Flags++
		r.Occurrences += f.Occurrences
		r.Reopened += f.Reopened
		if m.Severity(r.Severity).Rank() < f.Severity.Rank() {
			r.Severity = string(f.Severity)
		}
		if f.Status == "OPEN" || f.Status == "ACKNOWLEDGED" {
			r.Open++
		}
		if f.ResolvedAt != nil {
			mttrSum[string(f.Severity)] += f.ResolvedAt.Sub(f.FirstSeen).Hours()
			mttrN[string(f.Severity)]++
			if f.ScoreAtResolve != nil {
				gain[f.RuleID] = append(gain[f.RuleID], *f.ScoreAtResolve-f.ScoreAtOpen)
			}
		}
		sk := f.SubjectType + "|" + f.SubjectID
		sub := subjects[sk]
		if sub == nil {
			sub = map[string]any{"subject_type": f.SubjectType, "subject_id": f.SubjectID, "label": f.SubjectLabel, "flags": 0, "occurrences": 0, "open": 0}
			subjects[sk] = sub
		}
		sub["flags"] = sub["flags"].(int) + 1
		sub["occurrences"] = sub["occurrences"].(int) + f.Occurrences
		if f.Status == "OPEN" || f.Status == "ACKNOWLEDGED" {
			sub["open"] = sub["open"].(int) + 1
		}
	}
	for sev, sum := range mttrSum {
		an.MTTRHours[sev] = float64(int(10*sum/float64(mttrN[sev]))) / 10
	}
	for id, g := range gain {
		t := 0.0
		for _, v := range g {
			t += v
		}
		rules[id].AvgScoreGain = float64(int(10*t/float64(len(g)))) / 10
	}
	for _, r := range rules {
		an.TopRules = append(an.TopRules, *r)
	}
	sort.Slice(an.TopRules, func(i, j int) bool { return an.TopRules[i].Occurrences > an.TopRules[j].Occurrences })
	for _, v := range subjects {
		an.TopSubjects = append(an.TopSubjects, v)
	}
	sort.Slice(an.TopSubjects, func(i, j int) bool {
		return an.TopSubjects[i]["occurrences"].(int) > an.TopSubjects[j]["occurrences"].(int)
	})
	if len(an.TopSubjects) > 10 {
		an.TopSubjects = an.TopSubjects[:10]
	}
	// daily score = last assessment of each day
	for _, as := range d.Assessments {
		if as.ComputedAt.Before(from) || as.ComputedAt.After(to) {
			continue
		}
		if b := days[as.ComputedAt.UTC().Format("2006-01-02")]; b != nil {
			sc := as.Score
			b.Score = &sc
		}
		if an.ScoreStart == nil {
			sc := as.Score
			an.ScoreStart = &sc
		}
		sc := as.Score
		an.ScoreEnd = &sc
	}
	for i := range an.Days {
		an.Days[i] = *days[an.Days[i].Day]
	}
	return an
}
