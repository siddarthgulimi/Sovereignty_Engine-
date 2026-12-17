# REST API (v1)

Base URL: `http://127.0.0.1:8790/api/v1`. JSON in, JSON out. Errors return `{"error": "..."}`.

## Authentication

| Caller | How |
|---|---|
| Browser | `POST /auth/login` sets the `sov_session` cookie and returns `csrf_token`. Send `X-CSRF-Token` on every POST, PUT and DELETE. |
| Machine | `X-API-Key: sk_ing_…` (ingest key) or `sk_read_…` (read key), created under *App specs → Credentials & keys*. The key fixes the workspace. |

The workspace is always the one bound to the session (`POST /auth/switch`) or to the key. The required scope for each route is listed below. Missing scope → 403, no session → 401, quota exhausted in hard mode → 429 with `Retry-After`.

## Endpoints

| Method & path | Scope | Purpose |
|---|---|---|
| GET `/health` | none | liveness and version |
| GET `/auth/demo-users` | none | demo accounts for the sign-in page |
| POST `/auth/login` | none | `{username, password, app_id?}` |
| POST `/auth/logout` | session | |
| GET `/auth/me` | read | user, grants, current workspace |
| POST `/auth/switch` | read | `{app_id}` (must be granted) |
| POST `/auth/password` | read | `{current, new}` |
| GET / POST `/apps` | read (POST: team admin or app owner) | list granted apps / provision a new workspace |
| GET `/app` | read | current app with policy, tags and quota |
| PUT `/app/spec` | configure | name, owner, environment, description, color |
| PUT `/app/policy` | configure | SovereigntyPolicy |
| GET `/atags?days=30` | read | ATAG tracker: every ATAG, where its data lives and travelled, open violations, coverage |
| PUT `/atags`, DELETE `/atags/{tag}` | configure | create/update/delete an ATAG (also `/app/tags`); saving rescans its stores |
| POST `/app/keys`, DELETE `/app/keys/{id}` | keys | `{kind: "ingest_key" or "read_key", label}`; the secret is returned once |
| GET `/app/quota` | read | limits, usage, percentages, events |
| PUT `/app/quota` | quota | plan, mode, limits |
| GET `/overview` | read | dashboard bundle |
| GET `/assessment?force=1` | read | current SovereigntyAssessment |
| GET `/assessment/history?days=30` | read | daily scores |
| GET `/transmissions` | read | filters: `verdict`, `severity`, `rule`, `category`, `q`, `from`, `to`, `limit`, `offset` |
| GET `/transmissions/{id}` | read | one TransmissionFlagEvent |
| POST `/ingest/transmissions` | ingest | one event or an array (≤ 1,000), metered; `source_asset` makes a flow inherit that store's ATAG |
| POST `/evaluate` | read | dry run: evaluate without storing or metering |
| GET `/storage`, GET `/storage/{id}` | read | assets with their latest audit |
| GET `/storage/runs` | read | scan history |
| PUT `/storage` | ingest | create or update a StorageAsset (audited immediately) |
| DELETE `/storage/{id}` | configure | |
| POST `/storage/scan` | scan | audit every asset (counts against `scan_runs_per_day`) |
| POST `/storage/{id}/remediate` | scan | `{checks?: [...]}` applies the recommended fixes, then rescans |
| GET `/flags` | read | filters: `status`, `severity`, `category`, `rule`, `subject`, `q`, `from`, `to`, `limit` |
| GET `/flags/analytics` | read | trends, categories, MTTR, recurring rules, hotspots, score change |
| GET `/flags/{id}` | read | flag plus related flags |
| POST `/flags/{id}/status` | triage | `{status: ACKNOWLEDGED, RESOLVED, SUPPRESSED or OPEN, note}` |
| GET `/audit?action=&limit=` | read | workspace audit trail |
| GET `/audit/verify` | read | hash-chain verification |
| GET `/catalog`, GET `/rules` | read | providers, regions, processors; rule catalog |
| GET `/scenarios`, POST `/scenarios/{id}/run` | simulate | scenario lab |
| POST `/simulation/live` | simulate | `{on, seconds}` |
| GET `/export?kind=flags\|transmissions` | read | CSV |
| GET `/admin/overview`, GET/PUT `/admin/users`, GET `/admin/audit` | admin | cross-workspace views and user management |

## Ingest example (PowerShell)

```powershell
$body = @{
  kind = "export"; protocol = "HTTPS"; port = 443; encrypted = $true; tls_version = "1.2"
  source = @{ provider = "aws"; region = "ap-south-1" }
  destination = @{ provider = "external"; endpoint = "api.trackly-analytics.io" }
  bytes = 10485760; dataset_tag = "citizen-kyc"
} | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8790/api/v1/ingest/transmissions `
  -Headers @{ "X-API-Key" = "sk_ing_..." } -ContentType "application/json" -Body $body
```

The engine resolves the country, state and label of each endpoint from the catalog. `provider: "external"` with an `endpoint` host is checked against `approved_processors`. Add `path: [{country:"SG"}]` to report transit hops.

## ATAG example

```powershell
$atag = @{
  tag = "citizen-kyc"; dataset_name = "Citizen KYC records"; workload_name = "registration-service"; data_class = "PII"
  origin_jurisdiction = "IN:Maharashtra"; allowed_jurisdictions = @("IN:Maharashtra", "IN:Delhi"); allowed_clouds = @("aws", "meghraj")
  requires_encryption_in_transit = $true; requires_sovereign_kms = $true; owner = "eGov team"
} | ConvertTo-Json
# $s = the web session from POST /auth/login (-SessionVariable s), $csrf = csrf_token from its response
Invoke-RestMethod -Method Put -Uri http://127.0.0.1:8790/api/v1/atags -WebSession $s -Headers @{ "X-CSRF-Token" = $csrf } -ContentType "application/json" -Body $atag
```
