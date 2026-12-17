package engine

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// RouteHistory gives the flagger memory of earlier flows on the same route,
// used for TLS-downgrade and volume-anomaly detection.
type RouteHistory interface {
	LastTLS(route string) string             // best TLS version previously seen on the route ("" if none)
	MedianBytes(route string) (float64, int) // median bytes and sample size
}

// NoHistory is a RouteHistory with no memory.
type NoHistory struct{}

func (NoHistory) LastTLS(string) string             { return "" }
func (NoHistory) MedianBytes(string) (float64, int) { return 0, 0 }

var plaintextProtocols = map[string]bool{"HTTP": true, "FTP": true, "TELNET": true, "SMTP": true, "LDAP": true, "SNMP": true, "TFTP": true, "MYSQL-PLAIN": true}
var plaintextPorts = map[int]bool{21: true, 23: true, 80: true, 25: true, 389: true, 69: true, 161: true}

// TLSRank orders TLS versions (higher is stronger).
func TLSRank(v string) int {
	switch strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(v), "TLS")) {
	case "1.3":
		return 4
	case "1.2":
		return 3
	case "1.1":
		return 2
	case "1.0", "1":
		return 1
	case "SSLV3", "SSL3":
		return 0
	}
	return -1
}

var weakCipherMarks = []string{"RC4", "3DES", "DES-CBC", "NULL", "EXPORT", "MD5", "ANON"}

// ResolveEndpoint fills country/state/city/label from the catalog.
func ResolveEndpoint(e m.Endpoint) m.Endpoint {
	if strings.EqualFold(e.Provider, "external") || e.Provider == "" && e.Endpoint != "" {
		e.Provider = "external"
		if tp, ok := LookupThirdParty(e.Endpoint); ok {
			e.Country, e.City = tp.Country, tp.City
			e.Label = tp.Company + " (" + tp.Service + ")"
		} else {
			if e.Country == "" {
				e.Country = "UNKNOWN"
			}
			e.Label = "Unknown endpoint " + e.Endpoint
		}
		return e
	}
	if r, ok := LookupRegion(e.Provider, e.Region); ok {
		e.Country, e.State, e.City = r.Country, r.State, r.City
		e.Label = ProviderName(e.Provider) + " " + r.Name
	} else {
		if e.Country == "" {
			e.Country = "UNKNOWN"
		}
		e.Label = ProviderName(e.Provider) + " " + e.Region
	}
	return e
}

// RouteKey identifies a transmission route for history and flag de-duplication.
func RouteKey(src, dst m.Endpoint) string {
	side := func(e m.Endpoint) string {
		if e.Provider == "external" {
			return "ext:" + strings.ToLower(e.Endpoint)
		}
		return e.Provider + ":" + e.Region
	}
	return side(src) + " -> " + side(dst)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

// IsSensitive reports whether a data class is in the policy's sensitive set.
func IsSensitive(p m.SovereigntyPolicy, class string) bool {
	return class != "" && contains(p.SensitiveClasses, class)
}

// FindTag returns the registered dataset tag.
func FindTag(tags []m.DatasetTag, name string) (m.DatasetTag, bool) {
	for _, t := range tags {
		if strings.EqualFold(t.Tag, name) {
			return t, true
		}
	}
	return m.DatasetTag{}, false
}

func cname(c string) string {
	if n, ok := CountryNames[c]; ok {
		return n
	}
	return c
}

// EvaluateTransmission runs every transmission rule against one event.
// It never mutates state; the caller records flags and history.
func EvaluateTransmission(p m.SovereigntyPolicy, tags []m.DatasetTag, ev m.TransmissionEvent, hist RouteHistory, now time.Time) m.TransmissionFlagEvent {
	if hist == nil {
		hist = NoHistory{}
	}
	ev.Source = ResolveEndpoint(ev.Source)
	ev.Dest = ResolveEndpoint(ev.Dest)
	ev.Protocol = strings.ToUpper(ev.Protocol)
	res := m.TransmissionFlagEvent{Event: ev, EvaluatedAt: now}
	route := RouteKey(ev.Source, ev.Dest)
	mb := float64(ev.Bytes) / (1 << 20)

	tag, tagKnown := FindTag(tags, ev.DatasetTag)
	class := ev.DataClass
	if class == "" && tagKnown {
		class = tag.DataClass
	}
	res.Event.DataClass = class
	sens := IsSensitive(p, class)

	trace := func(check, result, detail string) {
		res.Trace = append(res.Trace, m.TraceStep{Check: check, Result: result, Detail: detail})
	}
	hit := func(rule, cat string, sev m.Severity, title, reason, remedy string, ev map[string]string) {
		if ev == nil {
			ev = map[string]string{}
		}
		ev["route"] = route
		if tagKnown {
			ev["atag"], ev["atag_id"] = tag.Tag, tag.ATagID
		}
		res.Hits = append(res.Hits, m.RuleHit{RuleID: rule, Category: cat, Severity: sev, Title: title, Reason: reason, Evidence: ev, Remedy: remedy})
	}
	sevIf := func(cond bool, a, b m.Severity) m.Severity {
		if cond {
			return a
		}
		return b
	}
	trace("Context", "info", fmt.Sprintf("%s %s -> %s, %.1f MB, class %s, ATAG %q", ev.Kind, ev.Source.Label, ev.Dest.Label, mb, nz(class, "unclassified"), ev.DatasetTag))
	if ev.ATAGInherited {
		trace("ATAG propagation", "info", fmt.Sprintf("ATAG %q inherited from source asset %s", ev.DatasetTag, ev.SourceAsset))
	}

	// 1-3: jurisdiction -------------------------------------------------
	dc := ev.Dest.Country
	switch {
	case dc == "UNKNOWN":
		hit("TX-JUR-002", "JURISDICTION", sevIf(sens, m.SevCritical, m.SevHigh), "Destination jurisdiction unknown",
			fmt.Sprintf("Destination %q could not be resolved to a country, so residency in %s cannot be proven.", nz(ev.Dest.Endpoint, ev.Dest.Region), p.JurisdictionName),
			"Register the endpoint's hosting location, or route the transfer to an approved region.",
			map[string]string{"destination": nz(ev.Dest.Endpoint, ev.Dest.Region), "allowed": strings.Join(p.AllowedCountries, ",")})
		trace("Destination jurisdiction", "fail", "destination country unknown")
	case !contains(p.AllowedCountries, dc):
		hit("TX-JUR-001", "JURISDICTION", sevIf(sens, m.SevCritical, m.SevHigh), "Data left the approved jurisdiction",
			fmt.Sprintf("Destination %s is in %s, outside the approved jurisdiction %s (%s).", ev.Dest.Label, cname(dc), p.JurisdictionName, strings.Join(p.AllowedCountries, ", ")),
			"Stop the replication/export, purge the foreign copy, and pin the workload to an approved region.",
			map[string]string{"destination_country": dc, "allowed_countries": strings.Join(p.AllowedCountries, ","), "data_class": nz(class, "unclassified"), "tag_residency": tag.Residency})
		trace("Destination jurisdiction", "fail", cname(dc)+" not in "+strings.Join(p.AllowedCountries, ","))
	default:
		trace("Destination jurisdiction", "pass", cname(dc)+" is inside "+p.JurisdictionName)
		if len(p.AllowedStates) > 0 && ev.Dest.State != "" && !contains(p.AllowedStates, ev.Dest.State) {
			hit("TX-JUR-003", "JURISDICTION", sevIf(sens, m.SevHigh, m.SevMedium), "Data left the approved state",
				fmt.Sprintf("Destination is in %s; the policy restricts this app to %s.", ev.Dest.State, strings.Join(p.AllowedStates, ", ")),
				"Use a data centre inside the approved state(s), or update the policy if inter-state movement is authorised.",
				map[string]string{"destination_state": ev.Dest.State, "allowed_states": strings.Join(p.AllowedStates, ",")})
			trace("State residency", "fail", ev.Dest.State+" not in "+strings.Join(p.AllowedStates, ","))
		} else if len(p.AllowedStates) > 0 {
			trace("State residency", "pass", ev.Dest.State)
		}
	}

	// 4-5: approved cloud / region ------------------------------------
	srcApproved := ev.Source.Provider == "external" || contains(p.AllowedProviders, ev.Source.Provider)
	if ev.Dest.Provider != "external" {
		if !contains(p.AllowedProviders, ev.Dest.Provider) {
			hit("TX-CLD-001", "UNAPPROVED_CLOUD", sevIf(sens, m.SevHigh, m.SevMedium), "Transfer to an unapproved cloud provider",
				fmt.Sprintf("%s is not an approved provider for this app (approved: %s)%s.", ProviderName(ev.Dest.Provider), strings.Join(p.AllowedProviders, ", "),
					map[bool]string{true: "; the data came from an approved environment", false: ""}[srcApproved]),
				"Move the target into an approved provider, or obtain approval and add the provider to the policy.",
				map[string]string{"destination_provider": ev.Dest.Provider, "approved_providers": strings.Join(p.AllowedProviders, ",")})
			trace("Approved provider", "fail", ev.Dest.Provider+" not approved")
		} else {
			trace("Approved provider", "pass", ev.Dest.Provider)
			key := ev.Dest.Provider + ":" + ev.Dest.Region
			if len(p.AllowedRegions) > 0 && !contains(p.AllowedRegions, key) {
				hit("TX-CLD-002", "UNAPPROVED_CLOUD", m.SevMedium, "Transfer to an unapproved region",
					fmt.Sprintf("Region %s is not on the approved region list (%s).", key, strings.Join(p.AllowedRegions, ", ")),
					"Pin the resource to an approved region, or add the region to the policy after review.",
					map[string]string{"destination_region": key})
				trace("Approved region", "fail", key)
			} else {
				trace("Approved region", "pass", key)
			}
		}
	} else {
		if contains(p.ApprovedProcessors, ev.Dest.Endpoint) {
			trace("Third-party processor", "pass", ev.Dest.Endpoint+" is an approved processor")
		} else {
			hit("TX-3P-001", "THIRD_PARTY", sevIf(sens && !contains(p.AllowedCountries, dc), m.SevCritical, m.SevHigh), "Data sent to an unapproved third-party endpoint",
				fmt.Sprintf("%s (%s) is not an approved processor for this app.", ev.Dest.Endpoint, ev.Dest.Label),
				"Remove the integration, or complete a processor review and add the host to approved processors.",
				map[string]string{"endpoint": ev.Dest.Endpoint, "endpoint_country": dc})
			trace("Third-party processor", "fail", ev.Dest.Endpoint+" not approved")
		}
	}

	// 6-8: transit encryption -----------------------------------------
	plain := !ev.Encrypted || plaintextProtocols[ev.Protocol] || (plaintextPorts[ev.Port] && ev.TLSVersion == "")
	if plain && tagKnown && tag.RequiresEncryptionInTransit {
		hit("TX-ATG-003", "ATAG", m.SevCritical, "ATAG requires encryption in transit",
			fmt.Sprintf("ATAG %q requires encryption in transit, but %s on port %d carried %.1f MB in plaintext.", tag.Tag, ev.Protocol, ev.Port, mb),
			"Switch the stream to TLS 1.2+ (HTTPS/SFTP/TLS-wrapped DB connections); plaintext is never allowed for this ATAG.",
			map[string]string{"protocol": ev.Protocol, "port": strconv.Itoa(ev.Port), "encrypted": strconv.FormatBool(ev.Encrypted), "requires_encryption_in_transit": "true"})
		trace("Transit encryption (ATAG)", "fail", ev.Protocol+" plaintext; ATAG requires encryption")
	} else if plain {
		hit("TX-ENC-001", "TRANSIT_ENCRYPTION", sevIf(sens, m.SevCritical, m.SevHigh), "Unencrypted transmission",
			fmt.Sprintf("%s on port %d carried %.1f MB without transport encryption.", ev.Protocol, ev.Port, mb),
			"Switch to TLS 1.2+ (HTTPS/SFTP/TLS-wrapped DB connections) and block plaintext ports.",
			map[string]string{"protocol": ev.Protocol, "port": strconv.Itoa(ev.Port), "encrypted": strconv.FormatBool(ev.Encrypted)})
		trace("Transit encryption", "fail", ev.Protocol+" plaintext")
	} else {
		trace("Transit encryption", "pass", ev.Protocol+" encrypted")
		cur, min := TLSRank(ev.TLSVersion), TLSRank(nz(p.MinTLS, "1.2"))
		if ev.TLSVersion != "" && cur < min {
			sev := m.SevMedium
			if cur <= 1 {
				sev = m.SevHigh
			}
			hit("TX-ENC-002", "TRANSIT_ENCRYPTION", sev, "Weak TLS version",
				fmt.Sprintf("TLS %s is below the policy minimum TLS %s.", ev.TLSVersion, nz(p.MinTLS, "1.2")),
				"Disable legacy protocol versions on both endpoints; require TLS "+nz(p.MinTLS, "1.2")+" or later.",
				map[string]string{"tls_version": ev.TLSVersion, "min_tls": nz(p.MinTLS, "1.2")})
			trace("TLS version", "fail", ev.TLSVersion)
		} else if ev.TLSVersion != "" {
			trace("TLS version", "pass", ev.TLSVersion)
		}
		for _, w := range weakCipherMarks {
			if ev.Cipher != "" && strings.Contains(strings.ToUpper(ev.Cipher), w) {
				hit("TX-ENC-004", "TRANSIT_ENCRYPTION", m.SevMedium, "Weak cipher suite",
					fmt.Sprintf("Cipher %s contains %s, which is considered weak.", ev.Cipher, w),
					"Restrict cipher suites to AEAD ciphers (AES-GCM, ChaCha20-Poly1305).",
					map[string]string{"cipher": ev.Cipher})
				trace("Cipher suite", "fail", ev.Cipher)
				break
			}
		}
		if prev := hist.LastTLS(route); prev != "" && ev.TLSVersion != "" && TLSRank(ev.TLSVersion) < TLSRank(prev) {
			hit("TX-ENC-003", "TRANSIT_ENCRYPTION", m.SevHigh, "TLS downgrade on an established route",
				fmt.Sprintf("This route previously negotiated TLS %s but this transfer used TLS %s.", prev, ev.TLSVersion),
				"Investigate a possible downgrade/interception; pin the minimum protocol version on the client.",
				map[string]string{"previous_tls": prev, "current_tls": ev.TLSVersion})
			trace("Downgrade check", "fail", prev+" -> "+ev.TLSVersion)
		} else {
			trace("Downgrade check", "pass", "no downgrade versus route history")
		}
	}

	// 9-12: tagging --------------------------------------------------
	if ev.DatasetTag == "" {
		sev := m.SevMedium
		if mb >= nzf(p.UntaggedHighVolumeMB, 1024) || sens {
			sev = m.SevHigh
		}
		hit("TX-TAG-001", "TAGGING", sev, "No ATAG on data in transit",
			fmt.Sprintf("%.1f MB moved without an ATAG, so its residency obligations are unknown.", mb),
			"Attach the dataset's ATAG at the connector (dataset_tag) or send source_asset so the flow inherits the asset's ATAG.",
			map[string]string{"bytes": strconv.FormatInt(ev.Bytes, 10)})
		trace("ATAG present", "fail", "missing")
	} else if !tagKnown {
		hit("TX-TAG-002", "TAGGING", m.SevMedium, "Unregistered ATAG",
			fmt.Sprintf("ATAG %q is not registered for this app, so its classification and allowed jurisdictions cannot be verified.", ev.DatasetTag),
			"Register the ATAG with its data class, jurisdictions and clouds on the ATAG page.",
			map[string]string{"dataset_tag": ev.DatasetTag})
		trace("ATAG present", "fail", ev.DatasetTag+" unregistered")
	} else {
		trace("ATAG present", "pass", ev.DatasetTag+" ("+tag.DataClass+", "+tag.ATagID+")")
		if sens {
			var missing []string
			for _, req := range p.RequiredTags {
				if _, ok := tag.Labels[req]; !ok && !(req == "residency" && tag.Residency != "") {
					missing = append(missing, req)
				}
			}
			if len(missing) > 0 {
				hit("TX-TAG-003", "TAGGING", m.SevHigh, "ATAG missing sovereignty labels",
					fmt.Sprintf("Tag %q is %s data but lacks required sovereignty label(s): %s.", tag.Tag, class, strings.Join(missing, ", ")),
					"Add the required labels to the tag so downstream controls can enforce them.",
					map[string]string{"missing_labels": strings.Join(missing, ",")})
				trace("Sovereignty labels", "fail", strings.Join(missing, ","))
			} else {
				trace("Sovereignty labels", "pass", "all required labels present")
			}
		}
		// ATAG jurisdiction / cloud checks (policy violations are reported by
		// the JUR/CLD rules; these catch data that is inside the app policy
		// but outside what its own ATAG allows).
		if dc != "UNKNOWN" && contains(p.AllowedCountries, dc) {
			if !JurisdictionAllowed(tag.AllowedJurisdictions, dc, ev.Dest.State) {
				where := cname(dc)
				if ev.Dest.State != "" {
					where = ev.Dest.State + ", " + where
				}
				hit("TX-ATG-001", "ATAG", sevIf(sens, m.SevCritical, m.SevHigh), "ATAG jurisdiction violated",
					fmt.Sprintf("ATAG %q allows %s, but the destination %s is in %s.", tag.Tag, joinJur(tag.AllowedJurisdictions), ev.Dest.Label, where),
					"Keep this dataset inside its ATAG jurisdictions, purge the copy, or widen the ATAG after review.",
					map[string]string{"allowed_jurisdictions": strings.Join(tag.AllowedJurisdictions, ","), "destination_country": dc, "destination_state": ev.Dest.State, "origin_jurisdiction": tag.OriginJurisdiction})
				trace("ATAG jurisdiction", "fail", where+" not in "+strings.Join(tag.AllowedJurisdictions, ","))
			} else {
				trace("ATAG jurisdiction", "pass", "destination inside "+strings.Join(tag.AllowedJurisdictions, ","))
			}
		}
		if ev.Dest.Provider != "external" && contains(p.AllowedProviders, ev.Dest.Provider) {
			if !CloudAllowed(tag.AllowedClouds, ev.Dest.Provider, ev.Dest.Region) {
				hit("TX-ATG-002", "ATAG", sevIf(sens, m.SevHigh, m.SevMedium), "ATAG cloud restriction violated",
					fmt.Sprintf("ATAG %q may only be held on %s, but it was sent to %s.", tag.Tag, strings.Join(tag.AllowedClouds, ", "), ev.Dest.Label),
					"Send this dataset only to the clouds its ATAG lists, or update the ATAG after review.",
					map[string]string{"allowed_clouds": strings.Join(tag.AllowedClouds, ","), "destination_provider": ev.Dest.Provider, "destination_region": ev.Dest.Region})
				trace("ATAG clouds", "fail", ev.Dest.Provider+":"+ev.Dest.Region+" not in "+strings.Join(tag.AllowedClouds, ","))
			} else if len(tag.AllowedClouds) > 0 {
				trace("ATAG clouds", "pass", ev.Dest.Provider+" allowed")
			}
		}
		var atagHops []string
		for _, h := range ev.Path {
			if h.Country != "" && contains(p.AllowedCountries, h.Country) && !JurisdictionAllowed(tag.AllowedJurisdictions, h.Country, "") {
				atagHops = append(atagHops, nz(h.City, h.Country)+" ("+h.Country+")")
			}
		}
		if len(atagHops) > 0 {
			hit("TX-ATG-004", "ATAG", sevIf(sens, m.SevHigh, m.SevMedium), "ATAG data routed outside its jurisdictions",
				fmt.Sprintf("Packets for ATAG %q transited %s, outside %s.", tag.Tag, strings.Join(atagHops, ", "), joinJur(tag.AllowedJurisdictions)),
				"Route this dataset over paths that stay inside its ATAG jurisdictions.",
				map[string]string{"hops": strings.Join(atagHops, "; ")})
			trace("ATAG path", "fail", strings.Join(atagHops, ", "))
		}
	}

	// 13: routing / transit hops -------------------------------------
	var foreignHops []string
	for _, h := range ev.Path {
		if h.Country != "" && !contains(p.AllowedCountries, h.Country) {
			foreignHops = append(foreignHops, nz(h.City, h.Country)+" ("+h.Country+")")
		}
	}
	if len(foreignHops) > 0 && contains(p.AllowedCountries, dc) {
		hit("TX-RTE-001", "ROUTING", sevIf(plain, m.SevCritical, sevIf(sens, m.SevHigh, m.SevMedium)), "Packets routed through a foreign jurisdiction",
			fmt.Sprintf("Both ends are inside %s, but %d hop(s) transited %s.", p.JurisdictionName, len(foreignHops), strings.Join(foreignHops, ", ")),
			"Use private interconnects / domestic peering so traffic does not leave the jurisdiction.",
			map[string]string{"foreign_hops": strings.Join(foreignHops, "; "), "hop_count": strconv.Itoa(len(ev.Path))})
		trace("Packet path", "fail", strings.Join(foreignHops, ", "))
	} else if len(ev.Path) > 0 {
		trace("Packet path", "pass", fmt.Sprintf("%d hops inside jurisdiction", len(ev.Path)))
	}

	// 14: volume anomaly ----------------------------------------------
	if med, n := hist.MedianBytes(route); n >= 5 && med > 0 {
		factor := nzf(p.VolumeAnomalyFactor, 4)
		if float64(ev.Bytes) > factor*med && mb >= nzf(p.VolumeAnomalyMinMB, 512) {
			hit("TX-VOL-001", "VOLUME", sevIf(sens, m.SevHigh, m.SevMedium), "Unusual transfer volume",
				fmt.Sprintf("%.1f MB is %.1fx the route median of %.1f MB (%d samples).", mb, float64(ev.Bytes)/med, med/(1<<20), n),
				"Confirm the transfer was authorised (bulk export, migration) or investigate exfiltration.",
				map[string]string{"median_mb": fmt.Sprintf("%.1f", med/(1<<20)), "samples": strconv.Itoa(n)})
			trace("Volume baseline", "fail", fmt.Sprintf("%.1fx median", float64(ev.Bytes)/med))
		} else {
			trace("Volume baseline", "pass", fmt.Sprintf("%.1fx median", float64(ev.Bytes)/med))
		}
	}

	// verdict ----------------------------------------------------------
	res.MaxSeverity = m.SevNone
	for _, h := range res.Hits {
		res.MaxSeverity = m.MaxSeverity(res.MaxSeverity, h.Severity)
	}
	switch {
	case len(res.Hits) == 0:
		res.Verdict = "COMPLIANT"
	case p.Enforcement == "enforce" && res.MaxSeverity.Rank() >= m.SevHigh.Rank():
		res.Verdict = "BLOCKED"
	default:
		res.Verdict = "FLAGGED"
	}
	trace("Verdict", "info", fmt.Sprintf("%s (%d rule(s) fired, max %s)", res.Verdict, len(res.Hits), res.MaxSeverity))
	return res
}

func joinJur(list []string) string {
	var out []string
	for _, j := range list {
		out = append(out, JurisdictionLabel(j))
	}
	if len(out) == 0 {
		return "the app jurisdiction"
	}
	return strings.Join(out, "; ")
}

func nz(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func nzf(v, d float64) float64 {
	if v <= 0 {
		return d
	}
	return v
}
