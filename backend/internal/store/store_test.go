package store

import (
	"path/filepath"
	"testing"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, seeded, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil || !seeded {
		t.Fatalf("open: %v seeded=%v", err, seeded)
	}
	return s
}

func TestSeedAndReload(t *testing.T) {
	t0 := time.Now()
	s := openTemp(t)
	t.Logf("seed took %s", time.Since(t0))
	if len(s.Apps()) != 4 {
		t.Fatalf("want 4 apps, got %d", len(s.Apps()))
	}
	for _, a := range s.Apps() {
		as, _ := s.Assessment(a.AppID, false)
		p := s.Transmissions(a.AppID, TxFilter{Limit: 1})
		fl := s.Flags(a.AppID, FlagFilter{})
		q, _, _ := s.QuotaView(a.AppID)
		t.Logf("%-18s score %5.1f %s  flows %4d flagged %3d blocked %3d  flags %3d  assets %d/%d secure  quota %v%%",
			a.AppID, as.Score, as.TierLabel, p.Stats["all"], p.Stats["FLAGGED"], p.Stats["BLOCKED"], len(fl), as.Stats["assets_secure"], as.Stats["assets"], q[0].Percent)
		if p.Stats["all"] == 0 || len(fl) == 0 {
			t.Fatalf("%s has no history", a.AppID)
		}
	}
	if v := s.VerifyAudit(); !v.OK {
		t.Fatalf("audit chain: %s", v.Message)
	}
	s.mu.Lock()
	s.dirty = true
	s.mu.Unlock()
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2, seeded, err := Open(s.path)
	if err != nil || seeded {
		t.Fatalf("reload failed: %v", err)
	}
	if len(s2.Flags("citizen-portal", FlagFilter{})) != len(s.Flags("citizen-portal", FlagFilter{})) {
		t.Fatal("flags lost on reload")
	}
}

func TestLoginSegregation(t *testing.T) {
	s := openTemp(t)
	if _, err := s.Login("ledger.viewer", "Ledger@2026", "citizen-portal"); err == nil {
		t.Fatal("ledger.viewer must not enter citizen-portal")
	}
	res, err := s.Login("ledger.viewer", "Ledger@2026", "finledger-eu")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SwitchApp(res.Token, "health-records-ap"); err != ErrForbidden {
		t.Fatalf("switch should be forbidden, got %v", err)
	}
	if _, err := s.Login("admin", "wrong", ""); err == nil {
		t.Fatal("wrong password accepted")
	}
	// flags are namespaced per app
	for _, f := range s.Flags("finledger-eu", FlagFilter{}) {
		if f.AppID != "finledger-eu" {
			t.Fatal("cross-app flag leak")
		}
	}
}

func TestHardQuotaRejects(t *testing.T) {
	s := openTemp(t)
	// sandbox is seeded at 100% of its daily event quota (hard)
	g, _ := s.gen("analytics-sandbox", 1)
	acc, qe, err := s.IngestTransmissions("analytics-sandbox", []m.TransmissionEvent{g.Compliant(time.Now())}, "test")
	if err != nil || qe == nil || len(acc) != 0 {
		t.Fatalf("expected hard rejection, got acc=%d qe=%v err=%v", len(acc), qe, err)
	}
	_, q, _ := s.QuotaView("analytics-sandbox")
	if q.Usage.RejectedTotal == 0 {
		t.Fatal("rejection not counted")
	}
}

func TestSoftQuotaAndWarnings(t *testing.T) {
	s := openTemp(t)
	if err := s.SetQuota("citizen-portal", "admin", "Custom", "soft", m.QuotaLimits{EventsPerDay: 10, EventsPerMonth: 1000000, ScanRunsPerDay: 5, FlowEvaluationsPerMonth: 1000000, MaxMonitoredAssets: 50, RatePerMinute: 10000}); err != nil {
		t.Fatal(err)
	}
	_, q0, _ := s.QuotaView("citizen-portal")
	g, _ := s.gen("citizen-portal", 2)
	var evs []m.TransmissionEvent
	for i := 0; i < 5; i++ {
		evs = append(evs, g.Compliant(time.Now()))
	}
	acc, qe, _ := s.IngestTransmissions("citizen-portal", evs, "test")
	if qe != nil || len(acc) != 5 {
		t.Fatalf("soft mode must accept: %v", qe)
	}
	_, q, _ := s.QuotaView("citizen-portal")
	if q.Usage.OverageTotal <= q0.Usage.OverageTotal {
		t.Fatalf("overage not recorded: %+v", q.Usage)
	}
	found := false
	for _, e := range q.Events {
		if e.Kind == "exhausted" || e.Kind == "warning_80" || e.Kind == "overage" {
			found = true
		}
	}
	if !found {
		t.Fatal("no threshold events")
	}
}

func TestFlagLifecycle(t *testing.T) {
	s := openTemp(t)
	g, _ := s.gen("citizen-portal", 3)
	ev := g.Violation("plaintext", time.Now())
	acc, _, _ := s.IngestTransmissions("citizen-portal", []m.TransmissionEvent{ev, ev}, "test")
	if len(acc) != 2 || len(acc[0].FlagIDs) == 0 {
		t.Fatal("no flags")
	}
	id := acc[0].FlagIDs[0]
	f, _, _ := s.Flag("citizen-portal", id)
	if f.Occurrences < 2 {
		t.Fatalf("recurrence not merged: %d", f.Occurrences)
	}
	if _, err := s.SetFlagStatus("citizen-portal", id, "RESOLVED", "test", "fixed"); err != nil {
		t.Fatal(err)
	}
	ev.EventID = ""
	s.IngestTransmissions("citizen-portal", []m.TransmissionEvent{ev}, "test")
	f, _, _ = s.Flag("citizen-portal", id)
	if f.Status != "OPEN" || f.Reopened != 1 {
		t.Fatalf("regression should reopen: %s %d", f.Status, f.Reopened)
	}
}

func TestScanAutoResolve(t *testing.T) {
	s := openTemp(t)
	var insecure string
	for _, v := range s.Assets("citizen-portal") {
		if v.Audit != nil && v.Audit.Verdict == "INSECURE" {
			insecure = v.Asset.AssetID
		}
	}
	if insecure == "" {
		t.Fatal("seed should contain an INSECURE asset")
	}
	if _, _, qe, err := s.RemediateAsset("citizen-portal", insecure, nil, "test"); err != nil || qe != nil {
		t.Fatal(err, qe)
	}
	_, audits, _ := s.Asset("citizen-portal", insecure)
	if audits[0].Failed != 0 {
		for _, c := range audits[0].Checks {
			if c.Status == "fail" {
				t.Logf("%s %s", c.CheckID, c.Detail)
			}
		}
		t.Fatalf("asset still has failures after remediation")
	}
	for _, f := range s.Flags("citizen-portal", FlagFilter{Subject: "storage", Status: []string{"OPEN"}}) {
		if f.SubjectID == insecure && f.Severity.Rank() >= m.SevHigh.Rank() {
			t.Fatalf("flag %s still open", f.RuleID)
		}
	}
}

func TestScenarios(t *testing.T) {
	s := openTemp(t)
	s.SetQuota("citizen-portal", "admin", "Custom", "hard", m.QuotaLimits{EventsPerDay: 100000, EventsPerMonth: 1000000, ScanRunsPerDay: 1000, FlowEvaluationsPerMonth: 1000000, MaxMonitoredAssets: 100, RatePerMinute: 100000})
	for _, sc := range s.Scenarios("citizen-portal") {
		r, err := s.RunScenario("citizen-portal", sc.ID, "test")
		if err != nil {
			t.Fatalf("%s: %v", sc.ID, err)
		}
		for _, want := range sc.Expect {
			if sc.Area == "quota" {
				continue
			}
			if r.Rules[want] == 0 {
				t.Errorf("%s: expected %s, got %v (%v)", sc.ID, want, r.Rules, r.Notes)
			}
		}
		if sc.ID == "compliant-batch" && r.Flagged != 0 {
			t.Errorf("compliant batch flagged %d: %v", r.Flagged, r.Rules)
		}
	}
}
