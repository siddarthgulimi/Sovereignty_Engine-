# Data models

Go definitions are in `backend/internal/model/model.go`, and the TypeScript mirror is in `frontend/src/types.ts`. All JSON uses snake_case and RFC 3339 UTC timestamps.

## 1. AppWorkspaceCredential

A credential that can act in exactly one app workspace: a user grant or an API key.

| Field | Type | Notes |
|---|---|---|
| credential_id | string | |
| app_id | string | the only workspace this credential can touch |
| kind | `user_login` \| `ingest_key` \| `read_key` | |
| principal | string | username or key label |
| role | `team_admin` \| `app_owner` \| `analyst` \| `viewer` | |
| scopes | string[] | read, triage, scan, simulate, configure, keys, quota, admin, ingest |
| key_prefix | string | first characters of the key, for display |
| secret_hash | string | SHA-256 of the key (never returned by the API) |
| created_at / created_by / last_used_at | | |
| revoked / revoked_at | bool / time | |

## 2. UsageQuota

| Field | Type | Notes |
|---|---|---|
| plan | string | Sandbox, Pilot, Starter, Standard, Enterprise |
| mode | `hard` \| `soft` | hard rejects with 429, soft records overage |
| limits | QuotaLimits | events_per_day, events_per_month, flow_evaluations_per_month, scan_runs_per_day, max_monitored_assets, rate_per_minute (0 = unlimited) |
| usage | QuotaUsage | day_key, month_key, events_today, events_month, flow_evals_month, scan_runs_today, monitored_assets, rejected_total, overage_total |
| warnings_fired | map | `"events_month:2026-12:80": true`, so each threshold fires once per window |
| events | QuotaEvent[] | warning_80, warning_95, exhausted (100%), rejected, overage, limit_changed |

## 3. SovereigntyPolicy

| Field | Example |
|---|---|
| jurisdiction_name | `India` |
| allowed_countries | `["IN"]` |
| allowed_states | `["Andhra Pradesh","Telangana"]` (optional) |
| allowed_providers | `["aws","meghraj"]` |
| allowed_regions | `["aws:ap-south-1"]` (optional) |
| approved_processors | `["mail.sendpost.in"]` |
| key_custody | `any` \| `provider_managed` \| `in_jurisdiction_kms` \| `hsm` |
| min_tls | `1.2` |
| required_tags | `["residency"]` |
| sensitive_classes | `["PII","PHI","FINANCIAL","GOV_SECRET"]` |
| compliance_profile | `["DPDP-2023"]` |
| enforcement | `monitor` \| `enforce` |
| volume_anomaly_factor / volume_anomaly_min_mb / untagged_high_volume_mb | `4` / `512` / `1024` (defaults) |

## ATAG (DatasetTag)

The Application & Dataset Sovereignty Tag carried by stores (`dataset_tag`) and transfers (`dataset_tag`, or inherited through `source_asset`).

| Field | Type | Notes |
|---|---|---|
| atag_id | string | stable id, `atag_` + 8 hex |
| app_id | string | owning workspace |
| tag | string | short key, e.g. `citizen-kyc` |
| dataset_name / workload_name | string | human name; producing or processing workload |
| data_class | string | PII, PHI, FINANCIAL, GOV_SECRET, BIOMETRIC, INTERNAL, PUBLIC |
| origin_jurisdiction | string | `IN` or `IN:Maharashtra` |
| allowed_jurisdictions | string[] | where copies may live or travel; default = policy countries |
| allowed_clouds | string[] | `aws` or `aws:ap-south-1`; empty = any approved provider |
| requires_encryption_in_transit | bool | always true for sensitive classes |
| requires_sovereign_kms | bool | customer-managed or HSM key inside the allowed jurisdictions |
| residency | string | legacy single-country label, kept in sync with the origin |
| owner, description, labels | | extra sovereignty labels such as `retention=7y` |
| created_at / updated_at | time | |

## 4. StorageAssetAudit

The result of auditing one `StorageAsset` (placement of primary, replicas, backups, compute and cache; encryption; access; transit; protection).

| Field | Type | Notes |
|---|---|---|
| audit_id, asset_id, app_id, scan_run_id | string | |
| scanned_at | time | |
| verdict | `SECURE` \| `INSECURE` | INSECURE if any HIGH/CRITICAL check fails |
| severity | Severity | worst failed or warned check |
| posture_score | int 0–100 | 100 − CRIT 40 / HIGH 20 / MED 8 / LOW 3 per finding |
| checks | CheckResult[] | check_id, category, title, status (pass/fail/warn), severity, detail, evidence, remediation |
| failed / warnings | int | |

## 5. TransmissionFlagEvent

| Field | Type | Notes |
|---|---|---|
| event | TransmissionEvent | event_id, timestamp, kind, source/destination (provider, region, endpoint, resolved country, state, city), protocol, port, encrypted, tls_version, cipher, bytes, packets, dataset_tag (ATAG), data_class, source_asset, atag_inherited, path (hops), reporter, simulated |
| verdict | `COMPLIANT` \| `FLAGGED` \| `BLOCKED` | |
| max_severity | Severity | |
| hits | RuleHit[] | rule_id, category, severity, title, reason, evidence, remediation |
| trace | TraceStep[] | step-by-step evaluation log |
| flag_ids | string[] | flags this event opened or updated |
| evaluated_at | time | |
| over_quota | bool | accepted in soft mode beyond the limit |

## 6. FlagHistoryRecord

| Field | Type | Notes |
|---|---|---|
| flag_id, app_id | string | |
| fingerprint | string | `app|rule|subject`; recurrences merge here |
| rule_id, category, severity, title | | what |
| subject_type / subject_id / subject_label / where | | where (route, asset or quota counter) |
| root_cause / evidence / remediation | | why and how to fix |
| status | `OPEN` \| `ACKNOWLEDGED` \| `RESOLVED` \| `SUPPRESSED` | |
| first_seen / last_seen / occurrences / bytes_involved | | when and how often |
| resolved_at / resolved_by / resolution_note | | |
| score_at_open / score_at_resolve | float | before and after |
| reopened | int | regressions |
| timeline | TimelineEntry[] | OPENED, RECURRED, ACKNOWLEDGED, RESOLVED, AUTO_RESOLVED, REOPENED, SUPPRESSED, NOTE, each with actor, note and score |

## 7. SovereigntyAssessment

| Field | Type | Notes |
|---|---|---|
| assessment_id, app_id, computed_at, window_days | | |
| score | float 0–100 | after penalties and caps |
| raw_score | float | weighted sub-scores only |
| tier / tier_label | `S1`…`S5` | |
| subscores | SubScore[] | key, label, weight, score, points, summary |
| reasons | ReasonCode[] | code, sub_score, points (negative), detail, reference |
| caps | string[] | active caps |
| stats | map | flows_window, flows_flagged, open_flags, open_critical, open_high, assets, assets_secure, assets_insecure |

## Example: one evaluated transfer (abridged)

```json
{
  "verdict": "FLAGGED",
  "max_severity": "CRITICAL",
  "event": {
    "kind": "replication",
    "source": {"provider": "aws", "region": "ap-south-1", "country": "IN"},
    "destination": {"provider": "aws", "region": "us-east-1", "country": "US"},
    "protocol": "HTTPS", "port": 443, "encrypted": true, "tls_version": "1.3",
    "bytes": 52428800, "dataset_tag": "citizen-kyc", "data_class": "PII"
  },
  "hits": [{
    "rule_id": "TX-JUR-001", "category": "JURISDICTION", "severity": "CRITICAL",
    "title": "Data left the approved jurisdiction",
    "reason": "Destination AWS US East (N. Virginia) is in United States, outside the approved jurisdiction India (IN).",
    "evidence": {"allowed_countries": "IN", "destination_country": "US", "data_class": "PII"}
  }]
}
```
