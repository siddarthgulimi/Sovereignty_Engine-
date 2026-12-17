package store

import (
	"testing"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

func TestATAGLifecycle(t *testing.T) {
	s := openTemp(t)
	const app = "citizen-portal"

	// every seeded tag is a complete ATAG
	a, _ := s.App(app)
	for _, tg := range a.Tags {
		if tg.ATagID == "" || len(tg.AllowedJurisdictions) == 0 || tg.OriginJurisdiction == "" || tg.AppID != app {
			t.Fatalf("incomplete ATAG %+v", tg)
		}
	}

	// a flow naming its source store inherits that store's ATAG
	acc, qe, err := s.IngestTransmissions(app, []m.TransmissionEvent{{SourceAsset: "ast_cp_cache", Dest: m.Endpoint{Provider: "aws", Region: "us-east-1"},
		Protocol: "HTTPS", Port: 443, Encrypted: true, TLSVersion: "1.3", Bytes: 50 << 20}}, "test")
	if err != nil || qe != nil || len(acc) != 1 {
		t.Fatalf("ingest: %v %v", err, qe)
	}
	ev := acc[0].Event
	if !ev.ATAGInherited || ev.DatasetTag != "citizen-kyc" || ev.Source.Provider != "aws" {
		t.Fatalf("inheritance failed: %+v", ev)
	}
	rules := map[string]bool{}
	for _, h := range acc[0].Hits {
		rules[h.RuleID] = true
		if h.Evidence["atag"] != "citizen-kyc" {
			t.Fatalf("hit %s lacks ATAG evidence", h.RuleID)
		}
	}
	if !rules["TX-JUR-001"] || rules["TX-TAG-001"] {
		t.Fatalf("rules %v", rules)
	}

	// tightening an ATAG rescans its stores and opens ST-ATG flags immediately
	var kyc m.DatasetTag
	for _, tg := range a.Tags {
		if tg.Tag == "citizen-kyc" {
			kyc = tg
		}
	}
	kyc.AllowedClouds = []string{"aws"} // nic-citizen-archive lives on MeghRaj
	if _, err := s.UpsertTag(app, "test", kyc); err != nil {
		t.Fatal(err)
	}
	tr, err := s.ATAGs(app, 30)
	if err != nil {
		t.Fatal(err)
	}
	var view *ATAGView
	for i := range tr.ATAGs {
		if tr.ATAGs[i].ATAG.Tag == "citizen-kyc" {
			view = &tr.ATAGs[i]
		}
	}
	if view == nil || view.Status != "VIOLATED" || view.RulesOpen["ST-ATG-002"] == 0 || view.Flows == 0 || view.Inherited == 0 {
		t.Fatalf("tracker: %+v", view)
	}

	// invalid ATAGs are rejected
	if _, err := s.UpsertTag(app, "test", m.DatasetTag{Tag: "bad", DataClass: "PII", AllowedClouds: []string{"nocloud"}}); err == nil {
		t.Fatal("expected validation error")
	}
}
