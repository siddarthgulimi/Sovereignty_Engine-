package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/panaceavista/sovereignty-suite/internal/engine"
	m "github.com/panaceavista/sovereignty-suite/internal/model"
	"github.com/panaceavista/sovereignty-suite/internal/store"
)

// ---------------------------------------------------------------- auth

func (s *Server) demoUsers(w http.ResponseWriter, r *http.Request) {
	type du struct {
		Username string   `json:"username"`
		Password string   `json:"password"`
		Display  string   `json:"display"`
		Access   []string `json:"access"`
	}
	var out []du
	for _, d := range store.DemoUsers {
		var acc []string
		if d.Admin {
			acc = []string{"all apps (team admin)"}
		}
		for app, role := range d.Grants {
			acc = append(acc, app+" ("+string(role)+")")
		}
		out = append(out, du{d.Username, d.Password, d.Display, acc})
	}
	writeJSON(w, 200, out)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Username string `json:"username"`
		Password string `json:"password"`
		AppID    string `json:"app_id"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, 400, err.Error())
		return
	}
	res, err := s.S.Login(b.Username, b.Password, b.AppID)
	if err != nil {
		fail(w, 401, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: res.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 12 * 3600})
	se, u, _ := s.S.SessionFor(res.Token)
	writeJSON(w, 200, s.meBody(se, u))
}

func (s *Server) meBody(se *store.Session, u *m.User) map[string]any {
	type appRef struct {
		AppID   string              `json:"app_id"`
		AppName string              `json:"app_name"`
		Env     string              `json:"environment"`
		Color   string              `json:"color"`
		Role    m.Role              `json:"role"`
		Jur     string              `json:"jurisdiction"`
		Plan    string              `json:"plan"`
		Quota   []store.QuotaStatus `json:"quota"`
		Score   float64             `json:"score"`
		Tier    string              `json:"tier"`
	}
	var apps []appRef
	for _, a := range s.S.Apps() {
		role := store.RoleFor(u, a.AppID)
		if role == "" {
			continue
		}
		q, _, _ := s.S.QuotaView(a.AppID)
		as, _ := s.S.Assessment(a.AppID, false)
		apps = append(apps, appRef{a.AppID, a.AppName, a.Environment, a.Color, role, a.Policy.JurisdictionName, a.Quota.Plan, q, as.Score, as.Tier})
	}
	cu := *u
	cu.Salt, cu.Hash = "", ""
	return map[string]any{"user": cu, "active_app": se.AppID, "role": store.RoleFor(u, se.AppID), "csrf": se.CSRF, "apps": apps, "version": s.Version}
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, c *ctx) {
	if c.session == nil {
		writeJSON(w, 200, map[string]any{"key": c.key, "app_id": c.appID})
		return
	}
	writeJSON(w, 200, s.meBody(c.session, c.user))
}

func (s *Server) switchApp(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct {
		AppID string `json:"app_id"`
	}
	if err := readJSON(r, &b); err != nil || c.session == nil {
		fail(w, 400, "app_id required")
		return
	}
	if err := s.S.SwitchApp(c.token, b.AppID); err != nil {
		failErr(w, err)
		return
	}
	se, u, _ := s.S.SessionFor(c.token)
	writeJSON(w, 200, s.meBody(se, u))
}

func (s *Server) password(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct{ Current, New string }
	if err := readJSON(r, &b); err != nil || c.user == nil {
		fail(w, 400, "invalid request")
		return
	}
	if err := s.S.ChangePassword(c.user.Username, b.Current, b.New); err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- apps

func (s *Server) listApps(w http.ResponseWriter, r *http.Request, c *ctx) {
	if c.user == nil {
		a, _ := s.S.App(c.appID)
		writeJSON(w, 200, []m.App{redact(a)})
		return
	}
	var out []m.App
	for _, a := range s.S.Apps() {
		if store.RoleFor(c.user, a.AppID) != "" {
			out = append(out, redact(a))
		}
	}
	writeJSON(w, 200, out)
}

func redact(a m.App) m.App {
	keys := make([]m.AppWorkspaceCredential, len(a.Keys))
	for i, k := range a.Keys {
		k.SecretHash = ""
		keys[i] = k
	}
	a.Keys = keys
	return a
}

func (s *Server) createApp(w http.ResponseWriter, r *http.Request, c *ctx) {
	if c.user == nil {
		fail(w, 403, "API keys cannot provision apps")
		return
	}
	canProvision := c.user.TeamAdmin
	for _, g := range c.user.Grants {
		if g.Role == m.RoleAppOwner && !g.Revoked {
			canProvision = true
		}
	}
	if !canProvision {
		fail(w, 403, "only team admins and app owners can provision new app workspaces")
		return
	}
	var b struct {
		AppID        string `json:"app_id"`
		AppName      string `json:"app_name"`
		Description  string `json:"description"`
		Team         string `json:"team"`
		Environment  string `json:"environment"`
		AppType      string `json:"app_type"`
		Jurisdiction string `json:"jurisdiction"` // IN, EU, US ...
		Plan         string `json:"plan"`
		Color        string `json:"color"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, 400, err.Error())
		return
	}
	plan := b.Plan
	if !c.user.TeamAdmin {
		plan = "Starter" // owners get a starter plan; admins can raise it
	}
	a := m.App{AppID: b.AppID, AppName: b.AppName, Description: b.Description, Owner: c.user.Username, Team: b.Team, Environment: b.Environment,
		AppType: b.AppType, Color: b.Color, Policy: store.DefaultPolicy(strings.ToUpper(nzs(b.Jurisdiction, "IN"))), Quota: store.DefaultQuota(plan)}
	created, err := s.S.CreateApp(c.user.Username, a)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	_, secret, _ := s.S.CreateKey(created.AppID, c.user.Username, "default-ingest", m.CredIngestKey)
	created, _ = s.S.App(created.AppID)
	writeJSON(w, 201, map[string]any{"app": redact(created), "ingest_key": secret})
}

func nzs(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request, c *ctx) {
	a, err := s.S.App(c.appID)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"app": redact(a), "role": c.role, "can": map[string]bool{
		"configure": c.can("configure"), "keys": c.can("keys"), "quota": c.can("quota"), "scan": c.can("scan"), "triage": c.can("triage"), "simulate": c.can("simulate"), "admin": c.can("admin")}})
}

func (s *Server) updateSpec(w http.ResponseWriter, r *http.Request, c *ctx) {
	var p store.AppPatch
	if err := readJSON(r, &p); err != nil {
		fail(w, 400, err.Error())
		return
	}
	a, err := s.S.UpdateApp(c.appID, c.principal, p)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, redact(a))
}

func (s *Server) updatePolicy(w http.ResponseWriter, r *http.Request, c *ctx) {
	var p m.SovereigntyPolicy
	if err := readJSON(r, &p); err != nil {
		fail(w, 400, err.Error())
		return
	}
	a, err := s.S.UpdatePolicy(c.appID, c.principal, p)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, redact(a))
}

func (s *Server) upsertTag(w http.ResponseWriter, r *http.Request, c *ctx) {
	var t m.DatasetTag
	if err := readJSON(r, &t); err != nil {
		fail(w, 400, err.Error())
		return
	}
	a, err := s.S.UpsertTag(c.appID, c.principal, t)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, redact(a))
}

func (s *Server) deleteTag(w http.ResponseWriter, r *http.Request, c *ctx) {
	a, err := s.S.DeleteTag(c.appID, c.principal, r.PathValue("tag"))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, redact(a))
}

func (s *Server) createKey(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct {
		Label string `json:"label"`
		Kind  string `json:"kind"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, 400, err.Error())
		return
	}
	k, secret, err := s.S.CreateKey(c.appID, c.principal, b.Label, m.CredentialKind(b.Kind))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"key": k, "secret": secret, "note": "Copy the secret now; it is stored only as a hash and cannot be shown again."})
}

func (s *Server) revokeKey(w http.ResponseWriter, r *http.Request, c *ctx) {
	if err := s.S.RevokeKey(c.appID, c.principal, r.PathValue("id")); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) quota(w http.ResponseWriter, r *http.Request, c *ctx) {
	st, q, err := s.S.QuotaView(c.appID)
	if err != nil {
		failErr(w, err)
		return
	}
	ev := q.Events
	rev := make([]m.QuotaEvent, 0, len(ev))
	for i := len(ev) - 1; i >= 0; i-- {
		rev = append(rev, ev[i])
	}
	writeJSON(w, 200, map[string]any{"counters": st, "plan": q.Plan, "mode": q.Mode, "limits": q.Limits, "usage": q.Usage, "events": rev, "can_edit": c.can("quota")})
}

func (s *Server) setQuota(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct {
		Plan   string        `json:"plan"`
		Mode   string        `json:"mode"`
		Limits m.QuotaLimits `json:"limits"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := s.S.SetQuota(c.appID, c.principal, b.Plan, b.Mode, b.Limits); err != nil {
		failErr(w, err)
		return
	}
	s.quota(w, r, c)
}

// ---------------------------------------------------------------- engine

func (s *Server) overview(w http.ResponseWriter, r *http.Request, c *ctx) {
	ov, err := s.S.Overview(c.appID)
	if err != nil {
		failErr(w, err)
		return
	}
	ov.App = redact(ov.App)
	writeJSON(w, 200, ov)
}

func (s *Server) assessment(w http.ResponseWriter, r *http.Request, c *ctx) {
	a, err := s.S.Assessment(c.appID, r.URL.Query().Get("force") == "1")
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, a)
}

func (s *Server) assessmentHistory(w http.ResponseWriter, r *http.Request, c *ctx) {
	days := atoi(r.URL.Query().Get("days"), 30)
	writeJSON(w, 200, s.S.AssessmentHistory(c.appID, time.Now().AddDate(0, 0, -days)))
}

func (s *Server) transmissions(w http.ResponseWriter, r *http.Request, c *ctx) {
	q := r.URL.Query()
	f := store.TxFilter{Verdict: splitQ(r, "verdict"), Severity: splitQ(r, "severity"), RuleID: q.Get("rule"), Category: q.Get("category"),
		Query: q.Get("q"), From: parseTime(q.Get("from")), To: parseTime(q.Get("to")), Limit: atoi(q.Get("limit"), 50), Offset: atoi(q.Get("offset"), 0)}
	if f.Limit > 500 {
		f.Limit = 500
	}
	if !f.To.IsZero() && len(q.Get("to")) == 10 {
		f.To = f.To.Add(24*time.Hour - time.Second)
	}
	writeJSON(w, 200, s.S.Transmissions(c.appID, f))
}

func (s *Server) transmission(w http.ResponseWriter, r *http.Request, c *ctx) {
	t, err := s.S.Transmission(c.appID, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, t)
}

// ingest accepts one event or an array of events.
func (s *Server) ingest(w http.ResponseWriter, r *http.Request, c *ctx) {
	var evs []m.TransmissionEvent
	var one m.TransmissionEvent
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if strings.HasPrefix(strings.TrimSpace(string(body)), "[") {
		if err := json.Unmarshal(body, &evs); err != nil {
			fail(w, 400, err.Error())
			return
		}
	} else {
		if err := json.Unmarshal(body, &one); err != nil {
			fail(w, 400, err.Error())
			return
		}
		evs = []m.TransmissionEvent{one}
	}
	if len(evs) == 0 || len(evs) > 1000 {
		fail(w, 400, "send between 1 and 1000 events")
		return
	}
	for i := range evs {
		evs[i].Simulated = false
		if evs[i].Source.Provider == "" && evs[i].Source.Endpoint == "" || evs[i].Dest.Provider == "" && evs[i].Dest.Endpoint == "" {
			fail(w, 400, fmt.Sprintf("event %d: source and destination need a provider+region or an endpoint", i))
			return
		}
	}
	acc, qe, err := s.S.IngestTransmissions(c.appID, evs, c.principal)
	if err != nil {
		failErr(w, err)
		return
	}
	if qe != nil && len(acc) == 0 {
		quotaFail(w, qe)
		return
	}
	writeJSON(w, 200, map[string]any{"accepted": len(acc), "rejected": len(evs) - len(acc), "results": acc, "quota_error": qe})
}

// dryRun evaluates events against the policy without recording or metering them.
func (s *Server) dryRun(w http.ResponseWriter, r *http.Request, c *ctx) {
	var ev m.TransmissionEvent
	if err := readJSON(r, &ev); err != nil {
		fail(w, 400, err.Error())
		return
	}
	a, err := s.S.App(c.appID)
	if err != nil {
		failErr(w, err)
		return
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}
	s.S.PrepareEvent(c.appID, &ev)
	writeJSON(w, 200, engine.EvaluateTransmission(a.Policy, a.Tags, ev, nil, time.Now()))
}

func (s *Server) storage(w http.ResponseWriter, r *http.Request, c *ctx) {
	writeJSON(w, 200, s.S.Assets(c.appID))
}

func (s *Server) scanRuns(w http.ResponseWriter, r *http.Request, c *ctx) {
	writeJSON(w, 200, s.S.ScanRuns(c.appID))
}

func (s *Server) storageAsset(w http.ResponseWriter, r *http.Request, c *ctx) {
	a, audits, err := s.S.Asset(c.appID, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	flags := s.S.Flags(c.appID, store.FlagFilter{Subject: "storage"})
	var mine []m.FlagHistoryRecord
	for _, f := range flags {
		if f.SubjectID == a.AssetID {
			mine = append(mine, f)
		}
	}
	writeJSON(w, 200, map[string]any{"asset": a, "audits": audits, "flags": mine})
}

func (s *Server) upsertAsset(w http.ResponseWriter, r *http.Request, c *ctx) {
	var a m.StorageAsset
	if err := readJSON(r, &a); err != nil {
		fail(w, 400, err.Error())
		return
	}
	out, qe, err := s.S.UpsertAsset(c.appID, a, c.principal)
	if err != nil {
		failErr(w, err)
		return
	}
	if qe != nil {
		quotaFail(w, qe)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) deleteAsset(w http.ResponseWriter, r *http.Request, c *ctx) {
	if err := s.S.DeleteAsset(c.appID, r.PathValue("id"), c.principal); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) scan(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct {
		AssetIDs []string `json:"asset_ids"`
	}
	readJSON(r, &b)
	run, audits, qe, err := s.S.RunScan(c.appID, b.AssetIDs, c.principal)
	if err != nil {
		failErr(w, err)
		return
	}
	if qe != nil {
		quotaFail(w, qe)
		return
	}
	writeJSON(w, 200, map[string]any{"run": run, "audits": audits})
}

func (s *Server) remediate(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct {
		Checks []string `json:"checks"`
	}
	readJSON(r, &b)
	a, done, qe, err := s.S.RemediateAsset(c.appID, r.PathValue("id"), b.Checks, c.principal)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"asset": a, "applied": done, "quota_error": qe})
}

func (s *Server) flags(w http.ResponseWriter, r *http.Request, c *ctx) {
	q := r.URL.Query()
	f := store.FlagFilter{From: parseTime(q.Get("from")), To: parseTime(q.Get("to")), Severity: splitQ(r, "severity"), Category: splitQ(r, "category"),
		Status: splitQ(r, "status"), RuleID: q.Get("rule"), Subject: q.Get("subject"), Query: q.Get("q"), Limit: atoi(q.Get("limit"), 500)}
	if !f.To.IsZero() && len(q.Get("to")) == 10 {
		f.To = f.To.Add(24*time.Hour - time.Second)
	}
	writeJSON(w, 200, s.S.Flags(c.appID, f))
}

func (s *Server) flagAnalytics(w http.ResponseWriter, r *http.Request, c *ctx) {
	q := r.URL.Query()
	to := parseTime(q.Get("to"))
	if to.IsZero() {
		to = time.Now()
	} else if len(q.Get("to")) == 10 {
		to = to.Add(24*time.Hour - time.Second)
	}
	from := parseTime(q.Get("from"))
	if from.IsZero() {
		from = to.AddDate(0, 0, -atoi(q.Get("days"), 30))
	}
	writeJSON(w, 200, s.S.FlagAnalytics(c.appID, from, to))
}

func (s *Server) flag(w http.ResponseWriter, r *http.Request, c *ctx) {
	f, related, err := s.S.Flag(c.appID, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"flag": f, "related": related, "rule": engine.RuleByID(f.RuleID)})
}

func (s *Server) flagStatus(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, 400, err.Error())
		return
	}
	f, err := s.S.SetFlagStatus(c.appID, r.PathValue("id"), strings.ToUpper(b.Status), c.principal, b.Note)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, f)
}

func (s *Server) auditList(w http.ResponseWriter, r *http.Request, c *ctx) {
	writeJSON(w, 200, s.S.AuditEntries(c.appID, r.URL.Query().Get("action"), atoi(r.URL.Query().Get("limit"), 200)))
}

func (s *Server) catalog(w http.ResponseWriter, r *http.Request, c *ctx) {
	writeJSON(w, 200, map[string]any{"providers": engine.Providers, "regions": engine.Regions, "third_parties": engine.ThirdParties, "countries": engine.CountryNames})
}

func (s *Server) scenarios(w http.ResponseWriter, r *http.Request, c *ctx) {
	writeJSON(w, 200, map[string]any{"scenarios": s.S.Scenarios(c.appID), "live_feed": s.S.LiveFeedOn(c.appID)})
}

func (s *Server) runScenario(w http.ResponseWriter, r *http.Request, c *ctx) {
	res, err := s.S.RunScenario(c.appID, r.PathValue("id"), c.principal)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) liveFeed(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct {
		On      bool `json:"on"`
		Seconds int  `json:"seconds"`
	}
	readJSON(r, &b)
	if err := s.S.SetLiveFeed(c.appID, c.principal, b.On, time.Duration(b.Seconds)*time.Second); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"live_feed": s.S.LiveFeedOn(c.appID)})
}

func (s *Server) upsertUser(w http.ResponseWriter, r *http.Request, c *ctx) {
	var b struct {
		Username string            `json:"username"`
		Display  string            `json:"display_name"`
		Password string            `json:"password"`
		Admin    bool              `json:"team_admin"`
		Grants   map[string]m.Role `json:"grants"`
	}
	if err := readJSON(r, &b); err != nil {
		fail(w, 400, err.Error())
		return
	}
	for app, role := range b.Grants {
		if role.Rank() == 0 || role == m.RoleTeamAdmin {
			fail(w, 400, "invalid role for "+app)
			return
		}
	}
	if err := s.S.UpsertUser(c.principal, b.Username, b.Display, b.Password, b.Admin, b.Grants); err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, s.S.Users())
}

// export downloads flags or transmissions as CSV for the active app.
func (s *Server) export(w http.ResponseWriter, r *http.Request, c *ctx) {
	kind := r.URL.Query().Get("kind")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s-%s.csv"`, c.appID, kind, time.Now().Format("20060102-1504")))
	cw := csv.NewWriter(w)
	defer cw.Flush()
	switch kind {
	case "transmissions":
		cw.Write([]string{"event_id", "timestamp", "verdict", "max_severity", "kind", "source", "destination", "destination_country", "protocol", "tls", "bytes", "dataset_tag", "data_class", "rules"})
		p := s.S.Transmissions(c.appID, store.TxFilter{Limit: 100000})
		for _, t := range p.Items {
			var rules []string
			for _, h := range t.Hits {
				rules = append(rules, h.RuleID)
			}
			cw.Write([]string{t.Event.EventID, t.Event.Timestamp.UTC().Format(time.RFC3339), t.Verdict, string(t.MaxSeverity), t.Event.Kind,
				t.Event.Source.Label, nzs(t.Event.Dest.Label, t.Event.Dest.Endpoint), t.Event.Dest.Country, t.Event.Protocol, t.Event.TLSVersion,
				fmt.Sprint(t.Event.Bytes), t.Event.DatasetTag, t.Event.DataClass, strings.Join(rules, " ")})
		}
	default:
		cw.Write([]string{"flag_id", "rule_id", "category", "severity", "status", "title", "subject", "where", "root_cause", "first_seen", "last_seen", "occurrences", "reopened", "resolved_at", "resolution", "score_at_open", "score_at_resolve"})
		for _, f := range s.S.Flags(c.appID, store.FlagFilter{}) {
			res, sr := "", ""
			if f.ResolvedAt != nil {
				res = f.ResolvedAt.UTC().Format(time.RFC3339)
			}
			if f.ScoreAtResolve != nil {
				sr = fmt.Sprintf("%.1f", *f.ScoreAtResolve)
			}
			cw.Write([]string{f.FlagID, f.RuleID, f.Category, string(f.Severity), f.Status, f.Title, f.SubjectLabel, f.Where, f.RootCause,
				f.FirstSeen.UTC().Format(time.RFC3339), f.LastSeen.UTC().Format(time.RFC3339), fmt.Sprint(f.Occurrences), fmt.Sprint(f.Reopened), res, f.ResolutionNote,
				fmt.Sprintf("%.1f", f.ScoreAtOpen), sr})
		}
	}
}

// atags returns the ATAG tracker for the active app.
func (s *Server) atags(w http.ResponseWriter, r *http.Request, c *ctx) {
	t, err := s.S.ATAGs(c.appID, atoi(r.URL.Query().Get("days"), 30))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, t)
}
