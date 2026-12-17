package store

import (
	"fmt"
	"math"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// Counter names used by quota checks, events and the UI.
const (
	CEventsDay   = "events_per_day"
	CEventsMonth = "events_per_month"
	CScansDay    = "scan_runs_per_day"
	CFlowEvals   = "flow_evaluations_per_month"
	CAssets      = "max_monitored_assets"
	CRate        = "rate_per_minute"
)

// CounterLabel gives each counter a human label.
var CounterLabel = map[string]string{
	CEventsDay: "Telemetry events today", CEventsMonth: "Telemetry events this month", CScansDay: "Storage scan runs today",
	CFlowEvals: "Flow evaluations this month", CAssets: "Monitored storage assets", CRate: "Requests per minute",
}

type bucket struct {
	tokens float64
	last   time.Time
}

// rollLocked resets day/month counters when the UTC window changes, and
// resolves quota flags for the window that ended.
func (s *Store) rollLocked(a *m.App, now time.Time) {
	u := &a.Quota.Usage
	day, month := now.UTC().Format("2006-01-02"), now.UTC().Format("2006-01")
	rolled := []string{}
	if u.DayKey != day {
		u.DayKey, u.EventsToday, u.ScanRunsToday = day, 0, 0
		rolled = append(rolled, CEventsDay, CScansDay)
	}
	if u.MonthKey != month {
		u.MonthKey, u.EventsMonth, u.FlowEvalsMonth = month, 0, 0
		rolled = append(rolled, CEventsMonth, CFlowEvals)
	}
	if len(rolled) > 0 {
		d := s.appData(a.AppID)
		for _, c := range rolled {
			for _, f := range d.Flags {
				if f.SubjectType == "quota" && f.SubjectID == c && (f.Status == "OPEN" || f.Status == "ACKNOWLEDGED") {
					s.resolveFlagLocked(a.AppID, f, now, "system", "quota window reset", true)
				}
			}
		}
	}
}

func (s *Store) counterValues(a *m.App, c string) (used, limit int) {
	u, l := a.Quota.Usage, a.Quota.Limits
	switch c {
	case CEventsDay:
		return u.EventsToday, l.EventsPerDay
	case CEventsMonth:
		return u.EventsMonth, l.EventsPerMonth
	case CScansDay:
		return u.ScanRunsToday, l.ScanRunsPerDay
	case CFlowEvals:
		return u.FlowEvalsMonth, l.FlowEvaluationsPerMonth
	case CAssets:
		return u.MonitoredAssets, l.MaxMonitoredAssets
	}
	return 0, 0
}

func (s *Store) bump(a *m.App, c string, n int) {
	u := &a.Quota.Usage
	switch c {
	case CEventsDay:
		u.EventsToday += n
	case CEventsMonth:
		u.EventsMonth += n
	case CScansDay:
		u.ScanRunsToday += n
	case CFlowEvals:
		u.FlowEvalsMonth += n
	case CAssets:
		u.MonitoredAssets += n
	}
}

func resetTime(c string, now time.Time) time.Time {
	n := now.UTC()
	switch c {
	case CEventsDay, CScansDay:
		return time.Date(n.Year(), n.Month(), n.Day()+1, 0, 0, 0, 0, time.UTC)
	case CEventsMonth, CFlowEvals:
		return time.Date(n.Year(), n.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	case CRate:
		return n.Add(time.Minute)
	}
	return time.Time{}
}

func (s *Store) quotaEventLocked(a *m.App, now time.Time, counter, kind string, used, limit int, principal, msg string) {
	ev := m.QuotaEvent{At: now, Counter: counter, Kind: kind, Used: used, Limit: limit, Message: msg, Principal: principal}
	a.Quota.Events = append(a.Quota.Events, ev)
	if n := len(a.Quota.Events); n > 300 {
		a.Quota.Events = a.Quota.Events[n-300:]
	}
	s.auditLocked(now, a.AppID, principal, "quota."+kind, fmt.Sprintf("%s: %d/%d — %s", counter, used, limit, msg))
}

// consumeLocked meters n units on each counter. In hard mode, an exceeded
// counter rejects the whole operation; in soft mode it is allowed and the
// overage recorded. Threshold warnings fire once per window at 80/95/100%.
func (s *Store) consumeLocked(a *m.App, counters []string, n int, principal string, now time.Time) (overQuota bool, qerr *QuotaError) {
	s.rollLocked(a, now)
	if a.Quota.WarningsFired == nil {
		a.Quota.WarningsFired = map[string]bool{}
	}
	// rate limit (token bucket, refills continuously)
	if rate := a.Quota.Limits.RatePerMinute; rate > 0 {
		b := s.buckets[a.AppID]
		if b == nil {
			b = &bucket{tokens: float64(rate), last: now}
			s.buckets[a.AppID] = b
		}
		b.tokens = math.Min(float64(rate), b.tokens+now.Sub(b.last).Minutes()*float64(rate))
		b.last = now
		if b.tokens < float64(n) {
			a.Quota.Usage.RejectedTotal += n
			msg := fmt.Sprintf("rate limit of %d requests/minute reached", rate)
			if a.Quota.Mode == "hard" {
				s.quotaEventLocked(a, now, CRate, "rate_limited", rate, rate, principal, msg+"; request rejected")
				return false, &QuotaError{Counter: CRate, Used: rate, Limit: rate, ResetsAt: resetTime(CRate, now), Message: msg}
			}
			overQuota = true
		} else {
			b.tokens -= float64(n)
		}
	}
	for _, c := range counters {
		used, limit := s.counterValues(a, c)
		if limit > 0 && used+n > limit {
			if a.Quota.Mode == "hard" {
				a.Quota.Usage.RejectedTotal += n
				msg := fmt.Sprintf("%s exhausted (%d/%d); rejected until %s UTC", CounterLabel[c], used, limit, resetTime(c, now).Format("02 Jan 15:04"))
				key := c + ":" + a.Quota.Usage.DayKey + ":rejected"
				if !a.Quota.WarningsFired[key] { // log the first rejection per day in detail, count the rest
					a.Quota.WarningsFired[key] = true
					s.quotaEventLocked(a, now, c, "rejected", used, limit, principal, msg)
				}
				return false, &QuotaError{Counter: c, Used: used, Limit: limit, ResetsAt: resetTime(c, now), Message: msg}
			}
			overQuota = true
			key := c + ":" + a.Quota.Usage.DayKey + ":overage"
			if !a.Quota.WarningsFired[key] {
				a.Quota.WarningsFired[key] = true
				s.quotaEventLocked(a, now, c, "overage", used, limit, principal,
					fmt.Sprintf("%s is over its soft limit (%d/%d); usage continues and is recorded as overage", CounterLabel[c], used, limit))
			}
		}
	}
	for _, c := range counters {
		before, limit := s.counterValues(a, c)
		s.bump(a, c, n)
		after := before + n
		if limit <= 0 {
			continue
		}
		if after > limit {
			a.Quota.Usage.OverageTotal += n
		}
		for _, th := range []int{80, 95, 100} {
			lim := int(math.Ceil(float64(limit) * float64(th) / 100))
			if before < lim && after >= lim {
				period := a.Quota.Usage.MonthKey
				if c == CEventsDay || c == CScansDay {
					period = a.Quota.Usage.DayKey
				}
				key := fmt.Sprintf("%s:%s:%d", c, period, th)
				if a.Quota.WarningsFired[key] {
					continue
				}
				a.Quota.WarningsFired[key] = true
				kind := fmt.Sprintf("warning_%d", th)
				sev := m.SevMedium
				msg := fmt.Sprintf("%s reached %d%% of quota (%d/%d)", CounterLabel[c], th, after, limit)
				if th == 95 {
					sev = m.SevHigh
				}
				if th == 100 {
					kind, sev = "exhausted", m.SevHigh
					if a.Quota.Mode == "hard" {
						msg += "; further requests will be rejected"
					} else {
						msg += "; soft limit, further usage is recorded as overage"
					}
				}
				s.quotaEventLocked(a, now, c, kind, after, limit, principal, msg)
				s.recordHitLocked(a.AppID, m.RuleHit{RuleID: fmt.Sprintf("QTA-%03d", th), Category: "QUOTA", Severity: sev,
					Title: fmt.Sprintf("Usage quota %d%% reached", th), Reason: msg,
					Evidence: map[string]string{"counter": c, "used": fmt.Sprint(after), "limit": fmt.Sprint(limit), "mode": a.Quota.Mode},
					Remedy:   "Reduce ingestion volume, or ask a team admin to raise the plan limit."},
					"quota", c, CounterLabel[c], "Quota "+c, "", 0, now, principal)
			}
		}
	}
	return overQuota, nil
}

// QuotaStatus is the UI view of one counter.
type QuotaStatus struct {
	Counter  string    `json:"counter"`
	Label    string    `json:"label"`
	Used     int       `json:"used"`
	Limit    int       `json:"limit"`
	Percent  float64   `json:"percent"`
	Level    string    `json:"level"` // ok | warn | critical | exhausted
	ResetsAt time.Time `json:"resets_at,omitempty"`
}

// QuotaView returns all counters for an app (rolling windows first).
func (s *Store) QuotaView(appID string) ([]QuotaStatus, m.UsageQuota, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return nil, m.UsageQuota{}, ErrNotFound
	}
	now := s.Now()
	s.rollLocked(a, now)
	var out []QuotaStatus
	for _, c := range []string{CEventsMonth, CEventsDay, CFlowEvals, CScansDay, CAssets} {
		used, limit := s.counterValues(a, c)
		q := QuotaStatus{Counter: c, Label: CounterLabel[c], Used: used, Limit: limit, ResetsAt: resetTime(c, now)}
		if limit > 0 {
			q.Percent = math.Round(1000*float64(used)/float64(limit)) / 10
		}
		switch {
		case limit > 0 && used >= limit:
			q.Level = "exhausted"
		case q.Percent >= 95:
			q.Level = "critical"
		case q.Percent >= 80:
			q.Level = "warn"
		default:
			q.Level = "ok"
		}
		out = append(out, q)
	}
	rate := QuotaStatus{Counter: CRate, Label: CounterLabel[CRate], Limit: a.Quota.Limits.RatePerMinute, Level: "ok"}
	if b := s.buckets[appID]; b != nil && rate.Limit > 0 {
		tokens := math.Min(float64(rate.Limit), b.tokens+now.Sub(b.last).Minutes()*float64(rate.Limit))
		rate.Used = rate.Limit - int(tokens)
		rate.Percent = math.Round(1000*float64(rate.Used)/float64(rate.Limit)) / 10
	}
	out = append(out, rate)
	return out, a.Quota, nil
}

// SetQuota changes limits/mode (team admin).
func (s *Store) SetQuota(appID, actor, plan, mode string, l m.QuotaLimits) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.apps[appID]
	if !ok {
		return ErrNotFound
	}
	if mode != "hard" && mode != "soft" {
		return fmt.Errorf("mode must be hard or soft")
	}
	if l.EventsPerDay < 0 || l.EventsPerMonth < 0 || l.ScanRunsPerDay < 0 || l.FlowEvaluationsPerMonth < 0 || l.MaxMonitoredAssets < 0 || l.RatePerMinute < 0 {
		return fmt.Errorf("limits cannot be negative")
	}
	old := a.Quota.Limits
	a.Quota.Plan, a.Quota.Mode, a.Quota.Limits = plan, mode, l
	// thresholds re-arm for counters whose limit changed
	for k := range a.Quota.WarningsFired {
		delete(a.Quota.WarningsFired, k)
	}
	delete(s.buckets, appID)
	s.quotaEventLocked(a, s.Now(), "all", "limit_changed", 0, 0, actor,
		fmt.Sprintf("plan %s, mode %s; events/month %d→%d, events/day %d→%d, scans/day %d→%d, flow evals/month %d→%d, assets %d→%d, rate/min %d→%d",
			plan, mode, old.EventsPerMonth, l.EventsPerMonth, old.EventsPerDay, l.EventsPerDay, old.ScanRunsPerDay, l.ScanRunsPerDay,
			old.FlowEvaluationsPerMonth, l.FlowEvaluationsPerMonth, old.MaxMonitoredAssets, l.MaxMonitoredAssets, old.RatePerMinute, l.RatePerMinute))
	return nil
}
