# Architecture

```
 Browser (React SPA, HashRouter)                       Telemetry collectors / CI / scripts
   │  cookie session + X-CSRF-Token                          │  X-API-Key (ingest | read)
   ▼                                                         ▼
┌──────────────────────────── SovereigntyEngine (one Go binary) ─────────────────────────────┐
│ internal/api      routing · auth middleware (scope check) · CSRF · security headers · SPA │
│        │                                                                                  │
│        ▼                                                                                  │
│ internal/store    the only stateful layer, one RWMutex                                    │
│   auth.go     users, PBKDF2, sessions, lockout, per-app grants, API keys                  │
│   quota.go    metering: day/month windows, token bucket, 80/95/100% events, hard/soft     │
│   ops.go      ingest → engine → flags → recompute;  scans;  remediation                   │
│   flags.go    fingerprinted flag lifecycle, timeline, analytics, MTTR                     │
│   apps.go     workspaces, policy, ATAGs, plans, overviews                                 │
│   atag.go     ATAG tracker: where each tagged dataset lives and travelled, violations     │
│   audit.go    SHA-256 hash-chained audit trail                                            │
│   sim.go      scenarios + live feed (uses the same ingest path as real telemetry)         │
│   seed.go     4 demo apps, 60 days of history                                             │
│        │ calls (pure functions, no I/O)                                                   │
│        ▼                                                                                  │
│ internal/engine   EvaluateTransmission · AuditStorage · RemediateAsset · Assess · catalog │
│ internal/model    shared data types                                                       │
│ internal/webui    embedded UI build (go:embed)                                            │
└──────────────────────────────────────┬─────────────────────────────────────────────────────┘
                                       ▼
                %LOCALAPPDATA%\SovereigntyEngineSuite\sovereignty-state.json  (+ logs\, backups\)
                (atomic write-and-rename, autosave every 3 s and on exit)
```

## Request flow: one transmission

1. A collector posts the event with an ingest key, or the UI or scenario lab sends it with a session.
2. **API:** authenticates, checks the `ingest` scope and resolves the workspace (`app_id` always comes from the credential, never from the request body).
3. **Quota:** `consumeLocked` rolls the day and month windows, applies the per-minute token bucket and increments `events_*` and `flow_evals_*`. Crossing 80/95/100% writes a `QuotaEvent`, an audit entry and a `QTA-*` flag. In hard mode, an exhausted counter rejects the request with **429 + Retry-After**. In soft mode, the event is accepted and recorded as overage.
4. **ATAG propagation:** if the event has no `dataset_tag` but names a `source_asset`, it inherits that store's ATAG (and its location as the source).
5. **Engine:** `EvaluateTransmission(policy, atags, event, routeHistory)` resolves both endpoints (provider, region, country, state), runs every rule and returns `RuleHit`s plus a human-readable trace. The verdict is `COMPLIANT`, `FLAGGED`, or `BLOCKED` (enforce mode with HIGH+).
6. **Flags:** every hit becomes or updates a `FlagHistoryRecord` keyed by `fingerprint = app|rule|subject`. A repeat increments `occurrences`. A hit on a resolved flag reopens it as a regression.
7. **Score:** `Assess` recomputes the `SovereigntyAssessment` (debounced), and the score snapshot is written onto flag timelines.
8. **Audit:** the action is appended to the hash chain.

## ATAG (Application & Dataset Sovereignty Tagging)

An ATAG is a `DatasetTag` record with: `atag_id`, `app_id`, `tag`, `dataset_name`, `workload_name`, `data_class`, `origin_jurisdiction`, `allowed_jurisdictions` (`"IN"` or `"IN:Telangana"`), `allowed_clouds` (`"aws"` or `"aws:ap-south-1"`), `requires_encryption_in_transit`, `requires_sovereign_kms`, owner, labels. `engine.NormalizeATAG` fills defaults (allowed jurisdictions default to the app policy's countries; sensitive classes always require transit encryption).

| Where | Check |
|---|---|
| Transfer | `TX-ATG-001` destination outside the ATAG jurisdictions · `TX-ATG-002` cloud not in the ATAG · `TX-ATG-003` plaintext when the ATAG requires encryption · `TX-ATG-004` hop outside the ATAG jurisdictions · `TX-TAG-001/002/003` missing, unregistered or unlabelled ATAG |
| Storage | `ST-ATG-001` any copy (primary, replica, backup, compute, cache) outside the ATAG jurisdictions · `ST-ATG-002` copy on a cloud the ATAG does not allow · `ST-ATG-003` key not customer-managed/HSM inside the ATAG jurisdictions · `ST-TAG-001` no or unregistered ATAG |

Policy violations (outside the country, unapproved provider) are reported by the policy rules with the ATAG attached as evidence; the ATAG rules catch data that is inside the app policy but outside what its own ATAG allows. Saving an ATAG rescans every store that carries it. `GET /api/v1/atags` returns the tracker.

## Storage scan

`RunScan` audits every asset with `AuditStorage(policy, tags, asset)`. Each audit produces about 20 checks across residency, key custody, public access/IAM, transit and logging, a posture score of 0–100 and a verdict: **INSECURE** if any HIGH or CRITICAL check fails. Failed checks open flags. Checks that pass auto-resolve their open flags (`AUTO_RESOLVED`, with the score after the fix). Scans also run daily from the seeded scheduler and after asset changes.

## Workspace segregation

Every store method takes the `app_id` of the authenticated context. A user is linked to apps through `Grants` (role + scopes per app). An API key belongs to exactly one app. Switching workspace re-checks the grant. The admin overview is the only cross-app view and needs the `admin` scope.

| Role | Scopes |
|---|---|
| team_admin | read, triage, scan, simulate, configure, keys, quota, admin |
| app_owner | read, triage, scan, simulate, configure, keys |
| analyst | read, triage, scan, simulate |
| viewer | read |
| ingest key | ingest, scan |
| read key | read |

## Frontend

React 18, TypeScript and Tailwind (light theme, Inter). Pages are in `src/pages`, shared primitives in `src/components/ui.tsx`, dependency-free SVG charts in `src/components/charts.tsx`, and the typed API client is `src/api.ts` (adds the CSRF header and redirects to sign-in on 401). The production build goes to `backend/internal/webui/dist` and is embedded in the binary, so the exe is the whole application.

## Why one binary and a JSON file

The brief asked for something anyone can run on a Windows desktop with no setup. The store sits behind a narrow interface (`store.Store`), so moving to PostgreSQL or SQLite later only touches `internal/store`. The engine package is pure and has no dependencies, so it can be reused in a collector, a CI gate or a Lambda.

## Installation and data locations

| | Installed (setup wizard) | Portable |
|---|---|---|
| Program | `C:\Program Files\Sovereignty Engine Suite\SovereigntyEngine.exe` | wherever you unzip it |
| Data | `%LOCALAPPDATA%\SovereigntyEngineSuite` | same, or `.\data` with `-portable` |
| Logs | `<data>\logs\sovereignty-engine.log` | same |
| Backups | `<data>\backups\` (written by `-reset-demo`) | same |

The installer (`installer/SovereigntyEngineSetup.nsi`, or the Inno Setup `.iss`) installs the right build (x64 or ARM64), creates Start menu shortcuts and an uninstaller registered in Settings → Apps, and launches the app as the signed-in user, not as administrator. Uninstall stops the engine and asks before deleting user data.
