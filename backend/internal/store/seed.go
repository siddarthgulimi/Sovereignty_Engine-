package store

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// Demo credentials created on first run (shown on the login page; change them in Settings).
var DemoUsers = []struct {
	Username, Password, Display string
	Admin                       bool
	Grants                      map[string]m.Role
}{
	{"admin", "Sovereign@2026", "Sovereign Team Admin", true, nil},
	{"citizen.owner", "Citizen@2026", "Citizen Portal Owner", false, map[string]m.Role{"citizen-portal": m.RoleAppOwner}},
	{"health.analyst", "Health@2026", "Health Records Analyst", false, map[string]m.Role{"health-records-ap": m.RoleAnalyst, "citizen-portal": m.RoleViewer}},
	{"ledger.viewer", "Ledger@2026", "FinLedger Auditor", false, map[string]m.Role{"finledger-eu": m.RoleViewer}},
	{"sandbox.dev", "Sandbox@2026", "Sandbox Developer", false, map[string]m.Role{"analytics-sandbox": m.RoleAppOwner}},
}

type seedApp struct {
	app                          m.App
	assets                       []m.StorageAsset
	perDay                       [2]int
	mut                          map[int][]func(as map[string]*m.StorageAsset) // day offset (negative) -> mutations
	appMut                       map[int]func(a *m.App)
	viol                         func(day int, r *rand.Rand) string // violation kind for a flow ("" = compliant)
	targetMonthPct, targetDayPct float64
}

func asset(id, name, kind, prov, region, class, tag string, gb float64) m.StorageAsset {
	home := prov + ":" + region
	return m.StorageAsset{AssetID: id, Name: name, Kind: kind, Provider: prov, Region: region, DataClass: class, DatasetTag: tag, SizeGB: gb,
		ComputeRegion: home, MemoryRegion: "",
		Encryption: m.EncryptionConfig{AtRest: true, Algorithm: "AES-256-GCM", KeyType: "customer_managed", KeyLocation: home, KeyCustodian: "Sovereign Team KMS"},
		Access:     m.AccessConfig{AdminPrincipals: 3, MFADelete: true},
		Transit:    m.TransitConfig{TLSEnforced: true, MinTLS: "1.2"},
		Protection: m.ProtectionConfig{AuditLog: true, AccessLog: true, Versioning: true, DeletionProtection: true, RetentionDays: 365},
		Source:     "simulated"}
}

// atag adds the ATAG attributes to a seeded tag.
func atag(t m.DatasetTag, name, workload, origin string, allowed, clouds []string, enc, kms bool) m.DatasetTag {
	t.DatasetName, t.WorkloadName, t.OriginJurisdiction = name, workload, origin
	t.AllowedJurisdictions, t.AllowedClouds = allowed, clouds
	t.RequiresEncryptionInTransit, t.RequiresSovereignKMS = enc, kms
	return t
}

func tag(t, class, res, owner, desc string, labels map[string]string) m.DatasetTag {
	if labels == nil {
		labels = map[string]string{}
	}
	if res != "" {
		labels["residency"] = res
	}
	return m.DatasetTag{Tag: t, DataClass: class, Residency: res, Owner: owner, Description: desc, Labels: labels}
}

func seedApps() []seedApp {
	// ---------------- 1. Citizen Grievance Portal (India, DPDP) ----------------
	cp := DefaultPolicy("IN")
	cp.AllowedProviders = []string{"aws", "meghraj"}
	cp.ApprovedProcessors = []string{"mail.sendpost.in", "sms.alertline.co.in", "kyc.verifyfast.in"}
	cpQ := DefaultQuota("Standard")
	citizen := seedApp{
		app: m.App{AppID: "citizen-portal", AppName: "CitizenPortal-Prod", Description: "Citizen grievance redressal portal (production): registrations, grievances, attachments and department workflow.",
			Owner: "citizen.owner", Team: "eGovernance", Environment: "production", AppType: "web", Color: "#2563eb", Policy: cp, Quota: cpQ,
			Tags: []m.DatasetTag{
				atag(tag("citizen-kyc", "PII", "IN", "eGov team", "Citizen identity and contact details", map[string]string{"retention": "7y", "dpdp_purpose": "grievance-redressal"}),
					"Citizen KYC records", "registration-service", "IN:Maharashtra", []string{"IN:Maharashtra", "IN:Delhi"}, []string{"aws", "meghraj"}, true, true),
				atag(tag("grievance-records", "PII", "IN", "eGov team", "Grievance text, attachments, officer actions", map[string]string{"retention": "5y"}),
					"Grievance case files", "grievance-workflow", "IN", []string{"IN"}, []string{"aws", "meghraj"}, true, false),
				tag("dept-reports", "INTERNAL", "IN", "Analytics", "Aggregated department performance reports", nil),
				tag("public-notices", "PUBLIC", "", "Comms", "Public notices and FAQs", nil),
			}},
		perDay: [2]int{14, 22},
		mut:    map[int][]func(map[string]*m.StorageAsset){},
	}
	ca := []m.StorageAsset{
		asset("ast_cp_db", "cgrp-grievance-db", "database", "aws", "ap-south-2", "PII", "grievance-records", 340),
		asset("ast_cp_att", "cgrp-attachments", "object_bucket", "aws", "ap-south-1", "PII", "grievance-records", 1220),
		asset("ast_cp_cache", "cgrp-session-cache", "cache", "aws", "ap-south-1", "PII", "citizen-kyc", 18),
		asset("ast_cp_nic", "nic-citizen-archive", "file_share", "meghraj", "nic-delhi", "PII", "citizen-kyc", 2600),
		asset("ast_cp_pub", "public-notices-site", "object_bucket", "aws", "ap-south-1", "PUBLIC", "public-notices", 4),
		asset("ast_cp_legacy", "legacy-exports", "object_bucket", "aws", "ap-south-1", "INTERNAL", "", 95),
		asset("ast_cp_dr", "dr-snapshots", "backup_vault", "meghraj", "nic-bhubaneswar", "PII", "grievance-records", 4100),
	}
	ca[0].ReplicaRegions, ca[0].BackupRegions = []string{"aws:ap-south-1"}, []string{"meghraj:nic-hyderabad"}
	ca[1].ReplicaRegions = []string{"aws:ap-southeast-1"} // fixed on day -26
	ca[1].BackupRegions = []string{"meghraj:nic-pune"}
	ca[2].MemoryRegion = "aws:ap-southeast-1" // still open: global cache replica in Singapore
	ca[3].Encryption.KeyType, ca[3].Encryption.KeyCustodian = "hsm", "NIC HSM"
	ca[4].Access.PublicRead = true
	ca[4].Encryption.KeyType = "provider_managed"
	ca[5].Encryption.KeyType, ca[5].Access.WildcardPrincipals, ca[5].Protection.Versioning, ca[5].Protection.AuditLog = "provider_managed", 1, false, false
	ca[5].Transit.MinTLS = "1.0"
	citizen.assets = ca
	citizen.mut[-26] = append(citizen.mut[-26], func(as map[string]*m.StorageAsset) { as["ast_cp_att"].ReplicaRegions = []string{"aws:ap-south-2"} })
	citizen.mut[-44] = append(citizen.mut[-44], func(as map[string]*m.StorageAsset) { as["ast_cp_db"].Access.PublicRead = true })
	citizen.mut[-41] = append(citizen.mut[-41], func(as map[string]*m.StorageAsset) { as["ast_cp_db"].Access.PublicRead = false })
	citizen.viol = func(day int, r *rand.Rand) string {
		x := r.Float64()
		switch {
		case day < -35 && x < 0.05:
			return "foreign"
		case day >= -21 && x < 0.06:
			return "thirdparty"
		case x < 0.04:
			return "untagged"
		case day > -12 && day < -6 && x < 0.08:
			return "weaktls"
		case x < 0.015:
			return "transit"
		}
		return ""
	}
	citizen.targetMonthPct, citizen.targetDayPct = 0.42, 0.31

	// ---------------- 2. Health records (Andhra Pradesh, state residency) -------
	hp := DefaultPolicy("IN")
	hp.AllowedProviders = []string{"onprem", "ctrls", "azure"}
	hp.AllowedStates = []string{"Andhra Pradesh", "Telangana"}
	hp.KeyCustody, hp.MinTLS, hp.Enforcement = "hsm", "1.3", "enforce"
	hp.ComplianceProfile = []string{"DPDP-2023", "ABDM-Health-Data-Policy", "AP-State-Data-Policy"}
	hp.ApprovedProcessors = []string{"sms.alertline.co.in"}
	health := seedApp{
		app: m.App{AppID: "health-records-ap", AppName: "HealthRecords-AP", Description: "State health records exchange: patient EHRs, lab results and imaging, restricted to AP/Telangana data centres.",
			Owner: "health.analyst", Team: "Digital Health", Environment: "production", AppType: "api", Color: "#059669", Policy: hp, Quota: DefaultQuota("Starter"),
			Tags: []m.DatasetTag{
				atag(tag("patient-ehr", "PHI", "IN", "Health dept", "Electronic health records", map[string]string{"state": "AP", "retention": "10y"}),
					"Patient electronic health records", "ehr-exchange", "IN:Andhra Pradesh", []string{"IN:Andhra Pradesh", "IN:Telangana"}, nil, true, true),
				atag(tag("lab-results", "PHI", "IN", "Labs", "Lab results feed", map[string]string{"state": "AP"}),
					"Laboratory results", "lab-integration", "IN:Andhra Pradesh", []string{"IN:Andhra Pradesh", "IN:Telangana"}, nil, true, false),
				tag("imaging", "PHI", "", "Radiology", "DICOM imaging studies", nil), // missing residency label -> TX-TAG-003
				tag("hospital-ops", "INTERNAL", "IN", "Ops", "Bed occupancy and staffing", nil),
			}},
		perDay: [2]int{10, 16},
		mut:    map[int][]func(map[string]*m.StorageAsset){},
	}
	ha := []m.StorageAsset{
		asset("ast_hr_ehr", "ehr-primary-db", "database", "onprem", "amaravati-sdc", "PHI", "patient-ehr", 880),
		asset("ast_hr_dr", "ehr-dr-replica", "database", "ctrls", "hyd1", "PHI", "patient-ehr", 880),
		asset("ast_hr_img", "imaging-archive", "object_bucket", "azure", "southindia", "PHI", "imaging", 15400),
		asset("ast_hr_lab", "lab-results-store", "object_bucket", "onprem", "vizag-dc", "PHI", "lab-results", 310),
		asset("ast_hr_ops", "ops-dashboard-cache", "cache", "ctrls", "hyd1", "INTERNAL", "hospital-ops", 6),
	}
	for i := range ha {
		ha[i].Encryption.KeyType = "hsm"
		ha[i].Transit.MinTLS = "1.3"
	}
	ha[0].BackupRegions = []string{"ctrls:hyd1"}
	ha[2].Encryption.KeyType, ha[2].Transit.MinTLS = "customer_managed", "1.2" // Tamil Nadu region + not HSM
	ha[3].MemoryRegion = "azure:centralindia"                                  // cache in Maharashtra, fixed day -9
	ha[4].Protection.AuditLog = false
	health.assets = ha
	health.appMut = map[int]func(*m.App){-12: func(a *m.App) {
		for i := range a.Tags {
			if a.Tags[i].Tag == "imaging" {
				a.Tags[i].Residency, a.Tags[i].Labels["residency"] = "IN", "IN"
			}
		}
	}}
	health.mut[-9] = append(health.mut[-9], func(as map[string]*m.StorageAsset) { as["ast_hr_lab"].MemoryRegion = "onprem:vizag-dc" })
	health.mut[-30] = append(health.mut[-30], func(as map[string]*m.StorageAsset) { as["ast_hr_dr"].Access.WildcardPrincipals = 2 })
	health.mut[-27] = append(health.mut[-27], func(as map[string]*m.StorageAsset) { as["ast_hr_dr"].Access.WildcardPrincipals = 0 })
	health.viol = func(day int, r *rand.Rand) string {
		x := r.Float64()
		switch {
		case x < 0.06:
			return "state"
		case x < 0.09:
			return "weaktls"
		case day > -15 && x < 0.12:
			return "unregistered"
		case day < -40 && x < 0.15:
			return "plaintext"
		}
		return ""
	}
	health.targetMonthPct, health.targetDayPct = 0.86, 0.55

	// ---------------- 3. FinLedger (EU, GDPR) --------------------------------
	fp := DefaultPolicy("EU")
	fp.AllowedProviders = []string{"aws", "azure"}
	fp.ComplianceProfile = []string{"GDPR", "DORA", "PSD2"}
	fp.ApprovedProcessors = []string{"backup.coldstore.eu"}
	fq := DefaultQuota("Enterprise")
	fq.Mode = "soft"
	fin := seedApp{
		app: m.App{AppID: "finledger-eu", AppName: "FinLedger-EU", Description: "EU payments ledger and customer profiles; GDPR / DORA scope, EU-only processing.",
			Owner: "ledger.viewer", Team: "Payments", Environment: "production", AppType: "standalone", Color: "#7c3aed", Policy: fp, Quota: fq,
			Tags: []m.DatasetTag{
				tag("payment-ledger", "FINANCIAL", "", "Payments", "Double-entry ledger", map[string]string{"residency": "EU", "retention": "10y"}),
				tag("customer-profiles", "PII", "", "CRM", "Customer KYC profiles", map[string]string{"residency": "EU"}),
				tag("fx-rates", "PUBLIC", "", "Treasury", "Published FX rates", nil),
			}},
		perDay: [2]int{16, 26},
		mut:    map[int][]func(map[string]*m.StorageAsset){},
	}
	fa := []m.StorageAsset{
		asset("ast_fl_ledger", "ledger-aurora", "database", "aws", "eu-central-1", "FINANCIAL", "payment-ledger", 2100),
		asset("ast_fl_prof", "customer-profiles", "database", "azure", "westeurope", "PII", "customer-profiles", 640),
		asset("ast_fl_rep", "ledger-reports", "object_bucket", "aws", "eu-west-1", "FINANCIAL", "payment-ledger", 380),
		asset("ast_fl_fx", "fx-rates-feed", "object_bucket", "aws", "eu-west-3", "PUBLIC", "fx-rates", 2),
	}
	fa[0].ReplicaRegions, fa[0].BackupRegions = []string{"aws:eu-west-1"}, []string{"aws:eu-central-1"}
	fa[2].ReplicaRegions = []string{"aws:us-east-1"} // analytics replica in the US (open, critical)
	fa[1].Encryption.KeyType, fa[1].Encryption.KeyLocation = "customer_managed", "azure:eastus"
	fa[3].Access.PublicRead, fa[3].Encryption.KeyType = true, "provider_managed"
	fin.assets = fa
	fin.mut[-5] = append(fin.mut[-5], func(as map[string]*m.StorageAsset) { as["ast_fl_rep"].ReplicaRegions = []string{"aws:us-east-1"} })
	fin.viol = func(day int, r *rand.Rand) string {
		x := r.Float64()
		switch {
		case day >= -5 && x < 0.10:
			return "foreign"
		case x < 0.03:
			return "thirdparty"
		case x < 0.05:
			return "untagged"
		}
		return ""
	}
	fin.targetMonthPct, fin.targetDayPct = 0.07, 0.05

	// ---------------- 4. Analytics sandbox (quota exhausted) -----------------
	sp := DefaultPolicy("IN")
	sp.AllowedProviders = []string{"gcp"}
	sp.KeyCustody = "provider_managed"
	sq := DefaultQuota("Sandbox")
	sb := seedApp{
		app: m.App{AppID: "analytics-sandbox", AppName: "Analytics-Sandbox", Description: "Data-science sandbox on Google Cloud (Mumbai/Delhi). Sandbox plan with tight hard limits.",
			Owner: "sandbox.dev", Team: "Data Science", Environment: "sandbox", AppType: "batch", Color: "#d97706", Policy: sp, Quota: sq,
			Tags: []m.DatasetTag{
				tag("model-features", "INTERNAL", "IN", "DS team", "Engineered features", nil),
				tag("citizen-sample", "PII", "", "DS team", "Sampled citizen records for model training", nil),
			}},
		perDay: [2]int{4, 9},
		mut:    map[int][]func(map[string]*m.StorageAsset){},
	}
	sa := []m.StorageAsset{
		asset("ast_sb_feat", "feature-store", "object_bucket", "gcp", "asia-south1", "INTERNAL", "model-features", 210),
		asset("ast_sb_train", "training-snapshots", "object_bucket", "gcp", "asia-south1", "PII", "citizen-sample", 95),
		asset("ast_sb_nb", "notebook-scratch", "block_volume", "gcp", "us-central1", "PII", "", 40),
	}
	sa[0].Encryption.KeyType = "provider_managed"
	sa[1].Access.PublicRead, sa[1].Encryption.KeyType, sa[1].Protection.AuditLog = true, "provider_managed", false
	sa[1].BackupRegions = []string{"gcp:asia-southeast1"}
	sa[2].Encryption = m.EncryptionConfig{AtRest: false, KeyType: "none"}
	sa[2].Transit.TLSEnforced = false
	sb.assets = sa
	sb.viol = func(day int, r *rand.Rand) string {
		x := r.Float64()
		switch {
		case x < 0.12:
			return "unapproved"
		case x < 0.20:
			return "thirdparty"
		case x < 0.28:
			return "untagged"
		}
		return ""
	}
	sb.targetMonthPct, sb.targetDayPct = 0.64, 1.0
	return []seedApp{citizen, health, fin, sb}
}

// Seed creates the demo workspace: 4 apps, 5 users, 60 days of history.
func Seed(s *Store) {
	s.mu.Lock()
	defer s.mu.Unlock()
	real := s.Now
	now := real()
	start := now.AddDate(0, 0, -60)
	apps := seedApps()
	r := rand.New(rand.NewSource(20261208))

	for _, sa := range apps {
		a := sa.app
		a.CreatedAt, a.UpdatedAt = start, start
		for i := range a.Tags {
			a.Tags[i].CreatedAt = start
		}
		a.Quota.WarningsFired = map[string]bool{}
		s.apps[a.AppID] = &a
		d := s.appData(a.AppID)
		for _, as := range sa.assets {
			c := as
			c.AppID, c.UpdatedAt = a.AppID, start
			d.Assets[c.AssetID] = &c
		}
		s.auditLocked(start, a.AppID, "admin", "app.provisioned", fmt.Sprintf("%s (%s), jurisdiction %s, plan %s", a.AppName, a.AppID, a.Policy.JurisdictionName, a.Quota.Plan))
	}
	for _, du := range DemoUsers {
		u := newUser(du.Username, du.Display, du.Password, du.Admin, start)
		for app, role := range du.Grants {
			grant(u, app, role, start)
		}
		s.users[u.Username] = u
		s.auditLocked(start, "", "admin", "admin.user_upsert", du.Username)
	}
	for _, sa := range apps {
		a := s.apps[sa.app.AppID]
		k := m.AppWorkspaceCredential{CredentialID: NewID("key"), AppID: a.AppID, Kind: m.CredIngestKey, Principal: "cloudtrail-connector", Role: m.RoleViewer,
			Scopes: []string{"ingest", "scan"}, KeyPrefix: "sk_ing_" + randHex(3), SecretHash: hashKey(randHex(20)), CreatedAt: start, CreatedBy: "admin"}
		a.Keys = append(a.Keys, k)
	}

	// day-by-day history, apps interleaved so the audit chain stays chronological
	for day := -60; day <= 0; day++ {
		dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, day)
		for _, sa := range apps {
			a := s.apps[sa.app.AppID]
			d := s.appData(a.AppID)
			for _, f := range sa.mut[day] {
				f(d.Assets)
			}
			if f := sa.appMut[day]; f != nil {
				f(a)
				s.auditLocked(dayStart.Add(time.Hour), a.AppID, a.Owner, "tags.updated", "imaging: residency label IN added")
			}
			scanAt := dayStart.Add(2 * time.Hour)
			if scanAt.After(now) {
				scanAt = now.Add(-time.Minute)
			}
			s.scanLocked(a, nil, "scheduler", scanAt)
			var assets []m.StorageAsset
			for _, x := range d.Assets {
				assets = append(assets, *x)
			}
			sort.Slice(assets, func(i, j int) bool { return assets[i].AssetID < assets[j].AssetID })
			g := Gen{R: r, App: *a, Assets: assets}
			n := sa.perDay[0] + r.Intn(sa.perDay[1]-sa.perDay[0]+1)
			var times []time.Time
			for i := 0; i < n; i++ {
				t := dayStart.Add(time.Duration(r.Int63n(int64(24 * time.Hour))))
				if t.After(now) {
					continue
				}
				times = append(times, t)
			}
			sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
			for _, t := range times {
				var ev m.TransmissionEvent
				if v := sa.viol(day, r); v != "" {
					ev = g.Violation(v, t)
				} else {
					ev = g.Compliant(t)
				}
				ev.Reporter = "cloudtrail-connector"
				s.ingestLocked(a, ev, "cloudtrail-connector", t)
			}
			end := dayStart.Add(23*time.Hour + 30*time.Minute)
			if end.After(now) {
				end = now
			}
			// the team triages: older transmission flags get resolved or acknowledged
			ids := make([]string, 0, len(d.Flags))
			for id := range d.Flags {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				f := d.Flags[id]
				if f.SubjectType != "transmission" || f.Status != "OPEN" {
					continue
				}
				age := end.Sub(f.LastSeen)
				switch {
				case age > 72*time.Hour && r.Float64() < 0.55:
					s.resolveFlagLocked(a.AppID, f, end.Add(-time.Duration(r.Intn(180))*time.Minute), a.Owner,
						pickNote(r), false)
				case age > 24*time.Hour && r.Float64() < 0.25:
					f.Status = "ACKNOWLEDGED"
					addTimeline(f, m.TimelineEntry{At: end.Add(-time.Hour), Action: "ACKNOWLEDGED", Actor: a.Owner, Note: "investigating with the integration owner", Score: s.scoreNow(a.AppID)})
				}
			}
			s.recomputeLocked(a.AppID, end, true)
		}
	}

	// quota usage consistent with the seeded month/day, then threshold events
	for _, sa := range apps {
		a := s.apps[sa.app.AppID]
		d := s.appData(a.AppID)
		dayKey, monthKey := now.UTC().Format("2006-01-02"), now.UTC().Format("2006-01")
		today, month := 0, 0
		for _, f := range d.Flows {
			if f.Event.Timestamp.UTC().Format("2006-01-02") == dayKey {
				today++
			}
			if f.Event.Timestamp.UTC().Format("2006-01") == monthKey {
				month++
			}
		}
		if a.AppID != "analytics-sandbox" {
			a.Quota.Plan = "Pilot" // limits are scaled to the demo's sampled traffic
		}
		l := &a.Quota.Limits
		if sa.targetMonthPct > 0 && month > 0 {
			l.EventsPerMonth = int(math.Ceil(float64(month) / sa.targetMonthPct))
			l.FlowEvaluationsPerMonth = l.EventsPerMonth
		}
		if sa.targetDayPct > 0 && today > 0 {
			l.EventsPerDay = int(math.Ceil(float64(today) / sa.targetDayPct))
		}
		a.Quota.Usage = m.QuotaUsage{DayKey: dayKey, MonthKey: monthKey, MonitoredAssets: len(d.Assets), ScanRunsToday: 1}
		rate := l.RatePerMinute
		l.RatePerMinute = 0
		for _, c := range []struct {
			name string
			used int
		}{{CEventsMonth, month}, {CFlowEvals, month}, {CEventsDay, today}} {
			_, limit := s.counterValues(a, c.name)
			startAt := int(math.Floor(0.79 * float64(limit)))
			if startAt > c.used {
				startAt = c.used
			}
			s.setCounter(a, c.name, startAt)
			if c.used > startAt {
				s.consumeLocked(a, []string{c.name}, c.used-startAt, "cloudtrail-connector", now.Add(-time.Duration(r.Intn(90))*time.Minute))
			}
		}
		l.RatePerMinute = rate
		s.recomputeLocked(a.AppID, now, true)
	}
	s.auditLocked(now, "", "system", "seed.completed", "demo workspace with 4 apps and 60 days of history")
}

func (s *Store) setCounter(a *m.App, c string, v int) {
	u := &a.Quota.Usage
	switch c {
	case CEventsDay:
		u.EventsToday = v
	case CEventsMonth:
		u.EventsMonth = v
	case CFlowEvals:
		u.FlowEvalsMonth = v
	}
}

func pickNote(r *rand.Rand) string {
	notes := []string{
		"Integration reconfigured to use the in-country endpoint",
		"Job owner confirmed; route decommissioned",
		"Connector patched to enforce TLS 1.2+ and tagging",
		"False positive confirmed after review; endpoint registered",
		"Replication rule removed by platform team",
	}
	return notes[r.Intn(len(notes))]
}
