// Mirrors backend/internal/model (JSON field names).
export type Severity = 'CRITICAL' | 'HIGH' | 'MEDIUM' | 'LOW' | 'NONE'
export type Role = 'team_admin' | 'app_owner' | 'analyst' | 'viewer'

export interface Credential {
  credential_id: string; app_id: string; kind: 'user_login' | 'ingest_key' | 'read_key'; principal: string; role: Role
  scopes: string[]; key_prefix?: string; created_at: string; created_by?: string; last_used_at?: string; revoked: boolean; revoked_at?: string
}
export interface User {
  username: string; display_name: string; team_admin: boolean; grants: Credential[]; created_at: string; last_login?: string
}
export interface Policy {
  jurisdiction_name: string; allowed_countries: string[]; allowed_states: string[]; allowed_providers: string[]; allowed_regions: string[]
  approved_processors: string[]; key_custody: string; min_tls: string; required_tags: string[]; sensitive_classes: string[]
  compliance_profile: string[]; enforcement: 'monitor' | 'alert' | 'enforce'; volume_anomaly_factor: number; volume_anomaly_min_mb: number; untagged_high_volume_mb: number
}
export interface QuotaLimits {
  events_per_day: number; events_per_month: number; scan_runs_per_day: number; flow_evaluations_per_month: number; max_monitored_assets: number; rate_per_minute: number
}
export interface QuotaEvent { at: string; counter: string; kind: string; used: number; limit: number; message: string; principal: string }
export interface QuotaStatus { counter: string; label: string; used: number; limit: number; percent: number; level: 'ok' | 'warn' | 'critical' | 'exhausted'; resets_at?: string }
// ATAG: Application & Dataset Sovereignty Tag
export interface DatasetTag {
  atag_id?: string; app_id?: string; tag: string; dataset_name: string; workload_name: string; data_class: string
  origin_jurisdiction: string; allowed_jurisdictions: string[]; allowed_clouds: string[]
  requires_encryption_in_transit: boolean; requires_sovereign_kms: boolean
  residency: string; owner: string; description: string; labels: Record<string, string>; created_at?: string; updated_at?: string
}
export interface ATAGLocation { kind: string; key: string; label: string; country: string; state: string; asset?: string; count: number; allowed: boolean }
export interface ATAGAsset { asset_id: string; name: string; kind: string; where: string; verdict: string; posture: number; open_atag_flags: number }
export interface ATAGView {
  atag: DatasetTag; status: 'OK' | 'VIOLATED' | 'UNUSED'; assets: ATAGAsset[]; locations: ATAGLocation[]; flows: number; flows_flagged: number
  inherited: number; bytes_moved: number; open_flags: number; open_critical: number; violations: Flag[]; resolved_flags: number; last_seen?: string; rules_open: Record<string, number>
}
export interface ATAGTracker { window_days: number; atags: ATAGView[]; untagged_assets: ATAGAsset[]; untagged_flows: number; unregistered_tags: Record<string, number>; coverage_pct: number }
export interface App {
  app_id: string; app_name: string; description: string; owner: string; team: string; environment: string; app_type: string; color: string
  policy: Policy; quota: { plan: string; mode: string; limits: QuotaLimits; usage: Record<string, number | string> }
  tags: DatasetTag[]; keys: Credential[]; created_at: string; updated_at: string
}
export interface AppRef {
  app_id: string; app_name: string; environment: string; color: string; role: Role; jurisdiction: string; plan: string; quota: QuotaStatus[]; score: number; tier: string
}
export interface Me { user: User; active_app: string; role: Role; csrf: string; apps: AppRef[]; version: string }

export interface Endpoint { provider: string; region?: string; endpoint?: string; country?: string; state?: string; city?: string; label?: string }
export interface Hop { provider?: string; region?: string; asn?: string; country: string; city?: string }
export interface TxEvent {
  event_id: string; app_id: string; timestamp: string; kind: string; source: Endpoint; destination: Endpoint; protocol: string; port: number
  encrypted: boolean; tls_version?: string; cipher?: string; bytes: number; packets: number; dataset_tag?: string; data_class?: string; source_asset?: string; atag_inherited?: boolean; path?: Hop[]; reporter: string; simulated: boolean
}
export interface RuleHit { rule_id: string; category: string; severity: Severity; title: string; reason: string; evidence: Record<string, string>; remediation: string }
export interface TraceStep { check: string; result: 'pass' | 'fail' | 'skip' | 'info'; detail: string }
export interface TxResult { event: TxEvent; verdict: 'COMPLIANT' | 'FLAGGED' | 'BLOCKED'; max_severity: Severity; hits: RuleHit[]; trace?: TraceStep[]; flag_ids: string[]; evaluated_at: string; over_quota?: boolean }

export interface StorageAsset {
  asset_id: string; app_id: string; name: string; kind: string; provider: string; region: string; replica_regions: string[]; backup_regions: string[]
  compute_region: string; memory_region: string; data_class: string; dataset_tag: string; size_gb: number
  encryption: { at_rest: boolean; algorithm?: string; key_type: string; key_location?: string; key_custodian?: string }
  access: { public_read: boolean; public_write: boolean; wildcard_principals: number; admin_principals: number; mfa_delete: boolean }
  transit: { tls_enforced: boolean; min_tls: string }
  protection: { audit_log: boolean; access_log: boolean; versioning: boolean; deletion_protection: boolean; retention_days: number }
  source: string; updated_at: string; last_audit_id?: string
}
export interface CheckResult { check_id: string; category: string; title: string; status: 'pass' | 'fail' | 'warn'; severity: Severity; detail: string; evidence?: Record<string, string>; remediation?: string }
export interface StorageAudit { audit_id: string; asset_id: string; scanned_at: string; scan_run_id: string; verdict: 'SECURE' | 'INSECURE'; severity: Severity; posture_score: number; checks: CheckResult[]; failed: number; warnings: number }
export interface AssetView { asset: StorageAsset; audit?: StorageAudit; open_flags: number }
export interface ScanRun { id: string; at: string; by: string; assets: number; secure: number; insecure: number; flags_opened: number; flags_resolved: number }

export interface TimelineEntry { at: string; action: string; actor: string; note?: string; score?: number }
export interface Flag {
  flag_id: string; app_id: string; fingerprint: string; rule_id: string; category: string; severity: Severity; title: string
  subject_type: 'transmission' | 'storage' | 'quota'; subject_id: string; subject_label: string; where: string; root_cause: string; remediation: string
  evidence: Record<string, string>; status: 'OPEN' | 'ACKNOWLEDGED' | 'RESOLVED' | 'SUPPRESSED'; first_seen: string; last_seen: string; occurrences: number
  bytes_involved: number; last_event_id?: string; resolved_at?: string; resolved_by?: string; resolution_note?: string
  score_at_open: number; score_at_resolve?: number; reopened: number; timeline?: TimelineEntry[]
}
export interface RuleDoc { rule_id: string; area: string; category: string; title: string; condition: string; severity: string }

export interface SubScore { key: string; label: string; weight: number; score: number; points: number; summary: string }
export interface Reason { code: string; subscore: string; points: number; detail: string; reference?: string }
export interface Assessment {
  assessment_id: string; app_id: string; computed_at: string; window_days: number; score: number; raw_score: number; tier: string; tier_label: string
  subscores: SubScore[]; reasons?: Reason[]; caps?: string[]; stats: Record<string, number>
}
export interface Overview {
  app: App; assessment: Assessment; previous_score?: number; quota: QuotaStatus[]; quota_mode: string; quota_plan: string
  flow_days: { day: string; compliant: number; flagged: number; blocked: number; bytes: number }[]
  top_flags: Flag[]; open_by_severity: Record<string, number>; top_routes: { route: string; from: string; to: string; count: number; severity: Severity }[]
  trend: { day: string; score: number }[]; last_scan?: ScanRun; live_feed: boolean
}
export interface Analytics {
  from: string; to: string; days: { day: string; opened: Record<string, number>; occurrences: number; resolved: number; score?: number }[]
  by_category: Record<string, number>; by_severity: Record<string, number>; by_status: Record<string, number>
  top_rules: { rule_id: string; title: string; category: string; severity: Severity; flags: number; occurrences: number; open: number; reopened: number; avg_score_gain: number }[]
  top_subjects: { subject_type: string; subject_id: string; label: string; flags: number; occurrences: number; open: number }[]
  mttr_hours: Record<string, number>; total: number; active: number; resolved: number; reopened: number; occurrences: number; score_start?: number; score_end?: number
}
export interface AuditEntry { seq: number; at: string; app_id: string; actor: string; action: string; detail: string; prev_hash: string; hash: string }
export interface Scenario { id: string; title: string; description: string; area: string; expect: string[] | null }
export interface ScenarioResult {
  scenario: Scenario; sent: number; accepted: number; flagged: number; rules: Record<string, number>; flows?: TxResult[]; notes: string[]
  quota_error?: { counter: string; used: number; limit: number; message: string }; score_before: number; score_after: number
}
export interface Region { provider: string; code: string; name: string; city: string; state: string; country: string }
export interface Catalog { providers: { id: string; name: string; kind: string }[]; regions: Region[]; third_parties: { host: string; company: string; service: string; country: string }[]; countries: Record<string, string> }
