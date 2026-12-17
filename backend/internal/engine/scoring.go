package engine

import (
	"fmt"
	"math"
	"sort"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// Sub-score weights (sum = 100). Documented in docs/SCORING.md.
const (
	WResidency     = 30.0
	WTransmission  = 25.0
	WKeyCustody    = 20.0
	WAccess        = 15.0
	WObservability = 10.0
)

// ClassWeight makes sensitive data count more in every weighted average.
func ClassWeight(p m.SovereigntyPolicy, class string) float64 {
	switch {
	case IsSensitive(p, class):
		return 3
	case class == "PUBLIC":
		return 1
	default:
		return 2
	}
}

// FlowPenalty is the integrity loss (0..100) of one flow given its worst hit.
var FlowPenalty = map[m.Severity]float64{m.SevCritical: 100, m.SevHigh: 60, m.SevMedium: 30, m.SevLow: 10, m.SevNone: 0}

// Tiers maps the score to a rating tier.
func Tier(score float64) (string, string) {
	switch {
	case score >= 90:
		return "S1", "Fully Sovereign"
	case score >= 75:
		return "S2", "Substantially Sovereign"
	case score >= 55:
		return "S3", "Partially Sovereign"
	case score >= 35:
		return "S4", "Limited Sovereignty"
	}
	return "S5", "Non-Sovereign"
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// AssessInput is everything the scorer needs for one app.
type AssessInput struct {
	App       m.App
	Assets    []m.StorageAsset
	Audits    map[string]m.StorageAssetAudit // latest audit per asset
	Flows     []m.TransmissionFlagEvent      // window
	OpenFlags []m.FlagHistoryRecord
	Now       time.Time
	Window    int
}

// Assess computes the Degree of Sovereignty with sub-scores and reason codes.
//
//	score = Σ weight_i × subscore_i / 100  − open-flag penalties, then tier caps
//
// Every point lost is attributed to a reason code that references the asset,
// route or flag responsible, so the number is fully explainable.
func Assess(in AssessInput) m.SovereigntyAssessment {
	p := in.App.Policy
	a := m.SovereigntyAssessment{AppID: in.App.AppID, ComputedAt: in.Now, WindowDays: in.Window, Stats: map[string]int{}}
	var reasons []m.ReasonCode
	addReason := func(code, sub string, pts float64, detail, ref string) {
		if pts > -0.05 {
			return
		}
		reasons = append(reasons, m.ReasonCode{Code: code, SubScore: sub, Points: round1(pts), Detail: detail, Reference: ref})
	}

	// ---------- 1. Data residency (30) --------------------------------
	var wSum, resSum float64
	type assetRes struct {
		a     m.StorageAsset
		w     float64
		score float64
		notes []string
	}
	var ar []assetRes
	for _, as := range in.Assets {
		w := ClassWeight(p, as.DataClass)
		s := 0.0
		var notes []string
		if ok, r := RegionAllowed(p, as.Provider+":"+as.Region); ok {
			s += 40
		} else {
			notes = append(notes, "primary in "+cname(r.Country))
		}
		frac := func(keys []string, pts float64, what string) {
			if len(keys) == 0 {
				s += pts
				return
			}
			in := 0
			for _, k := range keys {
				if ok, _ := RegionAllowed(p, k); ok {
					in++
				}
			}
			s += pts * float64(in) / float64(len(keys))
			if in < len(keys) {
				notes = append(notes, fmt.Sprintf("%d/%d %s abroad", len(keys)-in, len(keys), what))
			}
		}
		frac(as.ReplicaRegions, 20, "replicas")
		frac(as.BackupRegions, 20, "backups")
		one := func(k string, pts float64, what string) {
			if k == "" {
				s += pts
				return
			}
			if ok, r := RegionAllowed(p, k); ok {
				s += pts
			} else {
				notes = append(notes, what+" in "+cname(r.Country))
			}
		}
		one(as.ComputeRegion, 10, "compute")
		one(as.MemoryRegion, 10, "cache")
		ar = append(ar, assetRes{as, w, s, notes})
		wSum += w
		resSum += w * s
	}
	residency := 100.0
	if wSum > 0 {
		residency = resSum / wSum
		for _, x := range ar {
			loss := WResidency * x.w * (100 - x.score) / 100 / wSum
			if len(x.notes) > 0 {
				addReason("RES-OUT-OF-JURISDICTION", "residency", -loss, fmt.Sprintf("%s: %s", x.a.Name, joinN(x.notes)), x.a.AssetID)
			}
		}
	}

	// ---------- 2. Transmission integrity (25) -------------------------
	var fW, fSum float64
	var encBytes, totBytes float64
	type routeLoss struct {
		loss  float64
		n     int
		rules map[string]int
	}
	routes := map[string]*routeLoss{}
	flagged := 0
	for _, f := range in.Flows {
		w := ClassWeight(p, f.Event.DataClass)
		pen := FlowPenalty[f.MaxSeverity]
		fW += w
		fSum += w * (100 - pen)
		b := float64(f.Event.Bytes)
		totBytes += b
		plain := false
		for _, h := range f.Hits {
			if h.RuleID == "TX-ENC-001" || h.RuleID == "TX-ATG-003" {
				plain = true
			}
		}
		if !plain {
			encBytes += b
		}
		if len(f.Hits) > 0 {
			flagged++
			k := RouteKey(f.Event.Source, f.Event.Dest)
			rl := routes[k]
			if rl == nil {
				rl = &routeLoss{rules: map[string]int{}}
				routes[k] = rl
			}
			rl.loss += w * pen
			rl.n++
			for _, h := range f.Hits {
				rl.rules[h.RuleID]++
			}
		}
	}
	transmission := 100.0
	if fW > 0 {
		transmission = fSum / fW
		for k, rl := range routes {
			loss := WTransmission * rl.loss / 100 / fW
			addReason("TX-FLAGGED-ROUTE", "transmission", -loss, fmt.Sprintf("%d flagged transfer(s) on %s (%s)", rl.n, k, ruleList(rl.rules)), k)
		}
	}
	a.Stats["flows_window"] = len(in.Flows)
	a.Stats["flows_flagged"] = flagged

	// ---------- 3. Encryption & key custody (20) -----------------------
	var kW, kSum float64
	for _, as := range in.Assets {
		w := ClassWeight(p, as.DataClass)
		e := as.Encryption
		s := 0.0
		why := ""
		switch {
		case !e.AtRest || e.KeyType == "none":
			s, why = 0, "unencrypted at rest"
		default:
			switch e.KeyType {
			case "hsm":
				s = 100
			case "customer_managed":
				s = 90
			default:
				s = 60
				if p.KeyCustody == "in_jurisdiction_kms" || p.KeyCustody == "hsm" {
					s, why = 50, "provider-managed key where policy requires "+p.KeyCustody
				}
			}
			if ok, r := RegionAllowed(p, nz(e.KeyLocation, as.Provider+":"+as.Region)); !ok {
				s, why = 20, "key held in "+cname(r.Country)
			} else if p.KeyCustody == "hsm" && e.KeyType == "customer_managed" {
				s, why = 75, "software key where policy requires HSM"
			}
		}
		kW += w
		kSum += w * s
		if why != "" {
			addReason("KEY-CUSTODY", "key_custody", -WKeyCustody*0.7*w*(100-s)/100/math.Max(1, totalWeight(p, in.Assets)), as.Name+": "+why, as.AssetID)
		}
	}
	assetKey := 100.0
	if kW > 0 {
		assetKey = kSum / kW
	}
	encRatio := 100.0
	if totBytes > 0 {
		encRatio = 100 * encBytes / totBytes
		if encRatio < 99.95 {
			addReason("TX-PLAINTEXT-BYTES", "key_custody", -WKeyCustody*0.3*(100-encRatio)/100, fmt.Sprintf("%.1f%% of transferred bytes were unencrypted in transit", 100-encRatio), "")
		}
	}
	keyCustody := 0.7*assetKey + 0.3*encRatio

	// ---------- 4. Access exposure (15) --------------------------------
	var xW, xSum float64
	for _, as := range in.Assets {
		w := ClassWeight(p, as.DataClass)
		s := 100.0
		var notes []string
		if as.Access.PublicWrite {
			s -= 100
			notes = append(notes, "public write")
		}
		if as.Access.PublicRead {
			if as.DataClass == "PUBLIC" {
				s -= 10
			} else {
				s -= 70
			}
			notes = append(notes, "public read")
		}
		if as.Access.WildcardPrincipals > 0 {
			s -= math.Min(50, 25*float64(as.Access.WildcardPrincipals))
			notes = append(notes, fmt.Sprintf("%d wildcard grant(s)", as.Access.WildcardPrincipals))
		}
		if as.Access.AdminPrincipals > 5 {
			s -= 15
			notes = append(notes, fmt.Sprintf("%d admins", as.Access.AdminPrincipals))
		}
		if !as.Transit.TLSEnforced {
			s -= 20
			notes = append(notes, "TLS not enforced")
		} else if TLSRank(as.Transit.MinTLS) < TLSRank(nz(p.MinTLS, "1.2")) {
			s -= 10
			notes = append(notes, "accepts TLS "+as.Transit.MinTLS)
		}
		s = math.Max(0, s)
		xW += w
		xSum += w * s
		if len(notes) > 0 {
			addReason("ACCESS-EXPOSURE", "access", -WAccess*w*(100-s)/100/math.Max(1, totalWeight(p, in.Assets)), as.Name+": "+joinN(notes), as.AssetID)
		}
	}
	access := 100.0
	if xW > 0 {
		access = xSum / xW
	}

	// ---------- 5. Observability & tag coverage (10) -------------------
	logged, n := 0.0, 0.0
	for _, as := range in.Assets {
		n++
		if as.Protection.AuditLog {
			logged += 0.5
		}
		if as.Protection.Versioning || (as.Kind != "object_bucket" && as.Kind != "database" && as.Kind != "file_share") {
			logged += 0.5
		}
	}
	logCov := 100.0
	if n > 0 {
		logCov = 100 * logged / n
	}
	tagged, items := 0.0, 0.0
	for _, as := range in.Assets {
		items++
		if _, ok := FindTag(in.App.Tags, as.DatasetTag); ok {
			tagged++
		}
	}
	for _, f := range in.Flows {
		items++
		if _, ok := FindTag(in.App.Tags, f.Event.DatasetTag); ok {
			tagged++
		}
	}
	tagCov := 100.0
	if items > 0 {
		tagCov = 100 * tagged / items
	}
	observ := 0.5*logCov + 0.5*tagCov
	if logCov < 100 {
		addReason("LOGGING-GAPS", "observability", -WObservability*0.5*(100-logCov)/100, fmt.Sprintf("audit logging / versioning coverage %.0f%%", logCov), "")
	}
	if tagCov < 100 {
		addReason("TAG-COVERAGE", "observability", -WObservability*0.5*(100-tagCov)/100, fmt.Sprintf("%.0f%% of assets and flows carry a registered ATAG", tagCov), "")
	}

	subs := []m.SubScore{
		{Key: "residency", Label: "Data residency", Weight: WResidency, Score: round1(residency), Summary: "Primary, replica, backup, compute and cache placement inside the jurisdiction"},
		{Key: "transmission", Label: "Transmission integrity", Weight: WTransmission, Score: round1(transmission), Summary: fmt.Sprintf("%d of %d transfers in the last %d days were flagged", flagged, len(in.Flows), in.Window)},
		{Key: "key_custody", Label: "Encryption & key custody", Weight: WKeyCustody, Score: round1(keyCustody), Summary: fmt.Sprintf("Keys and encryption at rest (70%%), encrypted bytes in transit %.1f%% (30%%)", encRatio)},
		{Key: "access", Label: "Access exposure", Weight: WAccess, Score: round1(access), Summary: "Public access, wildcard IAM, admin sprawl, TLS enforcement"},
		{Key: "observability", Label: "Observability & tagging", Weight: WObservability, Score: round1(observ), Summary: fmt.Sprintf("Logging coverage %.0f%%, tag coverage %.0f%%", logCov, tagCov)},
	}
	raw := 0.0
	for i := range subs {
		subs[i].Points = round1(subs[i].Weight * subs[i].Score / 100)
		raw += subs[i].Weight * subs[i].Score / 100
	}
	a.SubScores = subs
	a.RawScore = round1(raw)

	// ---------- penalties & caps ---------------------------------------
	crit, high := 0, 0
	critResidency, publicWriteSensitive := false, false
	for _, f := range in.OpenFlags {
		switch f.Severity {
		case m.SevCritical:
			crit++
			if f.Category == "JURISDICTION" || f.Category == "RESIDENCY" || f.RuleID == "TX-ATG-001" || f.RuleID == "ST-ATG-001" {
				critResidency = true
			}
		case m.SevHigh:
			high++
		}
	}
	for _, as := range in.Assets {
		if as.Access.PublicWrite && IsSensitive(p, as.DataClass) {
			publicWriteSensitive = true
		}
	}
	a.Stats["open_critical"] = crit
	a.Stats["open_high"] = high
	a.Stats["open_flags"] = len(in.OpenFlags)
	pen := math.Min(15, 3*float64(crit)) + math.Min(5, float64(high))
	if crit > 0 {
		reasons = append(reasons, m.ReasonCode{Code: "OPEN-CRITICAL-FLAGS", SubScore: "penalty", Points: -math.Min(15, 3*float64(crit)), Detail: fmt.Sprintf("%d unresolved CRITICAL flag(s) × 3 points (max 15)", crit)})
	}
	if high > 0 {
		reasons = append(reasons, m.ReasonCode{Code: "OPEN-HIGH-FLAGS", SubScore: "penalty", Points: -math.Min(5, float64(high)), Detail: fmt.Sprintf("%d unresolved HIGH flag(s) × 1 point (max 5)", high)})
	}
	score := math.Max(0, raw-pen)
	if critResidency && score > 74 {
		a.Caps = append(a.Caps, "Capped at 74 (S3): an unresolved CRITICAL residency/jurisdiction flag is open")
		reasons = append(reasons, m.ReasonCode{Code: "CAP-CRITICAL-RESIDENCY", SubScore: "cap", Points: round1(74 - score), Detail: "Tier capped while a critical out-of-jurisdiction flag is open"})
		score = 74
	}
	if publicWriteSensitive && score > 54 {
		a.Caps = append(a.Caps, "Capped at 54 (S4): sensitive data is publicly writable")
		reasons = append(reasons, m.ReasonCode{Code: "CAP-PUBLIC-WRITE", SubScore: "cap", Points: round1(54 - score), Detail: "Tier capped while a sensitive store allows public write"})
		score = 54
	}
	a.Score = round1(score)
	a.Tier, a.TierLabel = Tier(a.Score)

	// stats
	sec, insec := 0, 0
	for _, as := range in.Assets {
		if au, ok := in.Audits[as.AssetID]; ok {
			if au.Verdict == "SECURE" {
				sec++
			} else {
				insec++
			}
		}
	}
	a.Stats["assets"] = len(in.Assets)
	a.Stats["assets_secure"] = sec
	a.Stats["assets_insecure"] = insec

	sort.SliceStable(reasons, func(i, j int) bool { return reasons[i].Points < reasons[j].Points })
	if reasons == nil {
		reasons = []m.ReasonCode{}
	}
	if a.Caps == nil {
		a.Caps = []string{}
	}
	a.Reasons = reasons
	return a
}

func totalWeight(p m.SovereigntyPolicy, assets []m.StorageAsset) float64 {
	t := 0.0
	for _, a := range assets {
		t += ClassWeight(p, a.DataClass)
	}
	return t
}

func joinN(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += "; "
		}
		out += x
	}
	return out
}

func ruleList(r map[string]int) string {
	keys := make([]string, 0, len(r))
	for k := range r {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%s×%d", k, r[k])
	}
	return out
}
