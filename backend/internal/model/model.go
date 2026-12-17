// Package model holds every data structure shared by the embedded Sovereignty
// Engine, the persistence layer and the HTTP API. Field names are the JSON
// schema used on disk and over the wire (see docs/SCHEMAS.md).
package model

import "time"

// ---------------------------------------------------------------- severities

type Severity string

const (
	SevCritical Severity = "CRITICAL"
	SevHigh     Severity = "HIGH"
	SevMedium   Severity = "MEDIUM"
	SevLow      Severity = "LOW"
	SevNone     Severity = "NONE"
)

// Rank orders severities so they can be compared (CRITICAL = 4 ... NONE = 0).
func (s Severity) Rank() int {
	switch s {
	case SevCritical:
		return 4
	case SevHigh:
		return 3
	case SevMedium:
		return 2
	case SevLow:
		return 1
	}
	return 0
}

// MaxSeverity returns the more serious of two severities.
func MaxSeverity(a, b Severity) Severity {
	if b.Rank() > a.Rank() {
		return b
	}
	return a
}

// ---------------------------------------------------------------- identity

// Role controls what a signed-in user may do inside one app workspace.
type Role string

const (
	RoleTeamAdmin Role = "team_admin" // every app, quotas, users, provisioning
	RoleAppOwner  Role = "app_owner"  // edit app specs, policy, tags, keys
	RoleAnalyst   Role = "analyst"    // run scans/scenarios, triage flags
	RoleViewer    Role = "viewer"     // read only
)

// RoleRank orders roles by privilege.
func (r Role) Rank() int {
	switch r {
	case RoleTeamAdmin:
		return 4
	case RoleAppOwner:
		return 3
	case RoleAnalyst:
		return 2
	case RoleViewer:
		return 1
	}
	return 0
}

// User is a Sovereign Team member. Passwords are PBKDF2-SHA256 hashed.
type User struct {
	Username    string                   `json:"username"`
	DisplayName string                   `json:"display_name"`
	Email       string                   `json:"email,omitempty"`
	Salt        string                   `json:"salt"`
	Hash        string                   `json:"hash"`
	TeamAdmin   bool                     `json:"team_admin"`
	Grants      []AppWorkspaceCredential `json:"grants"` // one per app the user may enter
	CreatedAt   time.Time                `json:"created_at"`
	LastLogin   *time.Time               `json:"last_login,omitempty"`
	FailedCount int                      `json:"failed_count"`
	LockedUntil *time.Time               `json:"locked_until,omitempty"`
}

// CredentialKind distinguishes interactive logins from machine keys.
type CredentialKind string

const (
	CredUserLogin CredentialKind = "user_login" // a user's grant to enter an app workspace
	CredIngestKey CredentialKind = "ingest_key" // telemetry connector: may push events
	CredReadKey   CredentialKind = "read_key"   // reporting connector: may read results
)

// AppWorkspaceCredential binds one principal (a user or an API key) to exactly
// one app workspace with a role and scopes. Everything that principal sees or
// changes is filtered to AppID: this is the segregation boundary.
type AppWorkspaceCredential struct {
	CredentialID string         `json:"credential_id"`
	AppID        string         `json:"app_id"`
	Kind         CredentialKind `json:"kind"`
	Principal    string         `json:"principal"` // username, or key label
	Role         Role           `json:"role"`
	Scopes       []string       `json:"scopes"`
	KeyPrefix    string         `json:"key_prefix,omitempty"` // first chars of the key, shown in UI
	SecretHash   string         `json:"secret_hash,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	CreatedBy    string         `json:"created_by,omitempty"`
	LastUsedAt   *time.Time     `json:"last_used_at,omitempty"`
	Revoked      bool           `json:"revoked"`
	RevokedAt    *time.Time     `json:"revoked_at,omitempty"`
}

// ---------------------------------------------------------------- apps

// App is one registered application (app_name) with its own isolated
// workspace: policy, keys, tags, quota and all engine data.
type App struct {
	AppID       string                   `json:"app_id"`
	AppName     string                   `json:"app_name"`
	Description string                   `json:"description"`
	Owner       string                   `json:"owner"`
	Team        string                   `json:"team"`
	Environment string                   `json:"environment"` // production, staging, sandbox
	AppType     string                   `json:"app_type"`    // web, mobile, standalone, api, batch
	Color       string                   `json:"color"`
	Policy      SovereigntyPolicy        `json:"policy"`
	Quota       UsageQuota               `json:"quota"`
	Tags        []DatasetTag             `json:"tags"`
	Keys        []AppWorkspaceCredential `json:"keys"` // machine credentials (ingest/read)
	CreatedAt   time.Time                `json:"created_at"`
	UpdatedAt   time.Time                `json:"updated_at"`
}

// SovereigntyPolicy is the rulebook the embedded engine evaluates for one app.
type SovereigntyPolicy struct {
	JurisdictionName     string   `json:"jurisdiction_name"`     // e.g. "India"
	AllowedCountries     []string `json:"allowed_countries"`     // ISO-3166 alpha-2
	AllowedStates        []string `json:"allowed_states"`        // optional state-level residency (e.g. "Telangana")
	AllowedProviders     []string `json:"allowed_providers"`     // provider ids from the catalog
	AllowedRegions       []string `json:"allowed_regions"`       // "provider:region"; empty = any region of an allowed provider inside allowed countries
	ApprovedProcessors   []string `json:"approved_processors"`   // third-party endpoint hosts that are contractually approved
	KeyCustody           string   `json:"key_custody"`           // any | provider_managed | in_jurisdiction_kms | hsm
	MinTLS               string   `json:"min_tls"`               // "1.2" or "1.3"
	RequiredTags         []string `json:"required_tags"`         // tag keys every sensitive dataset must carry, e.g. "residency"
	SensitiveClasses     []string `json:"sensitive_classes"`     // PII, PHI, FINANCIAL, GOV_SECRET ...
	ComplianceProfile    []string `json:"compliance_profile"`    // DPDP-2023, GDPR, RBI-LOCALISATION ...
	Enforcement          string   `json:"enforcement"`           // monitor | enforce (enforce marks violating flows BLOCKED)
	VolumeAnomalyFactor  float64  `json:"volume_anomaly_factor"` // flag when bytes > factor x route median
	VolumeAnomalyMinMB   float64  `json:"volume_anomaly_min_mb"`
	UntaggedHighVolumeMB float64  `json:"untagged_high_volume_mb"`
}

// DatasetTag is an ATAG (Application & Dataset Sovereignty Tag). It is attached
// to datasets, storage assets, replication/API streams and workloads, and every
// storage scan and transmission evaluation checks the data against it.
type DatasetTag struct {
	ATagID       string `json:"atag_id"` // stable id, e.g. atag_3f9c21ab
	AppID        string `json:"app_id"`
	Tag          string `json:"tag"`           // short key carried by assets and flows, e.g. "citizen-kyc"
	DatasetName  string `json:"dataset_name"`  // human name of the dataset
	WorkloadName string `json:"workload_name"` // workload / service that produces or processes it
	DataClass    string `json:"data_class"`    // PII, PHI, FINANCIAL, GOV_SECRET, INTERNAL, PUBLIC
	// OriginJurisdiction is where the data was created: "IN" or "IN:Telangana".
	OriginJurisdiction string `json:"origin_jurisdiction"`
	// AllowedJurisdictions lists where copies may live or travel: "IN", "IN:Telangana", "DE" ...
	// Empty means "the app policy's jurisdiction".
	AllowedJurisdictions []string `json:"allowed_jurisdictions"`
	// AllowedClouds lists providers ("aws") or exact regions ("aws:ap-south-1"). Empty = any approved provider.
	AllowedClouds               []string          `json:"allowed_clouds"`
	RequiresEncryptionInTransit bool              `json:"requires_encryption_in_transit"`
	RequiresSovereignKMS        bool              `json:"requires_sovereign_kms"` // customer-managed or HSM key held inside the allowed jurisdictions
	Residency                   string            `json:"residency"`              // legacy single-country label (kept for compatibility)
	Owner                       string            `json:"owner"`
	Description                 string            `json:"description"`
	Labels                      map[string]string `json:"labels"` // extra sovereignty labels: retention=7y ...
	CreatedAt                   time.Time         `json:"created_at"`
	UpdatedAt                   time.Time         `json:"updated_at"`
}

// ---------------------------------------------------------------- quota

// QuotaLimits are the limited-usage ceilings for one app / credential scope.
type QuotaLimits struct {
	EventsPerDay            int `json:"events_per_day"`
	EventsPerMonth          int `json:"events_per_month"`
	ScanRunsPerDay          int `json:"scan_runs_per_day"`
	FlowEvaluationsPerMonth int `json:"flow_evaluations_per_month"`
	MaxMonitoredAssets      int `json:"max_monitored_assets"`
	RatePerMinute           int `json:"rate_per_minute"`
}

// QuotaUsage is the live metering state for the current day/month windows.
type QuotaUsage struct {
	DayKey          string `json:"day_key"`   // 2026-12-08 (UTC)
	MonthKey        string `json:"month_key"` // 2026-12
	EventsToday     int    `json:"events_today"`
	EventsMonth     int    `json:"events_month"`
	ScanRunsToday   int    `json:"scan_runs_today"`
	FlowEvalsMonth  int    `json:"flow_evals_month"`
	MonitoredAssets int    `json:"monitored_assets"`
	RejectedTotal   int    `json:"rejected_total"`
	OverageTotal    int    `json:"overage_total"`
}

// UsageQuota is the quota definition plus live usage for an app.
type UsageQuota struct {
	Plan          string          `json:"plan"` // Starter, Standard, Enterprise, Sandbox
	Mode          string          `json:"mode"` // hard (reject) | soft (allow + record overage)
	Limits        QuotaLimits     `json:"limits"`
	Usage         QuotaUsage      `json:"usage"`
	WarningsFired map[string]bool `json:"warnings_fired"` // "events_month:2026-12:80" -> true
	Events        []QuotaEvent    `json:"events"`
}

// QuotaEvent is a quota warning, rejection or change, also written to the audit trail.
type QuotaEvent struct {
	At        time.Time `json:"at"`
	Counter   string    `json:"counter"`
	Kind      string    `json:"kind"` // warning_80 | warning_95 | exhausted | rejected | overage | limit_changed | rate_limited
	Used      int       `json:"used"`
	Limit     int       `json:"limit"`
	Message   string    `json:"message"`
	Principal string    `json:"principal"`
}

// ---------------------------------------------------------------- transmissions

// Endpoint is one side of a data transmission.
type Endpoint struct {
	Provider string `json:"provider"`           // catalog provider id, or "external"
	Region   string `json:"region,omitempty"`   // provider region code
	Endpoint string `json:"endpoint,omitempty"` // host, service or IP
	Country  string `json:"country,omitempty"`  // resolved by the engine
	State    string `json:"state,omitempty"`    // resolved by the engine
	City     string `json:"city,omitempty"`
	Label    string `json:"label,omitempty"` // human readable, resolved by the engine
}

// Hop is one network hop observed on the packet path.
type Hop struct {
	Provider string `json:"provider,omitempty"`
	Region   string `json:"region,omitempty"`
	ASN      string `json:"asn,omitempty"`
	Country  string `json:"country"`
	City     string `json:"city,omitempty"`
}

// TransmissionEvent is one observed data movement (network flow, replication,
// backup copy, API export...) reported by a telemetry connector or the simulator.
type TransmissionEvent struct {
	EventID    string    `json:"event_id"`
	AppID      string    `json:"app_id"`
	Timestamp  time.Time `json:"timestamp"`
	Kind       string    `json:"kind"` // replication | backup | api_call | export | sync | stream
	Source     Endpoint  `json:"source"`
	Dest       Endpoint  `json:"destination"`
	Protocol   string    `json:"protocol"` // HTTPS, TLS, SFTP, FTP, HTTP, gRPC, PostgreSQL ...
	Port       int       `json:"port"`
	Encrypted  bool      `json:"encrypted"`
	TLSVersion string    `json:"tls_version,omitempty"` // 1.3 | 1.2 | 1.1 | 1.0 | SSLv3
	Cipher     string    `json:"cipher,omitempty"`
	Bytes      int64     `json:"bytes"`
	Packets    int64     `json:"packets"`
	DatasetTag string    `json:"dataset_tag,omitempty"` // the ATAG key carried by the flow
	DataClass  string    `json:"data_class,omitempty"`
	// SourceAsset lets a flow inherit its ATAG from the storage asset it was read from.
	SourceAsset   string `json:"source_asset,omitempty"`
	ATAGInherited bool   `json:"atag_inherited,omitempty"`
	Path          []Hop  `json:"path,omitempty"`
	Reporter      string `json:"reporter"` // credential / connector that sent it
	Simulated     bool   `json:"simulated"`
}

// RuleHit is one rule that fired on an event or asset.
type RuleHit struct {
	RuleID   string            `json:"rule_id"`
	Category string            `json:"category"` // JURISDICTION, UNAPPROVED_CLOUD, THIRD_PARTY, TRANSIT_ENCRYPTION, TAGGING, ROUTING, VOLUME, RESIDENCY, KEY_CUSTODY, PUBLIC_ACCESS, IAM, LOGGING, QUOTA
	Severity Severity          `json:"severity"`
	Title    string            `json:"title"`
	Reason   string            `json:"reason"` // the exact condition that fired
	Evidence map[string]string `json:"evidence"`
	Remedy   string            `json:"remediation"`
}

// TraceStep records every check the engine ran, passed or failed (explainability).
type TraceStep struct {
	Check  string `json:"check"`
	Result string `json:"result"` // pass | fail | skip | info
	Detail string `json:"detail"`
}

// TransmissionFlagEvent is the engine's evaluation of one TransmissionEvent.
type TransmissionFlagEvent struct {
	Event       TransmissionEvent `json:"event"`
	Verdict     string            `json:"verdict"` // COMPLIANT | FLAGGED | BLOCKED
	MaxSeverity Severity          `json:"max_severity"`
	Hits        []RuleHit         `json:"hits"`
	Trace       []TraceStep       `json:"trace"`
	FlagIDs     []string          `json:"flag_ids"`
	EvaluatedAt time.Time         `json:"evaluated_at"`
	OverQuota   bool              `json:"over_quota,omitempty"`
}

// ---------------------------------------------------------------- storage

type EncryptionConfig struct {
	AtRest       bool   `json:"at_rest"`
	Algorithm    string `json:"algorithm,omitempty"` // AES-256-GCM ...
	KeyType      string `json:"key_type"`            // none | provider_managed | customer_managed | hsm
	KeyLocation  string `json:"key_location,omitempty"`
	KeyCustodian string `json:"key_custodian,omitempty"`
}

type AccessConfig struct {
	PublicRead         bool `json:"public_read"`
	PublicWrite        bool `json:"public_write"`
	WildcardPrincipals int  `json:"wildcard_principals"` // IAM statements with "*" principal/action
	AdminPrincipals    int  `json:"admin_principals"`
	MFADelete          bool `json:"mfa_delete"`
}

type TransitConfig struct {
	TLSEnforced bool   `json:"tls_enforced"`
	MinTLS      string `json:"min_tls"`
}

type ProtectionConfig struct {
	AuditLog           bool `json:"audit_log"`
	AccessLog          bool `json:"access_log"`
	Versioning         bool `json:"versioning"`
	DeletionProtection bool `json:"deletion_protection"`
	RetentionDays      int  `json:"retention_days"`
}

// StorageAsset is the metadata snapshot of one client cloud storage resource.
type StorageAsset struct {
	AssetID        string           `json:"asset_id"`
	AppID          string           `json:"app_id"`
	Name           string           `json:"name"`
	Kind           string           `json:"kind"` // object_bucket | database | block_volume | file_share | backup_vault | snapshot | cache
	Provider       string           `json:"provider"`
	Region         string           `json:"region"`
	ReplicaRegions []string         `json:"replica_regions"` // provider:region
	BackupRegions  []string         `json:"backup_regions"`
	ComputeRegion  string           `json:"compute_region"` // where the attached compute runs
	MemoryRegion   string           `json:"memory_region"`  // where caches / in-memory copies live
	DataClass      string           `json:"data_class"`
	DatasetTag     string           `json:"dataset_tag"`
	SizeGB         float64          `json:"size_gb"`
	Encryption     EncryptionConfig `json:"encryption"`
	Access         AccessConfig     `json:"access"`
	Transit        TransitConfig    `json:"transit"`
	Protection     ProtectionConfig `json:"protection"`
	Source         string           `json:"source"` // simulated | connector:<name>
	UpdatedAt      time.Time        `json:"updated_at"`
	LastAuditID    string           `json:"last_audit_id,omitempty"`
}

// CheckResult is one security/sovereignty check run against a storage asset.
type CheckResult struct {
	CheckID     string            `json:"check_id"`
	Category    string            `json:"category"` // RESIDENCY | KEY_CUSTODY | PUBLIC_ACCESS | TRANSIT | LOGGING
	Title       string            `json:"title"`
	Status      string            `json:"status"` // pass | fail | warn
	Severity    Severity          `json:"severity"`
	Detail      string            `json:"detail"`
	Evidence    map[string]string `json:"evidence,omitempty"`
	Remediation string            `json:"remediation,omitempty"`
}

// StorageAssetAudit is the verdict for one asset at one scan.
type StorageAssetAudit struct {
	AuditID      string        `json:"audit_id"`
	AssetID      string        `json:"asset_id"`
	AppID        string        `json:"app_id"`
	ScannedAt    time.Time     `json:"scanned_at"`
	ScanRunID    string        `json:"scan_run_id"`
	Verdict      string        `json:"verdict"` // SECURE | INSECURE
	Severity     Severity      `json:"severity"`
	PostureScore int           `json:"posture_score"`
	Checks       []CheckResult `json:"checks"`
	Failed       int           `json:"failed"`
	Warnings     int           `json:"warnings"`
}

// ---------------------------------------------------------------- flags

type TimelineEntry struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"` // OPENED, RECURRED, ACKNOWLEDGED, RESOLVED, AUTO_RESOLVED, REOPENED, SUPPRESSED, NOTE
	Actor  string    `json:"actor"`
	Note   string    `json:"note,omitempty"`
	Score  float64   `json:"score,omitempty"` // degree of sovereignty at that moment
}

// FlagHistoryRecord is one flag tracked over its whole life: what, where, why,
// when, how often, and how it ended. Repeated hits of the same rule on the same
// subject are merged by fingerprint so recurrence is visible.
type FlagHistoryRecord struct {
	FlagID         string            `json:"flag_id"`
	AppID          string            `json:"app_id"`
	Fingerprint    string            `json:"fingerprint"`
	RuleID         string            `json:"rule_id"`
	Category       string            `json:"category"`
	Severity       Severity          `json:"severity"`
	Title          string            `json:"title"`
	SubjectType    string            `json:"subject_type"` // transmission | storage | quota
	SubjectID      string            `json:"subject_id"`   // route key / asset id / counter
	SubjectLabel   string            `json:"subject_label"`
	Where          string            `json:"where"`
	RootCause      string            `json:"root_cause"`
	Remediation    string            `json:"remediation"`
	Evidence       map[string]string `json:"evidence"`
	Status         string            `json:"status"` // OPEN | ACKNOWLEDGED | RESOLVED | SUPPRESSED
	FirstSeen      time.Time         `json:"first_seen"`
	LastSeen       time.Time         `json:"last_seen"`
	Occurrences    int               `json:"occurrences"`
	BytesInvolved  int64             `json:"bytes_involved"`
	LastEventID    string            `json:"last_event_id,omitempty"`
	ResolvedAt     *time.Time        `json:"resolved_at,omitempty"`
	ResolvedBy     string            `json:"resolved_by,omitempty"`
	ResolutionNote string            `json:"resolution_note,omitempty"`
	ScoreAtOpen    float64           `json:"score_at_open"`
	ScoreAtResolve *float64          `json:"score_at_resolve,omitempty"`
	Reopened       int               `json:"reopened"`
	Timeline       []TimelineEntry   `json:"timeline"`
}

// ---------------------------------------------------------------- assessment

type SubScore struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Weight  float64 `json:"weight"` // share of 100
	Score   float64 `json:"score"`  // 0..100
	Points  float64 `json:"points"` // weight * score / 100
	Summary string  `json:"summary"`
}

// ReasonCode explains one concrete deduction from the score.
type ReasonCode struct {
	Code      string  `json:"code"`
	SubScore  string  `json:"subscore"`
	Points    float64 `json:"points"` // negative = deduction
	Detail    string  `json:"detail"`
	Reference string  `json:"reference,omitempty"` // asset id, flag id, route
}

// SovereigntyAssessment is the Degree of Sovereignty for an app at a moment.
type SovereigntyAssessment struct {
	AssessmentID string         `json:"assessment_id"`
	AppID        string         `json:"app_id"`
	ComputedAt   time.Time      `json:"computed_at"`
	WindowDays   int            `json:"window_days"`
	Score        float64        `json:"score"`
	RawScore     float64        `json:"raw_score"` // before penalties and caps
	Tier         string         `json:"tier"`      // S1..S5
	TierLabel    string         `json:"tier_label"`
	SubScores    []SubScore     `json:"subscores"`
	Reasons      []ReasonCode   `json:"reasons"`
	Caps         []string       `json:"caps"`
	Stats        map[string]int `json:"stats"`
}

// ---------------------------------------------------------------- audit trail

// AuditEntry is one tamper-evident record. Hash = SHA-256(prev_hash|seq|at|app|actor|action|detail).
type AuditEntry struct {
	Seq      int64     `json:"seq"`
	At       time.Time `json:"at"`
	AppID    string    `json:"app_id"`
	Actor    string    `json:"actor"`
	Action   string    `json:"action"`
	Detail   string    `json:"detail"`
	PrevHash string    `json:"prev_hash"`
	Hash     string    `json:"hash"`
}
