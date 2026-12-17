# Sovereignty Engine Suite 3.0 – Installation Guide

Version 3.0.0 · Windows 10/11 (x64 or ARM64) · Panacea Vista Solutions

## 1. What you are installing

One program, `SovereigntyEngine.exe`, that contains the Sovereignty Engine, its web interface and a demo workspace. It runs a private web server on your own computer (`http://127.0.0.1:8790`) and opens it in your browser. Nothing is sent to the internet.

New in version 3:

- **ATAG (Application & Dataset Sovereignty Tagging).** Every dataset, store, transfer and workload can carry an ATAG that says its data class, origin, allowed jurisdictions (country or state), allowed clouds, and whether it needs encryption in transit and sovereign key custody. Every scan and transfer is checked against it.
- **Windows installer.** `SovereigntyEngineSetup.exe` installs to Program Files, adds Start menu shortcuts and an uninstaller, and keeps your data in `%LOCALAPPDATA%\SovereigntyEngineSuite`.
- Logs and automatic backups, a single-instance launcher, and a start-to-finish guide on the sign-in page.

| Requirement | Minimum |
|---|---|
| Windows | 10 or 11, 64-bit (x64 or ARM64) |
| Memory | 200 MB free |
| Disk | 20 MB for the program, plus your data (demo ≈ 15 MB) |
| Browser | Edge, Chrome or Firefox (current) |
| Rights | Administrator for the installer only. Portable mode needs none. |
| Network | None. The app listens on 127.0.0.1 only. |

## 2. Install with the setup wizard

1. Copy `SovereigntyEngineSetup.exe` to the computer and double-click it.
2. If Windows shows **"Windows protected your PC"**, click **More info → Run anyway**. The installer is not code-signed yet.
3. Approve the administrator prompt (UAC).
4. Click through **Welcome → Licence → Install location → Components**. Tick **Desktop shortcut** if you want one.
5. On the last page, leave **Start Sovereignty Engine Suite now** ticked and click **Finish**.

| Item | Location |
|---|---|
| Program | `C:\Program Files\Sovereignty Engine Suite\SovereigntyEngine.exe` |
| Start menu | Sovereignty Engine Suite · Open data folder · Reset demo data · Installation guide · Uninstall |
| Your data | `%LOCALAPPDATA%\SovereigntyEngineSuite\sovereignty-state.json` |
| Logs | `%LOCALAPPDATA%\SovereigntyEngineSuite\logs\sovereignty-engine.log` |
| Backups | `%LOCALAPPDATA%\SovereigntyEngineSuite\backups\` (made by Reset demo data) |
| Settings > Apps | "Sovereignty Engine Suite 3.0.0" with an Uninstall button |

Each Windows user gets their own data folder. Installing a newer version keeps your data.

Silent install for IT teams: `SovereigntyEngineSetup.exe /S` (add `/D=C:\Path` as the last argument to change the folder).

## 3. Run without installing (portable mode)

Use this on a machine where you cannot install software.

1. Unzip the project folder anywhere, for example `Documents\SovereigntyEngine`.
2. Double-click `start.bat` (or `SovereigntyEngine.exe`).
3. To keep data next to the program instead of in `%LOCALAPPDATA%`, run `SovereigntyEngine.exe -portable`. Data goes to a `data` folder beside the exe.

Command-line options:

| Option | Effect |
|---|---|
| `-port 8790` | Port to use. If it is busy, a free port is picked and printed. |
| `-listen 127.0.0.1` | Address to bind. Keep the default unless you need other machines to connect. |
| `-data <folder>` | Use a specific data folder. The `SOVEREIGNTY_DATA` environment variable does the same. |
| `-portable` | Keep data in `.\data` next to the program. |
| `-no-browser` | Do not open the browser. |
| `-reset-demo` | Back up the current data, then start again with the demo workspace. |
| `-open-data` | Open the data folder in Explorer and exit. |
| `-version` | Print the version and exit. |

Starting the program a second time does not start a second engine. It opens the running one in your browser.

## 4. First launch and sign-in

1. Start **Sovereignty Engine Suite** from the Start menu. A console window opens; keep it open while you work. Closing it stops the engine (data is saved every 3 seconds and on exit).
2. Your browser opens the sign-in page. If it does not, go to `http://127.0.0.1:8790`.
3. Sign in with a demo account:

| User | Password | Access |
|---|---|---|
| `admin` | `Sovereign@2026` | Team admin: every workspace and the admin page |
| `citizen.owner` | `Citizen@2026` | Owner of CitizenPortal-Prod |
| `health.analyst` | `Health@2026` | Analyst on HealthRecords-AP, viewer on CitizenPortal |
| `ledger.viewer` | `Ledger@2026` | Read-only on FinLedger-EU |
| `sandbox.dev` | `Sandbox@2026` | Owner of Analytics-Sandbox (quota already used up) |

4. Pick an app workspace. Each workspace is isolated: its data, ATAGs, keys, flags and quota are visible only inside it.
5. Change the admin password straight away: user menu (top right) → **Change password**.

The start-to-finish flow shown on the sign-in page:

1. Open an app workspace.
2. Set the policy and ATAGs.
3. Send server-side telemetry (or use the Scenario lab).
4. Review SECURE/INSECURE stores, flagged transfers and the Degree of Sovereignty.
5. Fix, rescan and prove it with the flag history and audit chain.

## 5. Set up your app

To add your own application, choose **Provision app** on the workspace selector (team admin or app owner). Then, inside the workspace:

1. **App specs, keys & quotas → Jurisdiction & policy.** Set allowed countries and states, approved clouds and regions, approved third-party processors, key custody, minimum TLS and sensitive data classes. Choose **Monitor** (flag only) or **Enforce** (mark HIGH/CRITICAL transfers BLOCKED).
2. **ATAG manager → New ATAG.** Create one ATAG per dataset or workload:

| Field | Example |
|---|---|
| Tag key | `citizen-kyc` |
| Dataset / workload | Citizen KYC records / registration-service |
| Data class | PII (sensitive classes count 3× in the score) |
| Origin jurisdiction | `IN:Maharashtra` |
| Allowed jurisdictions | `IN:Maharashtra`, `IN:Delhi` (or just `IN`) |
| Allowed clouds | `aws`, `meghraj` (or exact regions like `aws:ap-south-1`; empty = any approved) |
| Requires encryption in transit | on (always on for sensitive classes) |
| Requires sovereign key custody | on: customer-managed or HSM key inside the allowed jurisdictions |

   Saving an ATAG rescans every store that carries it, so violations appear immediately.
3. **Storage inspector → Register asset** for each store, or push inventory through the API (section 6). Give each store its ATAG.
4. **App specs, keys & quotas → Credentials & keys.** Create an **ingest key** for each collector. The secret is shown once; copy it then.
5. **App specs, keys & quotas → Usage quotas.** Set the plan limits and Hard (reject with HTTP 429) or Soft (accept and record overage). Warnings fire at 80% and 95%.

## 6. Connect server-side telemetry

Collectors on your servers or in your clouds post to the engine with the ingest key. Examples use PowerShell on the same machine.

**A transfer (flow, replication, export) with its ATAG:**

```powershell
$key = "sk_ing_..."   # from Credentials & keys
$flow = @{
  kind = "replication"; protocol = "HTTPS"; port = 443; encrypted = $true; tls_version = "1.3"
  source = @{ provider = "aws"; region = "ap-south-1" }
  destination = @{ provider = "aws"; region = "ap-south-2" }
  bytes = 52428800; dataset_tag = "citizen-kyc"
} | ConvertTo-Json -Depth 4
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8790/api/v1/ingest/transmissions `
  -Headers @{ "X-API-Key" = $key } -ContentType "application/json" -Body $flow
```

**ATAG propagation:** if a collector does not know the tag, send `source_asset` (the store's id or name) instead of `dataset_tag`. The flow inherits that store's ATAG and its source location.

**Storage inventory:** `PUT /api/v1/storage` with the store's provider, region, replica and backup regions, compute and cache regions, `dataset_tag`, encryption, access, transit and protection settings. It is audited immediately.

Each response returns the verdict (COMPLIANT, FLAGGED or BLOCKED), every rule that fired, and the flags opened. Up to 1,000 events can be sent in one array. The full API is in `docs/API.md`.

To reach the engine from other machines, start it with `-listen 0.0.0.0`, allow port 8790 in Windows Firewall for your private network only, put it behind HTTPS, and change every demo password first.

## 7. Verify the installation

Sign in as `admin`, open **CitizenPortal-Prod**, and run these checks. Each should give the result shown.

| # | Check | Where | Expected |
|---|---|---|---|
| 1 | Engine is up | Browse to `http://127.0.0.1:8790/api/v1/health` | `{"status":"ok", …, "version":"3.0.0"}` |
| 2 | ATAGs present | ATAG manager | 4 ATAGs; `citizen-kyc` allows Maharashtra and Delhi only |
| 3 | ATAG jurisdiction | Scenario lab → ATAG → Send an ATAG dataset where its ATAG forbids | `TX-ATG-001` CRITICAL flag; the ATAG shows VIOLATED |
| 4 | ATAG propagation | Scenario lab → Untagged export inherits its ATAG | Transfer shows "inherited from …"; `TX-JUR-001`, no `TX-TAG-001` |
| 5 | Storage ATAG | Scenario lab → Add a replica outside the ATAG | Store turns INSECURE with `ST-ATG-001` |
| 6 | SECURE after fix | Storage inspector → open the store → Apply all fixes | Store turns SECURE; its flags auto-resolve; score rises |
| 7 | Transmission flags | Scenario lab → Plaintext FTP export | `TX-ATG-003` CRITICAL (ATAG requires encryption) |
| 8 | Quotas | Scenario lab → Burst 300 events | Warnings at 80% and 95%; hard mode rejects the rest (HTTP 429) |
| 9 | Flag history | Flag history & analysis | Flags merged with occurrence counts, score before and after |
| 10 | Workspace isolation | Sign in as `ledger.viewer` | Only FinLedger-EU is listed; no edit buttons |
| 11 | Audit chain | Audit trail → Verify chain | Green banner: "all N entries verified" |
| 12 | Persistence | Close the console, start again from the Start menu | Same data, flags and score |

## 8. Update, back up, reset and uninstall

- **Update:** run the new `SovereigntyEngineSetup.exe`. It stops the running engine, replaces the program and keeps your data.
- **Back up:** close the console, then copy `%LOCALAPPDATA%\SovereigntyEngineSuite` (Start menu → Open data folder). Restore by copying it back.
- **Reset demo data:** Start menu → Reset demo data. The current state is first saved to `backups\`.
- **Uninstall:** Settings → Apps → Sovereignty Engine Suite → Uninstall (or Start menu → Uninstall). You are asked whether to delete your data folder; the default keeps it. A silent uninstall (`Uninstall.exe /S`) always keeps it.
- **Data from version 3.0 test builds** in `%APPDATA%\SovereigntyEngineSuite` is moved to the new folder automatically on first start.

## 9. Build the installer from source

You need Go 1.24+, Node.js 18+ and either NSIS 3 or Inno Setup 6.3.

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build.ps1
```

This builds the web interface, runs the tests, builds `SovereigntyEngine.exe` (x64) and `SovereigntyEngine-arm64.exe`, then builds `SovereigntyEngineSetup.exe` with NSIS (`makensis`) if it is installed, or `SovereigntyEngineSetup-inno.exe` with Inno Setup (`ISCC.exe`).

By hand:

```powershell
makensis installer\SovereigntyEngineSetup.nsi
# or
& "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" installer\SovereigntyEngineSetup.iss
```

On Linux or macOS, `./scripts/build.sh` does the same with `makensis` (`apt install nsis` or `brew install makensis`).

## 10. Troubleshooting

| Symptom | Fix |
|---|---|
| "Windows protected your PC" | More info → Run anyway. Signing the exe removes this. |
| Browser does not open | Go to the address printed in the console, usually `http://127.0.0.1:8790`. |
| Port 8790 in use | The engine picks a free port and prints it. Or start it with `-port 8800`. |
| Console closes at once | Run it from Command Prompt to read the error, or open `logs\sovereignty-engine.log`. |
| Signed out after a while | Sessions end after 12 hours idle. Sign in again. |
| "Account locked" | Five wrong passwords lock an account for 5 minutes. |
| HTTP 429 from the API | The app's hard quota is used up. Raise it under Usage quotas or switch to Soft. |
| Data seems missing after reinstall as a different Windows user | Data is per user: look in that user's `%LOCALAPPDATA%\SovereigntyEngineSuite`. |
| Start over | Start menu → Reset demo data (a backup is kept). |

The demo apps, users, cloud endpoints and third-party hosts are fictional. Findings come from the policies and ATAGs you configure and are not legal advice.
