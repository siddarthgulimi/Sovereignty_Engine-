package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// ATAG (Application & Dataset Sovereignty Tag) helpers.
//
// A jurisdiction entry is either a country code ("IN") or a country plus a
// state ("IN:Telangana"). A cloud entry is a provider id ("aws") or an exact
// region key ("aws:ap-south-1").

// ATAGRuleIDs are the rules that test a dataset against its ATAG.
var ATAGRuleIDs = map[string]bool{
	"TX-ATG-001": true, "TX-ATG-002": true, "TX-ATG-003": true, "TX-ATG-004": true,
	"ST-ATG-001": true, "ST-ATG-002": true, "ST-ATG-003": true,
	"TX-TAG-001": true, "TX-TAG-002": true, "TX-TAG-003": true, "ST-TAG-001": true,
}

// ATagID returns the stable id for an app's tag key.
func ATagID(appID, tag string) string {
	h := sha256.Sum256([]byte(strings.ToLower(appID + "|" + tag)))
	return "atag_" + hex.EncodeToString(h[:4])
}

// ParseJurisdiction splits "IN:Telangana" into ("IN", "Telangana").
func ParseJurisdiction(j string) (country, state string) {
	j = strings.TrimSpace(j)
	if i := strings.Index(j, ":"); i >= 0 {
		return strings.ToUpper(strings.TrimSpace(j[:i])), strings.TrimSpace(j[i+1:])
	}
	return strings.ToUpper(j), ""
}

// JurisdictionLabel renders "IN:Telangana" as "Telangana, India".
func JurisdictionLabel(j string) string {
	c, s := ParseJurisdiction(j)
	if s == "" {
		return cname(c)
	}
	return s + ", " + cname(c)
}

// JurisdictionAllowed reports whether a location (country + optional state)
// is inside the list. An empty list allows everything. A location with an
// unknown state is judged at country level only.
func JurisdictionAllowed(list []string, country, state string) bool {
	if len(list) == 0 {
		return true
	}
	for _, j := range list {
		c, s := ParseJurisdiction(j)
		if !strings.EqualFold(c, country) {
			continue
		}
		if s == "" || state == "" || strings.EqualFold(s, state) {
			return true
		}
	}
	return false
}

// CloudAllowed reports whether provider/region matches the ATAG cloud list.
func CloudAllowed(list []string, provider, region string) bool {
	if len(list) == 0 {
		return true
	}
	for _, c := range list {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == strings.ToLower(provider) || c == strings.ToLower(provider+":"+region) {
			return true
		}
	}
	return false
}

// ATAGAllowsRegion reports whether a "provider:region" key satisfies both the
// jurisdiction and cloud restrictions of an ATAG.
func ATAGAllowsRegion(t m.DatasetTag, key string) bool {
	r, _ := regionInfo(key)
	return JurisdictionAllowed(t.AllowedJurisdictions, r.Country, r.State) && CloudAllowed(t.AllowedClouds, r.Provider, r.Code)
}

// NormalizeATAG fills defaults so every tag is a complete ATAG.
func NormalizeATAG(appID string, p m.SovereigntyPolicy, t *m.DatasetTag) {
	t.AppID = appID
	t.Tag = strings.ToLower(strings.TrimSpace(t.Tag))
	t.DataClass = strings.ToUpper(strings.TrimSpace(t.DataClass))
	t.Residency = strings.ToUpper(strings.TrimSpace(t.Residency))
	if t.ATagID == "" {
		t.ATagID = ATagID(appID, t.Tag)
	}
	if t.DatasetName == "" {
		t.DatasetName = t.Tag
	}
	if t.Labels == nil {
		t.Labels = map[string]string{}
	}
	clean := func(in []string, upperCountry bool) []string {
		seen := map[string]bool{}
		out := []string{}
		for _, x := range in {
			x = strings.TrimSpace(x)
			if x == "" {
				continue
			}
			if upperCountry {
				c, s := ParseJurisdiction(x)
				x = c
				if s != "" {
					x = c + ":" + s
				}
			} else {
				x = strings.ToLower(x)
			}
			if !seen[strings.ToLower(x)] {
				seen[strings.ToLower(x)] = true
				out = append(out, x)
			}
		}
		return out
	}
	t.AllowedJurisdictions = clean(t.AllowedJurisdictions, true)
	t.AllowedClouds = clean(t.AllowedClouds, false)
	if len(t.AllowedJurisdictions) == 0 {
		if t.Residency != "" && len(t.Residency) == 2 {
			t.AllowedJurisdictions = []string{t.Residency}
		} else {
			t.AllowedJurisdictions = append([]string{}, p.AllowedCountries...)
		}
	}
	if t.OriginJurisdiction == "" {
		switch {
		case t.Residency != "" && len(t.Residency) == 2:
			t.OriginJurisdiction = t.Residency
		case len(t.AllowedJurisdictions) > 0:
			t.OriginJurisdiction = t.AllowedJurisdictions[0]
		}
	} else {
		c, s := ParseJurisdiction(t.OriginJurisdiction)
		t.OriginJurisdiction = c
		if s != "" {
			t.OriginJurisdiction = c + ":" + s
		}
	}
	if t.Residency == "" && t.OriginJurisdiction != "" {
		c, _ := ParseJurisdiction(t.OriginJurisdiction)
		t.Residency = c
	}
	if t.Residency != "" {
		t.Labels["residency"] = t.Residency
	}
	if IsSensitive(p, t.DataClass) && !t.RequiresEncryptionInTransit {
		// sensitive data always requires transport encryption
		t.RequiresEncryptionInTransit = true
	}
}

// ValidateATAG returns problems that make an ATAG unusable.
func ValidateATAG(t m.DatasetTag) []string {
	var out []string
	if t.Tag == "" {
		out = append(out, "tag key is required")
	}
	if t.DataClass == "" {
		out = append(out, "data class is required")
	}
	for _, j := range t.AllowedJurisdictions {
		if c, _ := ParseJurisdiction(j); len(c) != 2 {
			out = append(out, "jurisdiction "+j+" must start with a 2-letter country code")
		}
	}
	for _, c := range t.AllowedClouds {
		prov := strings.SplitN(c, ":", 2)[0]
		known := false
		for _, pv := range Providers {
			if pv.ID == prov {
				known = true
			}
		}
		if !known {
			out = append(out, "unknown cloud "+c)
		}
	}
	return out
}

// RegionsAllowedByATAG lists catalog regions that satisfy the policy and the ATAG.
func RegionsAllowedByATAG(p m.SovereigntyPolicy, t m.DatasetTag) []string {
	var out []string
	for _, r := range Regions {
		if !contains(p.AllowedCountries, r.Country) || !contains(p.AllowedProviders, r.Provider) {
			continue
		}
		if len(p.AllowedStates) > 0 && !contains(p.AllowedStates, r.State) {
			continue
		}
		if ATAGAllowsRegion(t, r.Key()) {
			out = append(out, r.Key())
		}
	}
	sort.Strings(out)
	return out
}
