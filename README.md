# Sovereignty Engine Suite 3.0

Data-sovereignty monitoring for cloud applications. Each application gets its own credentialed workspace, a metered usage quota and an embedded **Sovereignty Engine** that:

- tracks **ATAGs** (Application & Dataset Sovereignty Tags): each dataset or workload declares its data class, origin, allowed jurisdictions (country or state), allowed clouds, and whether it needs transit encryption and sovereign key custody; every scan and transfer is checked against it, and untagged flows can inherit the ATAG of the store they came from,
- flags cross-cloud and cross-border **transmissions** (jurisdiction, unapproved cloud or processor, plaintext or weak TLS, untagged data, foreign routing, volume spikes),
- audits **storage** and returns a SECURE / INSECURE verdict with CRITICAL / HIGH / MEDIUM / LOW findings (residency of primaries, replicas, backups, compute and caches; encryption and key custody; public access and IAM; TLS enforcement; logging and versioning),
- computes a **Degree of Sovereignty** score from 0 to 100 with a tier (S1–S5), five sub-scores and reason codes that explain every lost point,
- keeps a **flag history** with root cause, recurrence, triage, regressions and the score before and after each fix.

Everything runs locally in one small program. No cloud account, database, Docker or internet connection is needed.

---

**Full step-by-step instructions: [docs/INSTALL.md](docs/INSTALL.md).**

## 1. Install on Windows

**Option A, setup wizard (recommended):** double-click **`SovereigntyEngineSetup.exe`**. It installs to Program Files, adds Start menu shortcuts (app, open data folder, reset demo data, guide, uninstall) and an entry in Settings → Apps. Start **Sovereignty Engine Suite** from the Start menu.

**Option B, portable:**

1. Unzip the folder anywhere, for example `Documents\SovereigntyEngine`.
2. Double-click **`SovereigntyEngine.exe`**, or **`start.bat`**. Add `-portable` to keep data next to the program.
   - Use `SovereigntyEngine-arm64.exe` only on ARM Windows laptops (Snapdragon). Intel and AMD machines, including the ROG Zephyrus G14, use the normal exe.
3. A console window opens and your browser goes to **http://127.0.0.1:8790**. Keep the console window open while you use the app; close it or press Ctrl+C to stop.
4. Sign in with a demo account (also listed on the sign-in page):

| User | Password | Access |
|---|---|---|
| `admin` | `Sovereign@2026` | Team admin: every workspace, plus the admin page |
| `citizen.owner` | `Citizen@2026` | App owner of CitizenPortal-Prod |
| `health.analyst` | `Health@2026` | Analyst on HealthRecords-AP, viewer on CitizenPortal |
| `ledger.viewer` | `Ledger@2026` | Read-only on FinLedger-EU |
| `sandbox.dev` | `Sandbox@2026` | Owner of Analytics-Sandbox (quota already exhausted) |

Change the admin password from the user menu (top right) before you show the app to anyone else.

**Windows SmartScreen.** The exe is not code-signed, so Windows may show "Windows protected your PC". Click **More info → Run anyway**. If the Windows Firewall asks, you can choose **Cancel**: the app listens only on `127.0.0.1`, so it is never reachable from the network.

**Where data is kept.** `%LOCALAPPDATA%\SovereigntyEngineSuite\` (state file, `logs\`, `backups\`), per Windows user. It is saved every few seconds and on exit. Start with `-reset-demo` (Start menu → Reset demo data) to back it up and get a fresh demo workspace.

### Command-line options

```
SovereigntyEngine.exe [-port 8790] [-listen 127.0.0.1] [-data <folder>] [-portable] [-no-browser] [-reset-demo] [-open-data] [-version]
```

If port 8790 is busy the app picks a free port and prints the address. Starting it a second time opens the running copy instead of starting another.

---

## 2. A 10-minute tour

| Page | What to try |
|---|---|
| **Sign-in & workspace selector** | Sign in as `admin` and pick *CitizenPortal-Prod*. Each user only sees the workspaces they are granted. |
| **ATAG manager** | Every ATAG with its allowed jurisdictions and clouds, where its data lives and travelled (each copy and destination marked allowed or not), the stores carrying it and its open violations. Create or edit an ATAG and its stores are rescanned at once. |
| **Overview** | Score gauge, tier, the five sub-scores, caps and the biggest deductions. Click **Why?** for every reason code. |
| **Cross-cloud transmissions** | Filter flagged or blocked transfers and open one to see source → destination, packet details, every rule that fired and the step-by-step evaluation trace. **Test a transfer** evaluates a hypothetical transfer without storing it or using quota. |
| **Storage inspector** | SECURE / INSECURE per store and where each copy physically lives. Open `legacy-exports` or `cgrp-session-cache`, then **Fix** a check or **Apply all fixes**: flags auto-resolve and the score moves. |
| **Flag history & analysis** | Trends by day and severity, categories, mean time to resolve, recurring rules and the most affected routes or stores. Open a flag for what / where / why / when, its timeline and triage. |
| **Scenario lab** | One-click scenarios (ATAG jurisdiction breach, ATAG inheritance, replica outside the ATAG, data abroad, unapproved cloud, third-party upload, plaintext FTP, TLS downgrade, untagged bulk data, foreign routing, volume spike, public bucket and more) and a live telemetry feed. Each result shows what fired and the score before and after. |
| **App specs, keys & quotas** | Edit the app spec, the sovereignty policy (countries, states, providers, regions, processors, key custody, minimum TLS, sensitive classes), API keys and quotas. |
| **Audit trail** | Every login, change, quota event and flag, hash-chained. **Verify chain** detects tampering. |
| **Sovereign team admin** | Score, flags and quota for every app on one screen, plus user and grant management. |

**Trigger a quota warning.** Open *Analytics-Sandbox* (already at 100%, hard mode, so new events are rejected with HTTP 429). On *CitizenPortal-Prod*, start the live feed in the Scenario lab and watch the quota bar cross 80% and 95%. Each threshold writes a quota event, an audit entry and a `QTA-080/095/100` flag.

---

## 3. Send real telemetry

Create an **ingest key** under *App specs → Credentials & keys*, then post one transfer or an array of up to 1,000:

```powershell
curl.exe -X POST http://127.0.0.1:8790/api/v1/ingest/transmissions `
  -H "X-API-Key: sk_ing_..." -H "Content-Type: application/json" `
  -d '{\"kind\":\"replication\",\"source\":{\"provider\":\"aws\",\"region\":\"ap-south-1\"},\"destination\":{\"provider\":\"aws\",\"region\":\"us-east-1\"},\"protocol\":\"HTTPS\",\"port\":443,\"encrypted\":true,\"tls_version\":\"1.3\",\"bytes\":52428800,\"dataset_tag\":\"citizen-kyc\"}'
```

Send `"source_asset":"<store id or name>"` instead of `dataset_tag` and the flow inherits that store's ATAG. The response contains the verdict, every rule hit and the flags opened. Storage inventory can be pushed with `PUT /api/v1/storage`. See [docs/API.md](docs/API.md).

---

## 4. Build from source

Requirements: **Go 1.24+** and **Node.js 18+**.

```powershell
# Windows
powershell -ExecutionPolicy Bypass -File scripts\build.ps1   # builds the UI, runs tests, writes SovereigntyEngine.exe
```
```bash
# macOS / Linux (also cross-compiles the Windows exes)
./scripts/build.sh
```

Manual steps:

```bash
cd frontend && npm ci && npm run build      # writes backend/internal/webui/dist
cd ../backend && go test ./... && go build -o sovereignty-engine .
```

For UI development, run the backend (`go run . -no-browser`) and `npm run dev` in `frontend/`. Vite proxies `/api` to port 8790.

---

## 5. Project layout

```
backend/
  main.go                     entry point: flags, browser launch, graceful save
  internal/model/             data models (the 7 core records and their parts)
  internal/engine/            pure rule engine: transmission rules, storage auditor, scoring, catalog
  internal/store/             state, auth, quotas, flags, scans, simulator, demo seed, audit chain
  internal/api/               REST API, sessions, CSRF, API keys, security headers
  internal/webui/             embedded production UI
  tools/rulesdoc/             regenerates docs/RULES.md
frontend/src/                 React + TypeScript + Tailwind UI (pages/, components/)
docs/                         INSTALL, ARCHITECTURE, SCHEMAS, SCORING, RULES, API
installer/                    SovereigntyEngineSetup.nsi (NSIS) and .iss (Inno Setup), icon, licence text
SovereigntyEngineSetup.exe    Windows installer (built from installer/)
scripts/                      build.ps1, build.sh, optional icon stamping
SovereigntyEngine.exe         ready-to-run Windows build (x64); -arm64.exe for ARM laptops
start.bat                     launcher (picks the right exe)
```

## 6. Extend it

- **Change ATAG checks:** `engine/atag.go` (matching helpers) and the ATAG blocks in `engine/transmission.go` and `engine/storage.go`; the tracker is `store/atag.go`.
- **Rebuild the installer:** `makensis installer/SovereigntyEngineSetup.nsi` (or Inno Setup with the `.iss`).
- **Add a rule:** implement it in `engine/transmission.go` or `engine/storage.go`, add it to `engine/rules.go`, add a test in `engine/engine_test.go`, then run `go run ./tools/rulesdoc > ../docs/RULES.md`.
- **Add a cloud, region or processor:** edit `engine/catalog.go`.
- **Change score weights, tiers or caps:** `engine/scoring.go` (documented in [docs/SCORING.md](docs/SCORING.md)).
- **Add a quota plan:** `DefaultQuota` in `store/apps.go`.
- **Add a scenario:** `Scenarios` in `store/sim.go`.
- **Connect real clouds:** write a small collector that reads VPC flow logs, CloudTrail, Azure NSG flow logs or GCP VPC logs and posts them to `/api/v1/ingest/transmissions`, and pushes bucket and database configuration to `PUT /api/v1/storage`.

## 7. Security notes

- Passwords are hashed with PBKDF2-SHA256 (120,000 iterations). API keys are stored only as SHA-256 hashes and shown once.
- Sessions use HttpOnly, SameSite=Strict cookies with a CSRF token on every write. They expire after 12 hours idle. Five failed sign-ins lock an account for five minutes.
- Every query is scoped to the caller's workspace, so one app's team cannot read another app's data.
- The audit trail is a SHA-256 hash chain.
- The server binds to `127.0.0.1` by default. Before exposing it with `-listen 0.0.0.0`, put it behind HTTPS and change every demo password.

The demo data (apps, providers, third-party hosts and users) is fictional.

© 2026 Panacea Vista Solutions
