package store

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/panaceavista/sovereignty-suite/internal/engine"
	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// Gen produces realistic telemetry for one app (used by the seeder, the
// scenario lab and the live feed). It only uses the app's own policy, tags and
// assets, so simulated data respects workspace segregation.
type Gen struct {
	R      *rand.Rand
	App    m.App
	Assets []m.StorageAsset
}

func (g Gen) pick(l []string) string {
	if len(l) == 0 {
		return ""
	}
	return l[g.R.Intn(len(l))]
}

// inRegions lists approved in-jurisdiction region keys for the app.
func (g Gen) inRegions() []string {
	p := g.App.Policy
	var out []string
	if len(p.AllowedRegions) > 0 {
		return p.AllowedRegions
	}
	for _, r := range engine.Regions {
		if contains(p.AllowedProviders, r.Provider) && contains(p.AllowedCountries, r.Country) && (len(p.AllowedStates) == 0 || contains(p.AllowedStates, r.State)) {
			out = append(out, r.Key())
		}
	}
	if len(out) == 0 {
		for _, r := range engine.Regions {
			if contains(p.AllowedCountries, r.Country) {
				out = append(out, r.Key())
			}
		}
	}
	return out
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func ep(key, endpoint string) m.Endpoint {
	p := strings.SplitN(key, ":", 2)
	e := m.Endpoint{Provider: p[0], Endpoint: endpoint}
	if len(p) == 2 {
		e.Region = p[1]
	}
	return e
}

func (g Gen) sensitiveTag() m.DatasetTag {
	var s []m.DatasetTag
	for _, t := range g.App.Tags {
		if engine.IsSensitive(g.App.Policy, t.DataClass) {
			s = append(s, t)
		}
	}
	if len(s) == 0 {
		if len(g.App.Tags) > 0 {
			return g.App.Tags[0]
		}
		return m.DatasetTag{Tag: "", DataClass: "PII"}
	}
	return s[g.R.Intn(len(s))]
}

func (g Gen) anyTag() m.DatasetTag {
	if len(g.App.Tags) == 0 {
		return m.DatasetTag{}
	}
	return g.App.Tags[g.R.Intn(len(g.App.Tags))]
}

func (g Gen) bytes(minMB, maxMB float64) int64 {
	lo, hi := math.Log(minMB), math.Log(maxMB)
	return int64(math.Exp(lo+g.R.Float64()*(hi-lo)) * (1 << 20))
}

func (g Gen) domesticPath(src, dst string) []m.Hop {
	var hops []m.Hop
	for _, k := range []string{src, dst} {
		if r, ok := engine.LookupRegionKey(k); ok {
			hops = append(hops, m.Hop{Provider: r.Provider, Region: r.Code, Country: r.Country, City: r.City})
		}
	}
	return hops
}

var kinds = []string{"replication", "api_call", "sync", "backup", "stream", "export"}

// Compliant returns a policy-compliant flow.
func (g Gen) Compliant(at time.Time) m.TransmissionEvent {
	in := g.inRegions()
	src := g.pick(in)
	if len(g.Assets) > 0 && g.R.Intn(3) > 0 {
		a := g.Assets[g.R.Intn(len(g.Assets))]
		if ok, _ := engine.RegionAllowed(g.App.Policy, a.Provider+":"+a.Region); ok && contains(g.App.Policy.AllowedProviders, a.Provider) {
			src = a.Provider + ":" + a.Region
		}
	}
	t := g.anyTag()
	dst := g.pick(g.atagRegions(t, in))
	proto, port := "HTTPS", 443
	switch g.R.Intn(5) {
	case 0:
		proto, port = "PostgreSQL", 5432
	case 1:
		proto, port = "gRPC", 443
	}
	// each route has a stable TLS version and a typical size, like real integrations
	h := routeHash(src + ">" + dst)
	tls := "1.3"
	if h%4 == 0 && g.App.Policy.MinTLS != "1.3" {
		tls = "1.2"
	}
	baseMB := 0.5 + float64(h%400)
	size := int64(baseMB * (0.6 + g.R.Float64()) * (1 << 20))
	ev := m.TransmissionEvent{Timestamp: at, Kind: g.pick(kinds[:5]), Source: ep(src, ""), Dest: ep(dst, ""), Protocol: proto, Port: port,
		Encrypted: true, TLSVersion: tls, Cipher: "TLS_AES_256_GCM_SHA384", Bytes: size, DatasetTag: t.Tag, DataClass: t.DataClass,
		Path: g.domesticPath(src, dst), Simulated: true}
	// approved processors sometimes receive data
	if len(g.App.Policy.ApprovedProcessors) > 0 && g.R.Intn(8) == 0 && g.atagAllowsCountry(t, g.App.Policy.ApprovedProcessors) {
		ev.Dest = m.Endpoint{Provider: "external", Endpoint: g.pick(g.App.Policy.ApprovedProcessors)}
		ev.Kind, ev.Path = "api_call", nil
		ev.Bytes = g.bytes(0.05, 20)
	}
	g.stableTLS(&ev)
	return ev
}

// atagRegions narrows candidate regions to those the ATAG allows.
func (g Gen) atagRegions(t m.DatasetTag, in []string) []string {
	if t.Tag == "" {
		return in
	}
	var out []string
	for _, k := range in {
		if engine.ATAGAllowsRegion(t, k) {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return in
	}
	return out
}

// atagAllowsCountry reports whether every approved processor sits inside the ATAG jurisdictions.
func (g Gen) atagAllowsCountry(t m.DatasetTag, hosts []string) bool {
	if t.Tag == "" {
		return true
	}
	for _, h := range hosts {
		if tp, ok := engine.LookupThirdParty(h); ok && !engine.JurisdictionAllowed(t.AllowedJurisdictions, tp.Country, "") {
			return false
		}
	}
	return true
}

// atagGap finds a sensitive ATAG and a region that the app policy allows but
// the ATAG does not (used by the ATAG scenarios).
func (g Gen) atagGap() (m.DatasetTag, string, bool) {
	for _, t := range g.App.Tags {
		if !engine.IsSensitive(g.App.Policy, t.DataClass) {
			continue
		}
		for _, k := range g.inRegions() {
			if !engine.ATAGAllowsRegion(t, k) {
				return t, k, true
			}
		}
	}
	return m.DatasetTag{}, "", false
}

func (g Gen) foreignRegion() string {
	for _, k := range []string{"aws:us-east-1", "azure:eastus", "gcp:us-central1", "aws:ap-southeast-1"} {
		if ok, _ := engine.RegionAllowed(g.App.Policy, k); !ok {
			return k
		}
	}
	return "aws:me-central-1"
}

func (g Gen) unapprovedDomestic() string {
	p := g.App.Policy
	var opts []string
	for _, r := range engine.Regions {
		if contains(p.AllowedCountries, r.Country) && !contains(p.AllowedProviders, r.Provider) {
			opts = append(opts, r.Key())
		}
	}
	if len(opts) == 0 {
		return g.foreignRegion()
	}
	sort.Strings(opts)
	return opts[g.R.Intn(len(opts))]
}

// Violation builds a single flow that should trigger the named rule family.
func (g Gen) Violation(kind string, at time.Time) m.TransmissionEvent {
	ev := g.Compliant(at)
	if ev.Dest.Provider == "external" || len(ev.Path) == 0 {
		dst := g.pick(g.inRegions())
		ev.Dest, ev.Kind = ep(dst, ""), "sync"
		ev.Path = g.domesticPath(ev.Source.Provider+":"+ev.Source.Region, dst)
		if len(ev.Path) == 0 {
			ev.Path = []m.Hop{{Country: firstCountry(g.App.Policy)}}
		}
	}
	t := g.sensitiveTag()
	ev.DatasetTag, ev.DataClass = t.Tag, t.DataClass
	if ev.Dest.Provider != "external" && !engine.ATAGAllowsRegion(t, ev.Dest.Provider+":"+ev.Dest.Region) {
		dst := g.pick(g.atagRegions(t, g.inRegions()))
		ev.Dest = ep(dst, "")
		ev.Path = g.domesticPath(ev.Source.Provider+":"+ev.Source.Region, dst)
		if len(ev.Path) == 0 {
			ev.Path = []m.Hop{{Country: firstCountry(g.App.Policy)}}
		}
	}
	switch kind {
	case "foreign":
		dst := g.foreignRegion()
		ev.Kind, ev.Dest = "replication", ep(dst, "")
		ev.Bytes = int64(float64(ev.Bytes) * (1 + 2*g.R.Float64()))
		ev.Path = g.domesticPath(ev.Source.Provider+":"+ev.Source.Region, dst)
	case "unapproved":
		dst := g.unapprovedDomestic()
		ev.Kind, ev.Dest, ev.Path = "sync", ep(dst, ""), g.domesticPath(ev.Source.Provider+":"+ev.Source.Region, dst)
	case "thirdparty":
		ev.Kind, ev.Dest, ev.Path = "api_call", m.Endpoint{Provider: "external", Endpoint: g.pick([]string{"api.trackly-analytics.io", "ml.inferhub.ai", "ingest.logvault.cloud"})}, nil
		ev.Bytes = g.bytes(5, 400)
	case "plaintext":
		ev.Kind, ev.Protocol, ev.Port, ev.Encrypted, ev.TLSVersion, ev.Cipher = "export", "FTP", 21, false, "", ""
		ev.Bytes = g.bytes(50, 2000)
	case "weaktls":
		ev.TLSVersion, ev.Cipher = g.pick([]string{"1.0", "1.1"}), "TLS_RSA_WITH_3DES_EDE_CBC_SHA"
	case "untagged":
		ev.DatasetTag, ev.DataClass = "", ""
		ev.Kind, ev.Bytes = "export", g.bytes(1500, 50000)
	case "unregistered":
		ev.DatasetTag, ev.DataClass = g.pick([]string{"tmp-dump", "legacy-export", "misc-data"}), ""
	case "transit":
		ev.Path = []m.Hop{ev.Path[0], {Country: "SG", City: "Singapore", ASN: "AS7473"}, {Country: firstCountry(g.App.Policy), City: "return"}}
		if len(ev.Path) > 0 && ev.Path[0].Country == "" {
			ev.Path[0].Country = firstCountry(g.App.Policy)
		}
	case "state":
		p := g.App.Policy
		for _, r := range engine.Regions {
			if contains(p.AllowedCountries, r.Country) && contains(p.AllowedProviders, r.Provider) && len(p.AllowedStates) > 0 && !contains(p.AllowedStates, r.State) {
				ev.Dest, ev.Path = ep(r.Key(), ""), g.domesticPath(ev.Source.Provider+":"+ev.Source.Region, r.Key())
				break
			}
		}
	}
	if kind != "weaktls" {
		g.stableTLS(&ev)
	}
	return ev
}

// stableTLS gives every route one TLS version, as real integrations have.
func (g Gen) stableTLS(ev *m.TransmissionEvent) {
	if !ev.Encrypted {
		return
	}
	k := engine.RouteKey(ev.Source, ev.Dest)
	ev.TLSVersion = "1.3"
	if routeHash(k)%4 == 0 && g.App.Policy.MinTLS != "1.3" {
		ev.TLSVersion = "1.2"
	}
}

func routeHash(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func firstCountry(p m.SovereigntyPolicy) string {
	if len(p.AllowedCountries) > 0 {
		return p.AllowedCountries[0]
	}
	return "IN"
}

// ---------------------------------------------------------------- scenarios

// Scenario is a one-click test case in the Scenario Lab.
type Scenario struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Area        string   `json:"area"` // transmission | storage | quota | baseline
	Expect      []string `json:"expect"`
}

// Scenarios lists the lab scenarios available for an app.
func (s *Store) Scenarios(appID string) []Scenario {
	a, err := s.App(appID)
	if err != nil {
		return nil
	}
	j := a.Policy.JurisdictionName
	list := []Scenario{
		{"compliant-batch", "Normal traffic (25 compliant transfers)", "Encrypted, tagged transfers between approved in-jurisdiction regions. Nothing should be flagged.", "baseline", nil},
		{"foreign-replication", "Replicate sensitive data abroad", "A replication job copies a sensitive dataset to a region outside " + j + ".", "transmission", []string{"TX-JUR-001"}},
		{"unapproved-cloud", "Sync to an unapproved cloud provider", "Data moves from the approved environment to a provider that is not on the app's approved list.", "transmission", []string{"TX-CLD-001"}},
		{"third-party-upload", "Upload to an unapproved third-party API", "Sensitive records are posted to an external SaaS endpoint that is not an approved processor.", "transmission", []string{"TX-3P-001"}},
		{"plaintext-export", "Plaintext FTP export", "An export of a sensitive dataset runs over FTP (port 21). Its ATAG requires encryption in transit.", "transmission", []string{"TX-ATG-003"}},
		{"tls-downgrade", "TLS downgrade on an established route", "A route that normally uses TLS 1.3 suddenly negotiates TLS 1.0 with a 3DES cipher.", "transmission", []string{"TX-ENC-003", "TX-ENC-002", "TX-ENC-004"}},
		{"untagged-bulk", "Transfer with no ATAG", "A large export carries no ATAG, so its obligations are unknown.", "transmission", []string{"TX-TAG-001"}},
		{"transit-hop", "Domestic transfer routed through a foreign hop", "Both ends are in-jurisdiction but packets transit Singapore.", "transmission", []string{"TX-RTE-001"}},
		{"volume-spike", "Exfiltration-sized volume spike", "Six normal transfers on one route establish a baseline, then one transfer is ~40x larger.", "transmission", []string{"TX-VOL-001"}},
		{"storage-public", "Make a sensitive store publicly readable", "A storage asset holding sensitive data is switched to public read, then scanned.", "storage", []string{"ST-ACC-002"}},
		{"storage-foreign-backup", "Backups copied abroad", "A backup policy adds a vault outside the jurisdiction; the scan catches it.", "storage", []string{"ST-RES-003"}},
		{"storage-key-abroad", "Encryption key moved abroad", "A storage asset's KMS key is re-created in a foreign region.", "storage", []string{"ST-ENC-002"}},
		{"storage-new-unencrypted", "Register an unencrypted database", "A new database with no encryption at rest is added (uses a monitored-asset slot) and scanned.", "storage", []string{"ST-ENC-001"}},
		{"remediate-all", "Apply all recommended fixes", "Applies every remediation to INSECURE assets and rescans; storage flags auto-resolve.", "storage", nil},
		{"quota-burst", "Burst 300 events (quota test)", "Sends 300 compliant events at once to exercise 80% / 95% warnings, the rate limit and hard/soft enforcement.", "quota", []string{"QTA-080", "QTA-095", "QTA-100"}},
	}
	g := Gen{App: a, R: rand.New(rand.NewSource(1))}
	if t, k, ok := g.atagGap(); ok {
		list = append(list,
			Scenario{"atag-jurisdiction", "Send an ATAG dataset where its ATAG forbids", fmt.Sprintf("ATAG %q is copied to %s: allowed by the app policy, but outside what the ATAG allows.", t.Tag, k), "atag", []string{atagRuleFor(t, k)}},
			Scenario{"storage-atag-replica", "Add a replica outside the ATAG", fmt.Sprintf("A store carrying ATAG %q gets a replica in %s, which the ATAG does not allow; the scan catches it.", t.Tag, k), "atag", []string{atagStorageRuleFor(t, k)}})
	}
	if len(s.Assets(appID)) > 0 {
		list = append(list, Scenario{"atag-inherit", "Untagged export inherits its ATAG", "A connector reports an export from a tagged store without a tag. The flow inherits the store's ATAG, so the foreign destination is judged against it.", "atag", []string{"TX-JUR-001"}})
	}
	if len(a.Policy.AllowedStates) > 0 {
		list = append(list, Scenario{"state-breach", "Transfer to another state", "Data leaves the approved state(s) " + strings.Join(a.Policy.AllowedStates, ", ") + " for another state.", "transmission", []string{"TX-JUR-003"}})
	}
	return list
}

// ScenarioResult reports what a scenario did.
type ScenarioResult struct {
	Scenario    Scenario                  `json:"scenario"`
	Sent        int                       `json:"sent"`
	Accepted    int                       `json:"accepted"`
	Flagged     int                       `json:"flagged"`
	Rules       map[string]int            `json:"rules"`
	Flows       []m.TransmissionFlagEvent `json:"flows,omitempty"`
	Notes       []string                  `json:"notes"`
	Quota       *QuotaError               `json:"quota_error,omitempty"`
	ScoreBefore float64                   `json:"score_before"`
	ScoreAfter  float64                   `json:"score_after"`
}

func (s *Store) gen(appID string, seed int64) (Gen, error) {
	a, err := s.App(appID)
	if err != nil {
		return Gen{}, err
	}
	s.mu.RLock()
	var assets []m.StorageAsset
	for _, x := range s.appData(appID).Assets {
		assets = append(assets, *x)
	}
	s.mu.RUnlock()
	sort.Slice(assets, func(i, j int) bool { return assets[i].AssetID < assets[j].AssetID })
	return Gen{R: rand.New(rand.NewSource(seed)), App: a, Assets: assets}, nil
}

// RunScenario executes one lab scenario as principal.
func (s *Store) RunScenario(appID, id, principal string) (ScenarioResult, error) {
	var sc *Scenario
	for _, x := range s.Scenarios(appID) {
		if x.ID == id {
			x := x
			sc = &x
		}
	}
	if sc == nil {
		return ScenarioResult{}, ErrNotFound
	}
	before, _ := s.Assessment(appID, false)
	res := ScenarioResult{Scenario: *sc, Rules: map[string]int{}, ScoreBefore: before.Score, Notes: []string{}}
	g, err := s.gen(appID, time.Now().UnixNano())
	if err != nil {
		return res, err
	}
	actor := principal + " (scenario lab)"
	now := s.Now()
	var evs []m.TransmissionEvent
	switch id {
	case "compliant-batch":
		for i := 0; i < 25; i++ {
			evs = append(evs, g.Compliant(now))
		}
	case "quota-burst":
		for i := 0; i < 300; i++ {
			evs = append(evs, g.Compliant(now))
		}
	case "foreign-replication":
		evs = append(evs, g.Violation("foreign", now))
	case "unapproved-cloud":
		evs = append(evs, g.Violation("unapproved", now))
	case "third-party-upload":
		evs = append(evs, g.Violation("thirdparty", now))
	case "plaintext-export":
		evs = append(evs, g.Violation("plaintext", now))
	case "untagged-bulk":
		evs = append(evs, g.Violation("untagged", now))
	case "transit-hop":
		evs = append(evs, g.Violation("transit", now))
	case "state-breach":
		evs = append(evs, g.Violation("state", now))
	case "atag-jurisdiction":
		t, k, ok := g.atagGap()
		if !ok {
			res.Notes = append(res.Notes, "Every ATAG allows every approved region. Restrict an ATAG on the ATAG page, then run this again.")
			break
		}
		ev := g.Compliant(now)
		ev.Kind, ev.Dest, ev.DatasetTag, ev.DataClass = "replication", ep(k, ""), t.Tag, t.DataClass
		ev.Path = g.domesticPath(ev.Source.Provider+":"+ev.Source.Region, k)
		evs = append(evs, ev)
		res.Notes = append(res.Notes, fmt.Sprintf("ATAG %s allows %s; destination %s", t.Tag, strings.Join(append(append([]string{}, t.AllowedJurisdictions...), t.AllowedClouds...), ", "), k))
	case "atag-inherit":
		var src *m.StorageAsset
		for i := range g.Assets {
			if g.Assets[i].DatasetTag != "" && engine.IsSensitive(g.App.Policy, g.Assets[i].DataClass) {
				src = &g.Assets[i]
				break
			}
		}
		if src == nil && len(g.Assets) > 0 {
			src = &g.Assets[0]
		}
		if src == nil {
			break
		}
		dst := g.foreignRegion()
		evs = append(evs, m.TransmissionEvent{Timestamp: now, Kind: "export", SourceAsset: src.AssetID, Dest: ep(dst, ""), Protocol: "HTTPS", Port: 443,
			Encrypted: true, TLSVersion: "1.3", Cipher: "TLS_AES_256_GCM_SHA384", Bytes: g.bytes(200, 900), Simulated: true,
			Path: g.domesticPath(src.Provider+":"+src.Region, dst)})
		res.Notes = append(res.Notes, fmt.Sprintf("Flow names source_asset %s and no tag; it inherits ATAG %q.", src.Name, src.DatasetTag))
	case "tls-downgrade":
		base := g.Compliant(now)
		base.TLSVersion, base.Protocol, base.Port = "1.3", "HTTPS", 443
		down := base
		down.EventID, down.TLSVersion, down.Cipher = "", "1.0", "TLS_RSA_WITH_3DES_EDE_CBC_SHA"
		evs = append(evs, base, down)
	case "volume-spike":
		base := g.Compliant(now)
		for i := 0; i < 6; i++ {
			e := base
			e.Bytes = g.bytes(80, 120)
			evs = append(evs, e)
		}
		spike := base
		spike.Bytes = 40 * 100 * (1 << 20)
		evs = append(evs, spike)
	}
	if len(evs) > 0 {
		res.Sent = len(evs)
		acc, qe, err := s.IngestTransmissions(appID, evs, actor)
		if err != nil {
			return res, err
		}
		res.Quota = qe
		res.Accepted = len(acc)
		for _, r := range acc {
			if len(r.Hits) > 0 {
				res.Flagged++
				for _, h := range r.Hits {
					res.Rules[h.RuleID]++
				}
			}
		}
		if len(acc) <= 10 {
			res.Flows = acc
		} else {
			res.Flows = acc[len(acc)-5:]
		}
		if qe != nil {
			res.Notes = append(res.Notes, fmt.Sprintf("Quota stopped the batch after %d of %d events: %s", len(acc), len(evs), qe.Message))
		}
	}
	// storage scenarios
	mutate := func(pick func(m.StorageAsset) bool, f func(*m.StorageAsset) string) {
		var target *m.StorageAsset
		for i := range g.Assets {
			if pick(g.Assets[i]) {
				target = &g.Assets[i]
				break
			}
		}
		if target == nil && len(g.Assets) > 0 {
			target = &g.Assets[0]
		}
		if target == nil {
			res.Notes = append(res.Notes, "No storage assets are registered for this app.")
			return
		}
		note := f(target)
		if _, qe, err := s.UpsertAsset(appID, *target, actor); err != nil || qe != nil {
			res.Notes = append(res.Notes, fmt.Sprintf("Update failed: %v %v", err, qe))
			res.Quota = qe
			return
		}
		res.Notes = append(res.Notes, note)
		run, audits, qe, _ := s.RunScan(appID, []string{target.AssetID}, actor)
		if qe != nil {
			res.Quota = qe
			res.Notes = append(res.Notes, "Scan rejected: "+qe.Message)
			return
		}
		for _, au := range audits {
			res.Notes = append(res.Notes, fmt.Sprintf("Scan %s: %s is %s (posture %d)", run.ID, target.Name, au.Verdict, au.PostureScore))
			for _, c := range au.Checks {
				if c.Status != "pass" {
					res.Rules[c.CheckID]++
				}
			}
		}
	}
	sensitive := func(a m.StorageAsset) bool { return engine.IsSensitive(g.App.Policy, a.DataClass) }
	switch id {
	case "storage-public":
		mutate(func(a m.StorageAsset) bool { return sensitive(a) && !a.Access.PublicRead && a.Kind == "object_bucket" }, func(a *m.StorageAsset) string {
			a.Access.PublicRead = true
			return a.Name + ": public read enabled"
		})
	case "storage-atag-replica":
		t, k, ok := g.atagGap()
		if !ok {
			res.Notes = append(res.Notes, "Every ATAG allows every approved region.")
			break
		}
		mutate(func(a m.StorageAsset) bool { return strings.EqualFold(a.DatasetTag, t.Tag) }, func(a *m.StorageAsset) string {
			if !strings.EqualFold(a.DatasetTag, t.Tag) {
				a.DatasetTag, a.DataClass = t.Tag, t.DataClass
			}
			a.ReplicaRegions = append(a.ReplicaRegions, k)
			return a.Name + ": replica added in " + k + " (ATAG " + t.Tag + ")"
		})
	case "storage-foreign-backup":
		mutate(func(a m.StorageAsset) bool { return sensitive(a) }, func(a *m.StorageAsset) string {
			r := g.foreignRegion()
			a.BackupRegions = append(a.BackupRegions, r)
			return a.Name + ": backup copy added in " + r
		})
	case "storage-key-abroad":
		mutate(func(a m.StorageAsset) bool { return a.Encryption.AtRest }, func(a *m.StorageAsset) string {
			a.Encryption.KeyLocation = g.foreignRegion()
			return a.Name + ": KMS key moved to " + a.Encryption.KeyLocation
		})
	case "storage-new-unencrypted":
		reg := g.pick(g.inRegions())
		p := strings.SplitN(reg, ":", 2)
		as := m.StorageAsset{Name: fmt.Sprintf("tmp-reporting-db-%d", g.R.Intn(900)+100), Kind: "database", Provider: p[0], Region: p[1], DataClass: g.sensitiveTag().DataClass,
			DatasetTag: g.sensitiveTag().Tag, SizeGB: 42, Encryption: m.EncryptionConfig{AtRest: false, KeyType: "none"},
			Access: m.AccessConfig{AdminPrincipals: 3}, Transit: m.TransitConfig{TLSEnforced: true, MinTLS: "1.2"}, Protection: m.ProtectionConfig{AuditLog: true}, Source: "simulated"}
		created, qe, err := s.UpsertAsset(appID, as, actor)
		if err != nil {
			return res, err
		}
		if qe != nil {
			res.Quota = qe
			res.Notes = append(res.Notes, "Asset rejected: "+qe.Message)
			break
		}
		res.Notes = append(res.Notes, "Registered "+created.Name+" (no encryption at rest)")
		if _, audits, qe, _ := s.RunScan(appID, []string{created.AssetID}, actor); qe != nil {
			res.Quota = qe
			res.Notes = append(res.Notes, "Scan rejected: "+qe.Message)
		} else {
			for _, au := range audits {
				res.Notes = append(res.Notes, fmt.Sprintf("%s is %s (posture %d)", created.Name, au.Verdict, au.PostureScore))
				for _, c := range au.Checks {
					if c.Status != "pass" {
						res.Rules[c.CheckID]++
					}
				}
			}
		}
	case "remediate-all":
		fixed := 0
		for _, v := range s.Assets(appID) {
			if v.Audit != nil && v.Audit.Verdict == "INSECURE" {
				_, done, qe, _ := s.RemediateAsset(appID, v.Asset.AssetID, nil, actor)
				if qe != nil {
					res.Quota = qe
					res.Notes = append(res.Notes, "Rescan rejected: "+qe.Message)
					break
				}
				fixed++
				res.Notes = append(res.Notes, fmt.Sprintf("%s: applied %d fixes", v.Asset.Name, len(done)))
			}
		}
		if fixed == 0 {
			res.Notes = append(res.Notes, "No INSECURE assets to remediate.")
		}
	}
	after, _ := s.Assessment(appID, true)
	res.ScoreAfter = after.Score
	s.Audit(appID, actor, "scenario.run", fmt.Sprintf("%s: sent %d, flagged %d, score %.1f → %.1f", id, res.Sent, res.Flagged, res.ScoreBefore, res.ScoreAfter))
	return res, nil
}

// ---------------------------------------------------------------- live feed

// SetLiveFeed starts/stops a background generator for an app.
func (s *Store) SetLiveFeed(appID, principal string, on bool, every time.Duration) error {
	if _, err := s.App(appID); err != nil {
		return err
	}
	s.mu.Lock()
	stop := s.live[appID]
	if stop != nil {
		close(stop)
		delete(s.live, appID)
	}
	if !on {
		s.auditLocked(s.Now(), appID, principal, "simulation.live_feed_stopped", "")
		s.mu.Unlock()
		return nil
	}
	if every < time.Second {
		every = 3 * time.Second
	}
	ch := make(chan struct{})
	s.live[appID] = ch
	s.auditLocked(s.Now(), appID, principal, "simulation.live_feed_started", "every "+every.String())
	s.mu.Unlock()
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		n := int64(0)
		for {
			select {
			case <-ch:
				return
			case <-t.C:
				n++
				g, err := s.gen(appID, time.Now().UnixNano()+n)
				if err != nil {
					return
				}
				var ev m.TransmissionEvent
				if g.R.Intn(100) < 14 {
					ev = g.Violation(g.pick([]string{"foreign", "unapproved", "thirdparty", "plaintext", "weaktls", "untagged", "unregistered", "transit"}), s.Now())
				} else {
					ev = g.Compliant(s.Now())
				}
				if _, qe, _ := s.IngestTransmissions(appID, []m.TransmissionEvent{ev}, "live-feed"); qe != nil {
					s.mu.Lock()
					if s.live[appID] == ch {
						close(ch)
						delete(s.live, appID)
					}
					s.auditLocked(s.Now(), appID, "live-feed", "simulation.live_feed_paused", "quota: "+qe.Message)
					s.mu.Unlock()
					return
				}
			}
		}
	}()
	return nil
}

// LiveFeedOn reports whether the generator is running.
func (s *Store) LiveFeedOn(appID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.live[appID] != nil
}

func atagRuleFor(t m.DatasetTag, key string) string {
	r, _ := engine.LookupRegionKey(key)
	if !engine.JurisdictionAllowed(t.AllowedJurisdictions, r.Country, r.State) {
		return "TX-ATG-001"
	}
	return "TX-ATG-002"
}

func atagStorageRuleFor(t m.DatasetTag, key string) string {
	r, _ := engine.LookupRegionKey(key)
	if !engine.JurisdictionAllowed(t.AllowedJurisdictions, r.Country, r.State) {
		return "ST-ATG-001"
	}
	return "ST-ATG-002"
}
