package engine

import (
	"sort"
	"strings"
)

// Region is one data-centre region in the catalog.
type Region struct {
	Provider string  `json:"provider"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	City     string  `json:"city"`
	State    string  `json:"state"`
	Country  string  `json:"country"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
}

// Key is the "provider:region" identifier used across policies and assets.
func (r Region) Key() string { return r.Provider + ":" + r.Code }

// Provider is a cloud or data-centre operator.
type Provider struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // hyperscaler | sovereign | colocation
	HQCountry string `json:"hq_country"`
}

// ThirdParty is a known external (non-cloud) endpoint such as a SaaS processor.
type ThirdParty struct {
	Host    string `json:"host"`
	Company string `json:"company"`
	Service string `json:"service"`
	Country string `json:"country"`
	City    string `json:"city"`
}

// Providers lists every operator the engine knows.
var Providers = []Provider{
	{"aws", "Amazon Web Services", "hyperscaler", "US"},
	{"azure", "Microsoft Azure", "hyperscaler", "US"},
	{"gcp", "Google Cloud", "hyperscaler", "US"},
	{"oci", "Oracle Cloud", "hyperscaler", "US"},
	{"meghraj", "MeghRaj / NIC National Cloud", "sovereign", "IN"},
	{"yotta", "Yotta Data Services", "sovereign", "IN"},
	{"ctrls", "CtrlS Datacenters", "colocation", "IN"},
	{"esds", "ESDS Software Solution", "sovereign", "IN"},
	{"onprem", "On-premise data centre", "sovereign", ""},
}

// Regions is the region catalog (coordinates are city-level).
var Regions = []Region{
	// India
	{"aws", "ap-south-1", "Asia Pacific (Mumbai)", "Mumbai", "Maharashtra", "IN", 19.08, 72.88},
	{"aws", "ap-south-2", "Asia Pacific (Hyderabad)", "Hyderabad", "Telangana", "IN", 17.39, 78.49},
	{"azure", "centralindia", "Central India", "Pune", "Maharashtra", "IN", 18.52, 73.86},
	{"azure", "southindia", "South India", "Chennai", "Tamil Nadu", "IN", 13.08, 80.27},
	{"azure", "westindia", "West India", "Mumbai", "Maharashtra", "IN", 19.08, 72.88},
	{"gcp", "asia-south1", "Mumbai", "Mumbai", "Maharashtra", "IN", 19.08, 72.88},
	{"gcp", "asia-south2", "Delhi", "Delhi", "Delhi", "IN", 28.61, 77.21},
	{"oci", "ap-mumbai-1", "India West (Mumbai)", "Mumbai", "Maharashtra", "IN", 19.08, 72.88},
	{"oci", "ap-hyderabad-1", "India South (Hyderabad)", "Hyderabad", "Telangana", "IN", 17.39, 78.49},
	{"meghraj", "nic-delhi", "NIC National Data Centre Delhi", "Delhi", "Delhi", "IN", 28.61, 77.21},
	{"meghraj", "nic-hyderabad", "NIC National Data Centre Hyderabad", "Hyderabad", "Telangana", "IN", 17.39, 78.49},
	{"meghraj", "nic-bhubaneswar", "NIC National Data Centre Bhubaneswar", "Bhubaneswar", "Odisha", "IN", 20.30, 85.82},
	{"meghraj", "nic-pune", "NIC National Data Centre Pune", "Pune", "Maharashtra", "IN", 18.52, 73.86},
	{"yotta", "nm1", "Yotta NM1 Navi Mumbai", "Navi Mumbai", "Maharashtra", "IN", 19.03, 73.03},
	{"yotta", "d1", "Yotta D1 Greater Noida", "Greater Noida", "Uttar Pradesh", "IN", 28.47, 77.50},
	{"ctrls", "hyd1", "CtrlS Hyderabad", "Hyderabad", "Telangana", "IN", 17.39, 78.49},
	{"ctrls", "mum1", "CtrlS Mumbai", "Mumbai", "Maharashtra", "IN", 19.08, 72.88},
	{"esds", "nashik", "ESDS Nashik", "Nashik", "Maharashtra", "IN", 20.00, 73.79},
	{"onprem", "vizag-dc", "State DC Visakhapatnam", "Visakhapatnam", "Andhra Pradesh", "IN", 17.69, 83.22},
	{"onprem", "amaravati-sdc", "AP State Data Centre Amaravati", "Amaravati", "Andhra Pradesh", "IN", 16.51, 80.52},
	// Rest of world
	{"aws", "us-east-1", "US East (N. Virginia)", "Ashburn", "Virginia", "US", 39.04, -77.49},
	{"aws", "us-west-2", "US West (Oregon)", "Boardman", "Oregon", "US", 45.84, -119.70},
	{"aws", "eu-central-1", "Europe (Frankfurt)", "Frankfurt", "Hesse", "DE", 50.11, 8.68},
	{"aws", "eu-west-1", "Europe (Ireland)", "Dublin", "Leinster", "IE", 53.35, -6.26},
	{"aws", "eu-west-3", "Europe (Paris)", "Paris", "Ile-de-France", "FR", 48.86, 2.35},
	{"aws", "ap-southeast-1", "Asia Pacific (Singapore)", "Singapore", "Singapore", "SG", 1.35, 103.82},
	{"aws", "me-central-1", "Middle East (UAE)", "Dubai", "Dubai", "AE", 25.20, 55.27},
	{"azure", "eastus", "East US", "Richmond", "Virginia", "US", 37.54, -77.44},
	{"azure", "westeurope", "West Europe", "Amsterdam", "North Holland", "NL", 52.37, 4.90},
	{"azure", "germanywestcentral", "Germany West Central", "Frankfurt", "Hesse", "DE", 50.11, 8.68},
	{"azure", "southeastasia", "Southeast Asia", "Singapore", "Singapore", "SG", 1.35, 103.82},
	{"gcp", "us-central1", "Iowa", "Council Bluffs", "Iowa", "US", 41.26, -95.86},
	{"gcp", "europe-west1", "Belgium", "St. Ghislain", "Hainaut", "BE", 50.45, 3.82},
	{"gcp", "europe-west3", "Frankfurt", "Frankfurt", "Hesse", "DE", 50.11, 8.68},
	{"gcp", "asia-southeast1", "Singapore", "Singapore", "Singapore", "SG", 1.35, 103.82},
	{"oci", "eu-frankfurt-1", "Germany Central (Frankfurt)", "Frankfurt", "Hesse", "DE", 50.11, 8.68},
	{"oci", "us-ashburn-1", "US East (Ashburn)", "Ashburn", "Virginia", "US", 39.04, -77.49},
}

// ThirdParties are known external endpoints (fictional SaaS processors used by the simulator and examples).
var ThirdParties = []ThirdParty{
	{"api.trackly-analytics.io", "Trackly Analytics", "Product analytics", "US", "San Francisco"},
	{"ingest.logvault.cloud", "LogVault", "Log aggregation", "US", "Seattle"},
	{"cdn.edgecache.net", "EdgeCache", "CDN / edge cache", "SG", "Singapore"},
	{"mail.sendpost.in", "SendPost India", "Transactional email", "IN", "Bengaluru"},
	{"kyc.verifyfast.in", "VerifyFast", "KYC verification", "IN", "Hyderabad"},
	{"backup.coldstore.eu", "ColdStore", "Offsite backup", "DE", "Berlin"},
	{"sms.alertline.co.in", "AlertLine", "SMS gateway", "IN", "Pune"},
	{"ml.inferhub.ai", "InferHub", "Hosted ML inference", "US", "Austin"},
}

// CountryNames maps ISO codes used in the catalog to names.
var CountryNames = map[string]string{
	"IN": "India", "US": "United States", "DE": "Germany", "IE": "Ireland", "FR": "France",
	"NL": "Netherlands", "BE": "Belgium", "SG": "Singapore", "AE": "United Arab Emirates", "UNKNOWN": "Unknown",
}

var regionIndex = func() map[string]Region {
	m := map[string]Region{}
	for _, r := range Regions {
		m[r.Key()] = r
	}
	return m
}()

var tpIndex = func() map[string]ThirdParty {
	m := map[string]ThirdParty{}
	for _, t := range ThirdParties {
		m[strings.ToLower(t.Host)] = t
	}
	return m
}()

// LookupRegion resolves "provider:region" (or provider + region).
func LookupRegion(provider, code string) (Region, bool) {
	r, ok := regionIndex[strings.ToLower(provider)+":"+strings.ToLower(code)]
	return r, ok
}

// LookupRegionKey resolves a "provider:region" key.
func LookupRegionKey(key string) (Region, bool) {
	r, ok := regionIndex[strings.ToLower(key)]
	return r, ok
}

// LookupThirdParty resolves a host (or a subdomain of a known host).
func LookupThirdParty(host string) (ThirdParty, bool) {
	h := strings.ToLower(strings.TrimSpace(host))
	if t, ok := tpIndex[h]; ok {
		return t, true
	}
	for k, t := range tpIndex {
		if strings.HasSuffix(h, "."+k) {
			return t, true
		}
	}
	return ThirdParty{}, false
}

// ProviderName returns the display name of a provider id.
func ProviderName(id string) string {
	for _, p := range Providers {
		if p.ID == id {
			return p.Name
		}
	}
	if id == "external" {
		return "External endpoint"
	}
	return id
}

// RegionsByCountry returns region keys grouped by country (for UI pickers).
func RegionsByCountry() map[string][]string {
	out := map[string][]string{}
	for _, r := range Regions {
		out[r.Country] = append(out[r.Country], r.Key())
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}
