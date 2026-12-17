package engine

import (
	"testing"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

func indiaPolicy() m.SovereigntyPolicy {
	return m.SovereigntyPolicy{JurisdictionName: "India", AllowedCountries: []string{"IN"}, AllowedProviders: []string{"aws", "meghraj"},
		ApprovedProcessors: []string{"mail.sendpost.in"}, KeyCustody: "in_jurisdiction_kms", MinTLS: "1.2", RequiredTags: []string{"residency"},
		SensitiveClasses: []string{"PII", "PHI"}, Enforcement: "monitor", VolumeAnomalyFactor: 4, VolumeAnomalyMinMB: 512, UntaggedHighVolumeMB: 1024}
}

var tags = []m.DatasetTag{{Tag: "citizen-kyc", DataClass: "PII", Residency: "IN", Labels: map[string]string{"residency": "IN"}}, {Tag: "nolabel", DataClass: "PII", Labels: map[string]string{}}}

func base() m.TransmissionEvent {
	return m.TransmissionEvent{Source: m.Endpoint{Provider: "aws", Region: "ap-south-1"}, Dest: m.Endpoint{Provider: "aws", Region: "ap-south-2"},
		Protocol: "HTTPS", Port: 443, Encrypted: true, TLSVersion: "1.3", Bytes: 10 << 20, DatasetTag: "citizen-kyc",
		Path: []m.Hop{{Country: "IN"}, {Country: "IN"}}}
}

func rules(r m.TransmissionFlagEvent) map[string]m.Severity {
	out := map[string]m.Severity{}
	for _, h := range r.Hits {
		out[h.RuleID] = h.Severity
	}
	return out
}

func TestCompliantFlow(t *testing.T) {
	r := EvaluateTransmission(indiaPolicy(), tags, base(), nil, time.Now())
	if r.Verdict != "COMPLIANT" || len(r.Hits) != 0 {
		t.Fatalf("expected compliant, got %s %v", r.Verdict, rules(r))
	}
	if len(r.Trace) < 5 {
		t.Fatalf("trace too short: %d", len(r.Trace))
	}
}

func TestTransmissionRules(t *testing.T) {
	p := indiaPolicy()
	cases := []struct {
		name string
		mut  func(*m.TransmissionEvent)
		rule string
		sev  m.Severity
	}{
		{"foreign", func(e *m.TransmissionEvent) { e.Dest = m.Endpoint{Provider: "aws", Region: "us-east-1"} }, "TX-JUR-001", m.SevCritical},
		{"unknown", func(e *m.TransmissionEvent) { e.Dest = m.Endpoint{Provider: "external", Endpoint: "x.unknown.example"} }, "TX-JUR-002", m.SevCritical},
		{"unapproved provider", func(e *m.TransmissionEvent) { e.Dest = m.Endpoint{Provider: "gcp", Region: "asia-south1"} }, "TX-CLD-001", m.SevHigh},
		{"third party", func(e *m.TransmissionEvent) {
			e.Dest = m.Endpoint{Provider: "external", Endpoint: "api.trackly-analytics.io"}
		}, "TX-3P-001", m.SevCritical},
		{"plaintext", func(e *m.TransmissionEvent) { e.Protocol, e.Port, e.Encrypted, e.TLSVersion = "FTP", 21, false, "" }, "TX-ENC-001", m.SevCritical},
		{"weak tls", func(e *m.TransmissionEvent) { e.TLSVersion = "1.0" }, "TX-ENC-002", m.SevHigh},
		{"weak cipher", func(e *m.TransmissionEvent) { e.Cipher = "TLS_RSA_WITH_3DES_EDE_CBC_SHA" }, "TX-ENC-004", m.SevMedium},
		{"untagged", func(e *m.TransmissionEvent) { e.DatasetTag = "" }, "TX-TAG-001", m.SevMedium},
		{"untagged bulk", func(e *m.TransmissionEvent) { e.DatasetTag, e.Bytes = "", 5<<30 }, "TX-TAG-001", m.SevHigh},
		{"unregistered", func(e *m.TransmissionEvent) { e.DatasetTag = "mystery" }, "TX-TAG-002", m.SevMedium},
		{"missing labels", func(e *m.TransmissionEvent) { e.DatasetTag = "nolabel" }, "TX-TAG-003", m.SevHigh},
		{"foreign hop", func(e *m.TransmissionEvent) {
			e.Path = []m.Hop{{Country: "IN"}, {Country: "SG", City: "Singapore"}, {Country: "IN"}}
		}, "TX-RTE-001", m.SevHigh},
	}
	for _, c := range cases {
		ev := base()
		c.mut(&ev)
		r := EvaluateTransmission(p, tags, ev, nil, time.Now())
		got := rules(r)
		if sev, ok := got[c.rule]; !ok || sev != c.sev {
			t.Errorf("%s: want %s %s, got %v", c.name, c.rule, c.sev, got)
		}
		if r.Verdict != "FLAGGED" {
			t.Errorf("%s: verdict %s", c.name, r.Verdict)
		}
	}
}

type hist struct{}

func (hist) LastTLS(string) string             { return "1.3" }
func (hist) MedianBytes(string) (float64, int) { return 100 << 20, 10 }

func TestHistoryRules(t *testing.T) {
	ev := base()
	ev.TLSVersion = "1.2"
	ev.Bytes = 2 << 30
	r := rules(EvaluateTransmission(indiaPolicy(), tags, ev, hist{}, time.Now()))
	if _, ok := r["TX-ENC-003"]; !ok {
		t.Errorf("downgrade not flagged: %v", r)
	}
	if _, ok := r["TX-VOL-001"]; !ok {
		t.Errorf("volume anomaly not flagged: %v", r)
	}
}

func TestEnforceBlocks(t *testing.T) {
	p := indiaPolicy()
	p.Enforcement = "enforce"
	ev := base()
	ev.Dest = m.Endpoint{Provider: "aws", Region: "us-east-1"}
	if r := EvaluateTransmission(p, tags, ev, nil, time.Now()); r.Verdict != "BLOCKED" {
		t.Fatalf("expected BLOCKED, got %s", r.Verdict)
	}
}

func TestStateResidency(t *testing.T) {
	p := indiaPolicy()
	p.AllowedStates = []string{"Telangana"}
	ev := base() // ap-south-2 is Telangana
	if r := rules(EvaluateTransmission(p, tags, ev, nil, time.Now())); len(r) != 0 {
		t.Fatalf("Telangana should pass: %v", r)
	}
	ev.Dest = m.Endpoint{Provider: "aws", Region: "ap-south-1"} // Maharashtra
	if r := rules(EvaluateTransmission(p, tags, ev, nil, time.Now())); r["TX-JUR-003"] != m.SevHigh {
		t.Fatalf("state breach not flagged: %v", r)
	}
}

func secureAsset() m.StorageAsset {
	return m.StorageAsset{AssetID: "a1", Name: "db", Kind: "database", Provider: "aws", Region: "ap-south-1", DataClass: "PII", DatasetTag: "citizen-kyc",
		ReplicaRegions: []string{"aws:ap-south-2"}, BackupRegions: []string{"meghraj:nic-delhi"}, ComputeRegion: "aws:ap-south-1",
		Encryption: m.EncryptionConfig{AtRest: true, KeyType: "customer_managed", KeyLocation: "aws:ap-south-1"},
		Access:     m.AccessConfig{AdminPrincipals: 2}, Transit: m.TransitConfig{TLSEnforced: true, MinTLS: "1.2"},
		Protection: m.ProtectionConfig{AuditLog: true, Versioning: true, DeletionProtection: true}}
}

func TestStorageSecure(t *testing.T) {
	au := AuditStorage(indiaPolicy(), tags, secureAsset(), "r", time.Now())
	if au.Verdict != "SECURE" || au.PostureScore != 100 {
		for _, c := range au.Checks {
			if c.Status != "pass" {
				t.Logf("%s %s %s", c.CheckID, c.Status, c.Detail)
			}
		}
		t.Fatalf("expected SECURE/100, got %s/%d", au.Verdict, au.PostureScore)
	}
}

func TestStorageInsecure(t *testing.T) {
	cases := []struct {
		check string
		mut   func(*m.StorageAsset)
		sev   m.Severity
	}{
		{"ST-RES-001", func(a *m.StorageAsset) { a.Region = "us-east-1" }, m.SevCritical},
		{"ST-RES-002", func(a *m.StorageAsset) { a.ReplicaRegions = []string{"aws:eu-west-1"} }, m.SevCritical},
		{"ST-RES-003", func(a *m.StorageAsset) { a.BackupRegions = append(a.BackupRegions, "aws:ap-southeast-1") }, m.SevCritical},
		{"ST-RES-004", func(a *m.StorageAsset) { a.ComputeRegion = "gcp:us-central1" }, m.SevHigh},
		{"ST-ENC-001", func(a *m.StorageAsset) { a.Encryption = m.EncryptionConfig{KeyType: "none"} }, m.SevCritical},
		{"ST-ENC-002", func(a *m.StorageAsset) { a.Encryption.KeyLocation = "azure:eastus" }, m.SevHigh},
		{"ST-ACC-001", func(a *m.StorageAsset) { a.Access.PublicWrite = true }, m.SevCritical},
		{"ST-ACC-002", func(a *m.StorageAsset) { a.Access.PublicRead = true }, m.SevCritical},
		{"ST-IAM-001", func(a *m.StorageAsset) { a.Access.WildcardPrincipals = 1 }, m.SevHigh},
		{"ST-TLS-001", func(a *m.StorageAsset) { a.Transit.TLSEnforced = false }, m.SevHigh},
	}
	for _, c := range cases {
		a := secureAsset()
		c.mut(&a)
		au := AuditStorage(indiaPolicy(), tags, a, "r", time.Now())
		found := false
		for _, ch := range au.Checks {
			if ch.CheckID == c.check && ch.Status == "fail" && ch.Severity == c.sev {
				found = true
			}
		}
		if !found || au.Verdict != "INSECURE" {
			t.Errorf("%s: expected fail %s and INSECURE, got %s", c.check, c.sev, au.Verdict)
		}
		fixed, _ := RemediateAsset(indiaPolicy(), tags, a, nil)
		if au2 := AuditStorage(indiaPolicy(), tags, fixed, "r", time.Now()); au2.Verdict != "SECURE" {
			t.Errorf("%s: remediation did not make the asset SECURE", c.check)
		}
	}
}

func TestScoreTiers(t *testing.T) {
	p := indiaPolicy()
	app := m.App{AppID: "x", Policy: p, Tags: tags}
	good := Assess(AssessInput{App: app, Assets: []m.StorageAsset{secureAsset()}, Now: time.Now(), Window: 7})
	if good.Score < 95 || good.Tier != "S1" {
		t.Fatalf("expected S1 ≥95, got %.1f %s %+v", good.Score, good.Tier, good.Reasons)
	}
	bad := secureAsset()
	bad.ReplicaRegions = []string{"aws:us-east-1"}
	bad.Access.PublicWrite = true
	open := []m.FlagHistoryRecord{{Severity: m.SevCritical, Category: "RESIDENCY"}}
	b := Assess(AssessInput{App: app, Assets: []m.StorageAsset{bad}, OpenFlags: open, Now: time.Now(), Window: 7})
	if b.Score > 54 || len(b.Caps) == 0 || len(b.Reasons) == 0 {
		t.Fatalf("expected capped low score with reasons, got %.1f caps=%v", b.Score, b.Caps)
	}
	sum := 0.0
	for _, s := range b.SubScores {
		sum += s.Weight
	}
	if sum != 100 {
		t.Fatalf("weights must sum to 100, got %v", sum)
	}
}
