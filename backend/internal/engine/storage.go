package engine

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// PostureDeduction is the posture-score penalty per failed check severity.
var PostureDeduction = map[m.Severity]int{m.SevCritical: 40, m.SevHigh: 20, m.SevMedium: 8, m.SevLow: 3}

// regionInfo resolves "provider:region" into a Region, with a fallback for unknown keys.
func regionInfo(key string) (Region, bool) {
	if r, ok := LookupRegionKey(key); ok {
		return r, true
	}
	parts := strings.SplitN(key, ":", 2)
	r := Region{Provider: parts[0], Country: "UNKNOWN", Name: key}
	if len(parts) == 2 {
		r.Code = parts[1]
	}
	return r, false
}

// RegionAllowed reports whether a region key sits inside the policy jurisdiction (country + optional state).
func RegionAllowed(p m.SovereigntyPolicy, key string) (bool, Region) {
	r, _ := regionInfo(key)
	if !contains(p.AllowedCountries, r.Country) {
		return false, r
	}
	return true, r
}

// AuditStorage evaluates one storage asset and returns a SECURE/INSECURE verdict
// with every check, its evidence and remediation.
func AuditStorage(p m.SovereigntyPolicy, tags []m.DatasetTag, a m.StorageAsset, scanRun string, now time.Time) m.StorageAssetAudit {
	out := m.StorageAssetAudit{AssetID: a.AssetID, AppID: a.AppID, ScannedAt: now, ScanRunID: scanRun}
	class := a.DataClass
	tag, tagKnown := FindTag(tags, a.DatasetTag)
	if tagKnown && class == "" {
		class = tag.DataClass
	}
	sens := IsSensitive(p, class)
	sevIf := func(c bool, x, y m.Severity) m.Severity {
		if c {
			return x
		}
		return y
	}
	add := func(id, cat, title string, failed bool, sev m.Severity, detail, remedy string, ev map[string]string) {
		if tagKnown {
			if ev == nil {
				ev = map[string]string{}
			}
			ev["atag"], ev["atag_id"] = tag.Tag, tag.ATagID
		}
		c := m.CheckResult{CheckID: id, Category: cat, Title: title, Detail: detail, Evidence: ev}
		if !failed {
			c.Status, c.Severity = "pass", m.SevNone
		} else {
			c.Severity, c.Remediation = sev, remedy
			if sev.Rank() >= m.SevHigh.Rank() {
				c.Status = "fail"
			} else {
				c.Status = "warn"
			}
		}
		out.Checks = append(out.Checks, c)
	}
	primary := a.Provider + ":" + a.Region

	// RESIDENCY ---------------------------------------------------------
	ok, r := RegionAllowed(p, primary)
	add("ST-RES-001", "RESIDENCY", "Primary storage region inside jurisdiction", !ok, sevIf(sens, m.SevCritical, m.SevHigh),
		fmt.Sprintf("Primary copy in %s (%s, %s).", primary, r.City, cname(r.Country)),
		"Migrate the primary copy to an approved in-jurisdiction region and delete the foreign copy.",
		map[string]string{"region": primary, "country": r.Country})
	checkList := func(id, title string, keys []string, sev m.Severity, what, remedy string) {
		var bad []string
		for _, k := range keys {
			if ok, rr := RegionAllowed(p, k); !ok {
				bad = append(bad, k+" ("+cname(rr.Country)+")")
			}
		}
		detail := fmt.Sprintf("All %d %s inside %s.", len(keys), what, p.JurisdictionName)
		if len(keys) == 0 {
			detail = "No " + what + " configured."
		}
		if len(bad) > 0 {
			detail = fmt.Sprintf("%d of %d %s outside %s: %s.", len(bad), len(keys), what, p.JurisdictionName, strings.Join(bad, ", "))
		}
		add(id, "RESIDENCY", title, len(bad) > 0, sev, detail, remedy, map[string]string{what: strings.Join(keys, ",")})
	}
	checkList("ST-RES-002", "Replicas inside jurisdiction", a.ReplicaRegions, sevIf(sens, m.SevCritical, m.SevHigh), "replica regions",
		"Remove cross-border replication rules; replicate only to approved in-country regions.")
	checkList("ST-RES-003", "Backups and snapshots inside jurisdiction", a.BackupRegions, sevIf(sens, m.SevCritical, m.SevHigh), "backup regions",
		"Point backup/snapshot copy jobs at an in-jurisdiction vault and expire foreign copies.")
	if a.ComputeRegion != "" {
		ok, rr := RegionAllowed(p, a.ComputeRegion)
		add("ST-RES-004", "RESIDENCY", "Attached compute co-located in jurisdiction", !ok, m.SevHigh,
			fmt.Sprintf("Compute processing this data runs in %s (%s).", a.ComputeRegion, cname(rr.Country)),
			"Schedule the processing workload in an approved region (node affinity / region pinning).",
			map[string]string{"compute_region": a.ComputeRegion})
	}
	if a.MemoryRegion != "" {
		ok, rr := RegionAllowed(p, a.MemoryRegion)
		add("ST-RES-005", "RESIDENCY", "Caches / in-memory copies in jurisdiction", !ok, sevIf(sens, m.SevHigh, m.SevMedium),
			fmt.Sprintf("Cache or in-memory replica lives in %s (%s).", a.MemoryRegion, cname(rr.Country)),
			"Disable global cache replication or deploy the cache cluster in-region.",
			map[string]string{"memory_region": a.MemoryRegion})
	}
	if len(p.AllowedStates) > 0 {
		add("ST-RES-006", "RESIDENCY", "Primary copy inside approved state", r.Country != "UNKNOWN" && !contains(p.AllowedStates, r.State), sevIf(sens, m.SevHigh, m.SevMedium),
			fmt.Sprintf("Primary copy is in %s; approved state(s): %s.", nz(r.State, "unknown"), strings.Join(p.AllowedStates, ", ")),
			"Move the asset to a data centre inside the approved state.", map[string]string{"state": r.State})
	}
	add("ST-RES-007", "RESIDENCY", "Hosted on an approved provider", !contains(p.AllowedProviders, a.Provider), sevIf(sens, m.SevHigh, m.SevMedium),
		fmt.Sprintf("Provider %s; approved: %s.", ProviderName(a.Provider), strings.Join(p.AllowedProviders, ", ")),
		"Migrate to an approved provider or record an approved exception.", map[string]string{"provider": a.Provider})

	// ENCRYPTION & KEY CUSTODY -----------------------------------------
	e := a.Encryption
	add("ST-ENC-001", "KEY_CUSTODY", "Encryption at rest enabled", !e.AtRest || e.KeyType == "none", sevIf(sens, m.SevCritical, m.SevHigh),
		map[bool]string{true: "Data is stored unencrypted.", false: "Encrypted with " + nz(e.Algorithm, "AES-256") + " (" + e.KeyType + " key)."}[!e.AtRest || e.KeyType == "none"],
		"Enable default encryption (AES-256) with a customer-managed key in an in-country KMS/HSM.",
		map[string]string{"key_type": e.KeyType, "algorithm": e.Algorithm})
	if e.AtRest && e.KeyType != "none" {
		keyLoc := nz(e.KeyLocation, primary)
		ok, kr := RegionAllowed(p, keyLoc)
		add("ST-ENC-002", "KEY_CUSTODY", "Encryption keys held inside jurisdiction", !ok, m.SevHigh,
			fmt.Sprintf("Keys are held in %s (%s), custodian %s.", keyLoc, cname(kr.Country), nz(e.KeyCustodian, "provider")),
			"Re-wrap data keys with a KMS/HSM key created in an approved in-country region.",
			map[string]string{"key_location": keyLoc, "custodian": e.KeyCustodian})
		weak := false
		switch p.KeyCustody {
		case "in_jurisdiction_kms":
			weak = e.KeyType != "customer_managed" && e.KeyType != "hsm"
		case "hsm":
			weak = e.KeyType != "hsm"
		}
		add("ST-ENC-003", "KEY_CUSTODY", "Key custody meets policy ("+nz(p.KeyCustody, "any")+")", weak, m.SevMedium,
			fmt.Sprintf("Key type %s; policy requires %s.", e.KeyType, nz(p.KeyCustody, "any")),
			"Switch to customer-managed keys (or an HSM) held by your organisation.", map[string]string{"key_type": e.KeyType})
	}

	// PUBLIC ACCESS & IAM ---------------------------------------------
	ac := a.Access
	add("ST-ACC-001", "PUBLIC_ACCESS", "No public write access", ac.PublicWrite, m.SevCritical,
		map[bool]string{true: "Anyone on the internet can write or overwrite objects.", false: "Public write is disabled."}[ac.PublicWrite],
		"Remove public/anonymous write grants and enable block-public-access.", nil)
	add("ST-ACC-002", "PUBLIC_ACCESS", "No public read access", ac.PublicRead, sevIf(sens, m.SevCritical, sevIf(class == "PUBLIC", m.SevLow, m.SevHigh)),
		map[bool]string{true: "Data is readable without authentication.", false: "Public read is disabled."}[ac.PublicRead],
		"Disable public read and serve public content through an authenticated CDN.", nil)
	add("ST-IAM-001", "IAM", "No wildcard IAM principals", ac.WildcardPrincipals > 0, sevIf(sens, m.SevHigh, m.SevMedium),
		fmt.Sprintf("%d policy statement(s) grant access to \"*\".", ac.WildcardPrincipals),
		"Replace wildcard principals/actions with named roles (least privilege).",
		map[string]string{"wildcard_statements": strconv.Itoa(ac.WildcardPrincipals)})
	add("ST-IAM-002", "IAM", "Least-privilege administration", ac.AdminPrincipals > 5, m.SevMedium,
		fmt.Sprintf("%d principals hold admin rights on this resource.", ac.AdminPrincipals),
		"Reduce administrators to 5 or fewer and use just-in-time elevation.",
		map[string]string{"admin_principals": strconv.Itoa(ac.AdminPrincipals)})

	// TRANSIT ----------------------------------------------------------
	add("ST-TLS-001", "TRANSIT", "Encrypted transport enforced", !a.Transit.TLSEnforced, sevIf(sens, m.SevHigh, m.SevMedium),
		map[bool]string{true: "Plaintext connections to the store are accepted.", false: "Only TLS connections are accepted."}[!a.Transit.TLSEnforced],
		"Add a deny-non-TLS policy (aws:SecureTransport / require_secure_transport).", nil)
	if a.Transit.TLSEnforced {
		low := TLSRank(a.Transit.MinTLS) < TLSRank(nz(p.MinTLS, "1.2"))
		add("ST-TLS-002", "TRANSIT", "Minimum TLS version meets policy", low, m.SevMedium,
			fmt.Sprintf("Store accepts TLS %s and above; policy minimum is %s.", nz(a.Transit.MinTLS, "1.0"), nz(p.MinTLS, "1.2")),
			"Raise the minimum TLS version on the endpoint.", map[string]string{"min_tls": a.Transit.MinTLS})
	}

	// LOGGING & PROTECTION ---------------------------------------------
	pr := a.Protection
	add("ST-LOG-001", "LOGGING", "Audit logging enabled", !pr.AuditLog, m.SevMedium,
		map[bool]string{true: "Data-access audit logging is off.", false: "Audit logs are captured."}[!pr.AuditLog],
		"Enable data-event audit logging and retain it in-country.", nil)
	versionable := a.Kind == "object_bucket" || a.Kind == "database" || a.Kind == "file_share"
	if versionable {
		add("ST-LOG-002", "LOGGING", "Versioning / point-in-time recovery", !pr.Versioning, sevIf(sens, m.SevMedium, m.SevLow),
			map[bool]string{true: "Overwritten or deleted data cannot be recovered.", false: "Versioning is on."}[!pr.Versioning],
			"Enable object versioning or point-in-time recovery.", nil)
	}
	if sens {
		add("ST-LOG-003", "LOGGING", "Deletion protection on sensitive data", !pr.DeletionProtection, m.SevLow,
			map[bool]string{true: "The resource can be deleted without a protection override.", false: "Deletion protection is on."}[!pr.DeletionProtection],
			"Enable deletion protection / object lock.", nil)
	}
	// ATAG ---------------------------------------------------------------
	switch {
	case a.DatasetTag == "":
		add("ST-TAG-001", "TAGGING", "ATAG assigned", true, sevIf(sens, m.SevHigh, m.SevMedium),
			"The asset carries no ATAG, so its allowed jurisdictions and clouds are unknown.",
			"Assign a registered ATAG to the asset (dataset_tag).", nil)
	case !tagKnown:
		add("ST-TAG-001", "TAGGING", "ATAG assigned", true, m.SevMedium,
			fmt.Sprintf("ATAG %q is not registered for this app.", a.DatasetTag),
			"Register the ATAG on the ATAG page or correct the asset's tag.", map[string]string{"dataset_tag": a.DatasetTag})
	default:
		add("ST-TAG-001", "TAGGING", "ATAG assigned", false, m.SevNone, fmt.Sprintf("ATAG %s (%s, %s).", tag.Tag, tag.ATagID, tag.DataClass), "", nil)
		type loc struct{ what, key string }
		locs := []loc{{"primary", primary}}
		for _, k := range a.ReplicaRegions {
			locs = append(locs, loc{"replica", k})
		}
		for _, k := range a.BackupRegions {
			locs = append(locs, loc{"backup", k})
		}
		if a.ComputeRegion != "" {
			locs = append(locs, loc{"compute", a.ComputeRegion})
		}
		if a.MemoryRegion != "" {
			locs = append(locs, loc{"cache/memory", a.MemoryRegion})
		}
		var badJur, badCloud []string
		for _, l := range locs {
			rr, _ := regionInfo(l.key)
			if ok, _ := RegionAllowed(p, l.key); !ok {
				continue // already reported by the residency checks
			}
			if !JurisdictionAllowed(tag.AllowedJurisdictions, rr.Country, rr.State) {
				badJur = append(badJur, fmt.Sprintf("%s in %s (%s)", l.what, l.key, JurisdictionLabel(rr.Country+":"+rr.State)))
			}
			if contains(p.AllowedProviders, rr.Provider) && !CloudAllowed(tag.AllowedClouds, rr.Provider, rr.Code) {
				badCloud = append(badCloud, fmt.Sprintf("%s on %s", l.what, l.key))
			}
		}
		add("ST-ATG-001", "ATAG", "Every copy inside its ATAG jurisdictions", len(badJur) > 0, sevIf(sens, m.SevCritical, m.SevHigh),
			map[bool]string{true: fmt.Sprintf("ATAG %s allows %s, but: %s.", tag.Tag, joinJur(tag.AllowedJurisdictions), strings.Join(badJur, "; ")),
				false: fmt.Sprintf("All %d location(s) are inside %s.", len(locs), joinJur(tag.AllowedJurisdictions))}[len(badJur) > 0],
			"Move or delete the copies that sit outside the ATAG's jurisdictions.",
			map[string]string{"allowed_jurisdictions": strings.Join(tag.AllowedJurisdictions, ","), "violations": strings.Join(badJur, "; ")})
		if len(tag.AllowedClouds) > 0 {
			add("ST-ATG-002", "ATAG", "Every copy on a cloud its ATAG allows", len(badCloud) > 0, sevIf(sens, m.SevHigh, m.SevMedium),
				map[bool]string{true: fmt.Sprintf("ATAG %s allows %s, but: %s.", tag.Tag, strings.Join(tag.AllowedClouds, ", "), strings.Join(badCloud, "; ")),
					false: "All copies are on " + strings.Join(tag.AllowedClouds, ", ") + "."}[len(badCloud) > 0],
				"Move the copies to a cloud the ATAG lists, or update the ATAG after review.",
				map[string]string{"allowed_clouds": strings.Join(tag.AllowedClouds, ","), "violations": strings.Join(badCloud, "; ")})
		}
		if tag.RequiresSovereignKMS {
			e := a.Encryption
			keyLoc := nz(e.KeyLocation, primary)
			kr, _ := regionInfo(keyLoc)
			strong := e.AtRest && (e.KeyType == "customer_managed" || e.KeyType == "hsm")
			inJur := JurisdictionAllowed(tag.AllowedJurisdictions, kr.Country, kr.State) && contains(p.AllowedCountries, kr.Country)
			add("ST-ATG-003", "ATAG", "Sovereign key custody required by ATAG", !(strong && inJur), m.SevHigh,
				map[bool]string{true: fmt.Sprintf("ATAG %s requires a customer-managed or HSM key held in %s; this asset uses a %s key in %s.", tag.Tag, joinJur(tag.AllowedJurisdictions), nz(e.KeyType, "no"), keyLoc),
					false: fmt.Sprintf("%s key held in %s.", e.KeyType, keyLoc)}[!(strong && inJur)],
				"Re-encrypt with a customer-managed (or HSM) key created in an allowed jurisdiction.",
				map[string]string{"key_type": e.KeyType, "key_location": keyLoc})
		}
	}

	// VERDICT ----------------------------------------------------------
	score := 100
	out.Severity = m.SevNone
	for _, c := range out.Checks {
		if c.Status == "pass" {
			continue
		}
		score -= PostureDeduction[c.Severity]
		out.Severity = m.MaxSeverity(out.Severity, c.Severity)
		if c.Status == "fail" {
			out.Failed++
		} else {
			out.Warnings++
		}
	}
	if score < 0 {
		score = 0
	}
	out.PostureScore = score
	out.Verdict = "SECURE"
	if out.Failed > 0 {
		out.Verdict = "INSECURE"
	}
	return out
}

// RemediateAsset applies the recommended configuration for the given checks
// (used by the simulator's "apply fix" so a rescan can prove the flag resolved).
func RemediateAsset(p m.SovereigntyPolicy, tags []m.DatasetTag, a m.StorageAsset, checks []string) (m.StorageAsset, []string) {
	tag, tagKnown := FindTag(tags, a.DatasetTag)
	inJur := func(keys []string) []string {
		out := []string{}
		for _, k := range keys {
			if ok, _ := RegionAllowed(p, k); ok {
				out = append(out, k)
			}
		}
		return out
	}
	home := a.Provider + ":" + a.Region
	if ok, _ := RegionAllowed(p, home); !ok || !contains(p.AllowedProviders, a.Provider) {
		home = homeRegion(p, a.Provider)
	}
	if tagKnown && !ATAGAllowsRegion(tag, home) {
		if opts := RegionsAllowedByATAG(p, tag); len(opts) > 0 {
			home = opts[0]
			for _, o := range opts {
				if strings.HasPrefix(o, a.Provider+":") {
					home = o
					break
				}
			}
		}
	}
	all := len(checks) == 0
	want := map[string]bool{}
	for _, c := range checks {
		want[c] = true
	}
	var done []string
	do := func(id string, f func()) {
		if all || want[id] {
			f()
			done = append(done, id)
		}
	}
	do("ST-RES-001", func() {
		if ok, _ := RegionAllowed(p, a.Provider+":"+a.Region); !ok {
			parts := strings.SplitN(home, ":", 2)
			if len(parts) == 2 {
				a.Provider, a.Region = parts[0], parts[1]
			}
		}
	})
	do("ST-RES-002", func() { a.ReplicaRegions = inJur(a.ReplicaRegions) })
	do("ST-RES-003", func() {
		a.BackupRegions = inJur(a.BackupRegions)
		if len(a.BackupRegions) == 0 {
			a.BackupRegions = []string{home}
		}
	})
	do("ST-RES-004", func() {
		if ok, _ := RegionAllowed(p, a.ComputeRegion); !ok && a.ComputeRegion != "" {
			a.ComputeRegion = home
		}
	})
	do("ST-RES-005", func() {
		if ok, _ := RegionAllowed(p, a.MemoryRegion); !ok && a.MemoryRegion != "" {
			a.MemoryRegion = home
		}
	})
	do("ST-RES-007", func() {
		if !contains(p.AllowedProviders, a.Provider) && len(p.AllowedProviders) > 0 {
			parts := strings.SplitN(home, ":", 2)
			if len(parts) == 2 {
				a.Provider, a.Region = parts[0], parts[1]
			}
		}
	})
	do("ST-ENC-001", func() {
		if !a.Encryption.AtRest || a.Encryption.KeyType == "none" {
			a.Encryption = m.EncryptionConfig{AtRest: true, Algorithm: "AES-256-GCM", KeyType: "customer_managed", KeyLocation: home, KeyCustodian: "Sovereign Team KMS"}
		}
	})
	do("ST-ENC-002", func() {
		if ok, _ := RegionAllowed(p, a.Encryption.KeyLocation); !ok {
			a.Encryption.KeyLocation = home
		}
	})
	do("ST-ENC-003", func() {
		if p.KeyCustody == "hsm" {
			a.Encryption.KeyType = "hsm"
		} else if p.KeyCustody == "in_jurisdiction_kms" && a.Encryption.KeyType == "provider_managed" {
			a.Encryption.KeyType = "customer_managed"
		}
	})
	if tagKnown {
		okATAG := func(k string) bool { return ATAGAllowsRegion(tag, k) }
		fixLocs := func() {
			if !okATAG(a.Provider + ":" + a.Region) {
				if parts := strings.SplitN(home, ":", 2); len(parts) == 2 {
					a.Provider, a.Region = parts[0], parts[1]
				}
			}
			keep := []string{}
			for _, k := range a.ReplicaRegions {
				if okATAG(k) {
					keep = append(keep, k)
				}
			}
			a.ReplicaRegions = keep
			keep = []string{}
			for _, k := range a.BackupRegions {
				if okATAG(k) {
					keep = append(keep, k)
				}
			}
			if len(keep) == 0 && len(a.BackupRegions) > 0 {
				keep = []string{home}
			}
			a.BackupRegions = keep
			if a.ComputeRegion != "" && !okATAG(a.ComputeRegion) {
				a.ComputeRegion = home
			}
			if a.MemoryRegion != "" && !okATAG(a.MemoryRegion) {
				a.MemoryRegion = home
			}
		}
		do("ST-ATG-001", fixLocs)
		do("ST-ATG-002", fixLocs)
		do("ST-ATG-003", func() {
			if tag.RequiresSovereignKMS {
				if a.Encryption.KeyType != "hsm" {
					a.Encryption.KeyType = "customer_managed"
				}
				a.Encryption.AtRest = true
				if a.Encryption.Algorithm == "" {
					a.Encryption.Algorithm = "AES-256-GCM"
				}
				if !okATAG(nz(a.Encryption.KeyLocation, home)) {
					a.Encryption.KeyLocation = home
				}
				a.Encryption.KeyCustodian = nz(a.Encryption.KeyCustodian, "Sovereign Team KMS")
			}
		})
	}
	do("ST-ACC-001", func() { a.Access.PublicWrite = false })
	do("ST-ACC-002", func() { a.Access.PublicRead = false })
	do("ST-IAM-001", func() { a.Access.WildcardPrincipals = 0 })
	do("ST-IAM-002", func() {
		if a.Access.AdminPrincipals > 5 {
			a.Access.AdminPrincipals = 3
		}
	})
	do("ST-TLS-001", func() { a.Transit.TLSEnforced = true })
	do("ST-TLS-002", func() {
		if TLSRank(a.Transit.MinTLS) < TLSRank(nz(p.MinTLS, "1.2")) {
			a.Transit.MinTLS = nz(p.MinTLS, "1.2")
		}
	})
	do("ST-LOG-001", func() { a.Protection.AuditLog = true; a.Protection.AccessLog = true })
	do("ST-LOG-002", func() { a.Protection.Versioning = true })
	do("ST-LOG-003", func() { a.Protection.DeletionProtection = true })
	return a, done
}

// homeRegion picks an approved in-jurisdiction region, preferring the asset's provider.
func homeRegion(p m.SovereigntyPolicy, provider string) string {
	if len(p.AllowedRegions) > 0 {
		for _, rk := range p.AllowedRegions {
			if strings.HasPrefix(rk, provider+":") {
				return rk
			}
		}
		return p.AllowedRegions[0]
	}
	var fallback string
	for _, r := range Regions {
		if !contains(p.AllowedCountries, r.Country) || !contains(p.AllowedProviders, r.Provider) {
			continue
		}
		if len(p.AllowedStates) > 0 && !contains(p.AllowedStates, r.State) {
			continue
		}
		if r.Provider == provider {
			return r.Key()
		}
		if fallback == "" {
			fallback = r.Key()
		}
	}
	return fallback
}
