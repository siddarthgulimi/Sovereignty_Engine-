package engine

// RuleDoc documents one detection rule (shown in the UI and docs).
type RuleDoc struct {
	RuleID    string `json:"rule_id"`
	Area      string `json:"area"` // transmission | storage | quota
	Category  string `json:"category"`
	Title     string `json:"title"`
	Condition string `json:"condition"`
	Severity  string `json:"severity"`
}

// RuleCatalog lists every rule the embedded engine evaluates.
var RuleCatalog = []RuleDoc{
	{"TX-JUR-001", "transmission", "JURISDICTION", "Data left the approved jurisdiction", "destination country ∉ policy.allowed_countries", "CRITICAL if sensitive class, else HIGH"},
	{"TX-JUR-002", "transmission", "JURISDICTION", "Destination jurisdiction unknown", "destination endpoint cannot be resolved to a country", "CRITICAL if sensitive, else HIGH"},
	{"TX-JUR-003", "transmission", "JURISDICTION", "Data left the approved state", "policy.allowed_states set and destination state ∉ list", "HIGH if sensitive, else MEDIUM"},
	{"TX-CLD-001", "transmission", "UNAPPROVED_CLOUD", "Transfer to an unapproved cloud provider", "destination provider ∉ policy.allowed_providers", "HIGH if sensitive, else MEDIUM"},
	{"TX-CLD-002", "transmission", "UNAPPROVED_CLOUD", "Transfer to an unapproved region", "policy.allowed_regions set and destination provider:region ∉ list", "MEDIUM"},
	{"TX-3P-001", "transmission", "THIRD_PARTY", "Data sent to an unapproved third-party endpoint", "external endpoint ∉ policy.approved_processors", "CRITICAL if sensitive and foreign, else HIGH"},
	{"TX-ENC-001", "transmission", "TRANSIT_ENCRYPTION", "Unencrypted transmission", "encrypted=false, plaintext protocol (HTTP/FTP/Telnet/SMTP/LDAP) or plaintext port without TLS", "CRITICAL if sensitive, else HIGH"},
	{"TX-ENC-002", "transmission", "TRANSIT_ENCRYPTION", "Weak TLS version", "tls_version < policy.min_tls", "HIGH for TLS ≤ 1.0, else MEDIUM"},
	{"TX-ENC-003", "transmission", "TRANSIT_ENCRYPTION", "TLS downgrade on an established route", "tls_version < last TLS version seen on the same route", "HIGH"},
	{"TX-ENC-004", "transmission", "TRANSIT_ENCRYPTION", "Weak cipher suite", "cipher contains RC4, 3DES, DES-CBC, NULL, EXPORT, MD5 or ANON", "MEDIUM"},
	{"TX-TAG-001", "transmission", "TAGGING", "No ATAG on data in transit", "dataset_tag empty and no source_asset to inherit from", "HIGH if ≥ untagged_high_volume_mb or sensitive, else MEDIUM"},
	{"TX-TAG-002", "transmission", "TAGGING", "Unregistered ATAG", "dataset_tag not registered as an ATAG for the app", "MEDIUM"},
	{"TX-TAG-003", "transmission", "TAGGING", "ATAG missing sovereignty labels", "sensitive ATAG lacks a label in policy.required_tags", "HIGH"},
	{"TX-ATG-001", "transmission", "ATAG", "ATAG jurisdiction violated", "destination inside the app policy but outside atag.allowed_jurisdictions (country or state)", "CRITICAL if sensitive, else HIGH"},
	{"TX-ATG-002", "transmission", "ATAG", "ATAG cloud restriction violated", "destination provider/region approved by policy but not in atag.allowed_clouds", "HIGH if sensitive, else MEDIUM"},
	{"TX-ATG-003", "transmission", "ATAG", "ATAG requires encryption in transit", "atag.requires_encryption_in_transit and the flow is plaintext (replaces TX-ENC-001)", "CRITICAL"},
	{"TX-ATG-004", "transmission", "ATAG", "ATAG data routed outside its jurisdictions", "a path hop inside the policy countries but outside atag.allowed_jurisdictions", "HIGH if sensitive, else MEDIUM"},
	{"TX-RTE-001", "transmission", "ROUTING", "Packets routed through a foreign jurisdiction", "a path hop country ∉ allowed_countries while the destination is allowed", "CRITICAL if plaintext, HIGH if sensitive, else MEDIUM"},
	{"TX-VOL-001", "transmission", "VOLUME", "Unusual transfer volume", "bytes > volume_anomaly_factor × route median (≥ 5 samples) and ≥ volume_anomaly_min_mb", "HIGH if sensitive, else MEDIUM"},
	{"ST-RES-001", "storage", "RESIDENCY", "Primary storage region inside jurisdiction", "primary region country ∉ allowed_countries", "CRITICAL if sensitive, else HIGH"},
	{"ST-RES-002", "storage", "RESIDENCY", "Replicas inside jurisdiction", "any replica region outside the jurisdiction", "CRITICAL if sensitive, else HIGH"},
	{"ST-RES-003", "storage", "RESIDENCY", "Backups and snapshots inside jurisdiction", "any backup/snapshot region outside the jurisdiction", "CRITICAL if sensitive, else HIGH"},
	{"ST-RES-004", "storage", "RESIDENCY", "Attached compute co-located in jurisdiction", "compute_region outside the jurisdiction", "HIGH"},
	{"ST-RES-005", "storage", "RESIDENCY", "Caches / in-memory copies in jurisdiction", "memory_region outside the jurisdiction", "HIGH if sensitive, else MEDIUM"},
	{"ST-RES-006", "storage", "RESIDENCY", "Primary copy inside approved state", "allowed_states set and primary state ∉ list", "HIGH if sensitive, else MEDIUM"},
	{"ST-RES-007", "storage", "RESIDENCY", "Hosted on an approved provider", "provider ∉ allowed_providers", "HIGH if sensitive, else MEDIUM"},
	{"ST-ENC-001", "storage", "KEY_CUSTODY", "Encryption at rest enabled", "at_rest=false or key_type=none", "CRITICAL if sensitive, else HIGH"},
	{"ST-ENC-002", "storage", "KEY_CUSTODY", "Encryption keys held inside jurisdiction", "key_location outside the jurisdiction", "HIGH"},
	{"ST-ENC-003", "storage", "KEY_CUSTODY", "Key custody meets policy", "key_type weaker than policy.key_custody", "MEDIUM"},
	{"ST-ACC-001", "storage", "PUBLIC_ACCESS", "No public write access", "public_write=true", "CRITICAL"},
	{"ST-ACC-002", "storage", "PUBLIC_ACCESS", "No public read access", "public_read=true", "CRITICAL if sensitive, LOW if PUBLIC class, else HIGH"},
	{"ST-IAM-001", "storage", "IAM", "No wildcard IAM principals", "wildcard_principals > 0", "HIGH if sensitive, else MEDIUM"},
	{"ST-IAM-002", "storage", "IAM", "Least-privilege administration", "admin_principals > 5", "MEDIUM"},
	{"ST-TLS-001", "storage", "TRANSIT", "Encrypted transport enforced", "tls_enforced=false", "HIGH if sensitive, else MEDIUM"},
	{"ST-TLS-002", "storage", "TRANSIT", "Minimum TLS version meets policy", "min_tls < policy.min_tls", "MEDIUM"},
	{"ST-LOG-001", "storage", "LOGGING", "Audit logging enabled", "audit_log=false", "MEDIUM"},
	{"ST-LOG-002", "storage", "LOGGING", "Versioning / point-in-time recovery", "versioning=false (objects, databases, file shares)", "MEDIUM if sensitive, else LOW"},
	{"ST-LOG-003", "storage", "LOGGING", "Deletion protection on sensitive data", "sensitive class and deletion_protection=false", "LOW"},
	{"ST-TAG-001", "storage", "TAGGING", "ATAG assigned", "dataset_tag empty or not a registered ATAG", "HIGH if sensitive and untagged, else MEDIUM"},
	{"ST-ATG-001", "storage", "ATAG", "Every copy inside its ATAG jurisdictions", "primary, replica, backup, compute or cache inside the policy but outside atag.allowed_jurisdictions", "CRITICAL if sensitive, else HIGH"},
	{"ST-ATG-002", "storage", "ATAG", "Every copy on a cloud its ATAG allows", "a copy on an approved provider not in atag.allowed_clouds", "HIGH if sensitive, else MEDIUM"},
	{"ST-ATG-003", "storage", "ATAG", "Sovereign key custody required by ATAG", "atag.requires_sovereign_kms and the key is not customer-managed/HSM inside the ATAG jurisdictions", "HIGH"},
	{"QTA-080", "quota", "QUOTA", "Usage quota 80% reached", "a metered counter crossed 80% of its limit in the current window", "MEDIUM"},
	{"QTA-095", "quota", "QUOTA", "Usage quota 95% reached", "a metered counter crossed 95%", "HIGH"},
	{"QTA-100", "quota", "QUOTA", "Usage quota 100% reached", "a metered counter reached its limit (hard: rejected; soft: overage)", "HIGH"},
}

// RuleByID returns a rule's documentation.
func RuleByID(id string) *RuleDoc {
	for i := range RuleCatalog {
		if RuleCatalog[i].RuleID == id {
			return &RuleCatalog[i]
		}
	}
	return nil
}
