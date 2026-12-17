package engine

import (
	"testing"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// restrictedATAG may only live in Maharashtra, on AWS, with sovereign keys.
func restrictedATAG() []m.DatasetTag {
	t := m.DatasetTag{Tag: "citizen-kyc", DataClass: "PII", AllowedJurisdictions: []string{"IN:Maharashtra"}, AllowedClouds: []string{"aws"},
		RequiresSovereignKMS: true, Labels: map[string]string{"residency": "IN"}}
	NormalizeATAG("app", indiaPolicy(), &t)
	return []m.DatasetTag{t}
}

func TestATAGNormalize(t *testing.T) {
	tg := m.DatasetTag{Tag: " KYC ", DataClass: "pii", Residency: "in"}
	NormalizeATAG("app", indiaPolicy(), &tg)
	if tg.Tag != "kyc" || tg.ATagID == "" || tg.OriginJurisdiction != "IN" || len(tg.AllowedJurisdictions) != 1 || !tg.RequiresEncryptionInTransit {
		t.Fatalf("normalize: %+v", tg)
	}
	if !JurisdictionAllowed([]string{"IN:Telangana"}, "IN", "Telangana") || JurisdictionAllowed([]string{"IN:Telangana"}, "IN", "Maharashtra") {
		t.Fatal("state matching")
	}
	if !CloudAllowed([]string{"aws:ap-south-1"}, "aws", "ap-south-1") || CloudAllowed([]string{"aws"}, "meghraj", "nic-delhi") {
		t.Fatal("cloud matching")
	}
}

func TestATAGTransmission(t *testing.T) {
	tg := restrictedATAG()
	// aws ap-south-2 is Hyderabad (Telangana): inside India, outside the ATAG
	r := rules(EvaluateTransmission(indiaPolicy(), tg, base(), nil, time.Now()))
	if r["TX-ATG-001"] != m.SevCritical || r["TX-JUR-001"] != "" {
		t.Fatalf("jurisdiction: %v", r)
	}
	ev := base()
	ev.Dest = m.Endpoint{Provider: "meghraj", Region: "nic-delhi"}
	r = rules(EvaluateTransmission(indiaPolicy(), tg, ev, nil, time.Now()))
	if r["TX-ATG-002"] != m.SevHigh {
		t.Fatalf("cloud: %v", r)
	}
	ev = base()
	ev.Dest = m.Endpoint{Provider: "aws", Region: "ap-south-1"}
	ev.Protocol, ev.Port, ev.Encrypted, ev.TLSVersion = "FTP", 21, false, ""
	r = rules(EvaluateTransmission(indiaPolicy(), tg, ev, nil, time.Now()))
	if r["TX-ATG-003"] != m.SevCritical || r["TX-ENC-001"] != "" {
		t.Fatalf("plaintext: %v", r)
	}
	ev.Protocol, ev.Port, ev.Encrypted, ev.TLSVersion = "HTTPS", 443, true, "1.3"
	if r = rules(EvaluateTransmission(indiaPolicy(), tg, ev, nil, time.Now())); len(r) != 0 {
		t.Fatalf("compliant ATAG flow flagged: %v", r)
	}
}

func TestATAGStorageAndRemediation(t *testing.T) {
	tg := restrictedATAG()
	a := secureAsset() // replica in Telangana, backup on MeghRaj Delhi
	au := AuditStorage(indiaPolicy(), tg, a, "r", time.Now())
	got := map[string]string{}
	for _, c := range au.Checks {
		got[c.CheckID] = c.Status
	}
	if au.Verdict != "INSECURE" || got["ST-ATG-001"] != "fail" || got["ST-ATG-002"] != "fail" || got["ST-ATG-003"] != "pass" {
		t.Fatalf("audit: %s %v", au.Verdict, got)
	}
	fixed, _ := RemediateAsset(indiaPolicy(), tg, a, nil)
	if au2 := AuditStorage(indiaPolicy(), tg, fixed, "r", time.Now()); au2.Verdict != "SECURE" {
		for _, c := range au2.Checks {
			if c.Status != "pass" {
				t.Logf("%s %s %s", c.CheckID, c.Status, c.Detail)
			}
		}
		t.Fatalf("remediation left %s", au2.Verdict)
	}
	// provider-managed key breaks sovereign key custody
	a.ReplicaRegions, a.BackupRegions = nil, nil
	a.Encryption.KeyType = "provider_managed"
	for _, c := range AuditStorage(indiaPolicy(), tg, a, "r", time.Now()).Checks {
		if c.CheckID == "ST-ATG-003" && c.Status != "fail" {
			t.Fatal("ST-ATG-003 should fail for provider-managed keys")
		}
	}
}
