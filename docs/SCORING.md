# Degree of Sovereignty

Implemented in `backend/internal/engine/scoring.go`. It is recomputed after every ingest, scan, triage and policy change, and stored as a daily `SovereigntyAssessment` for trends. The window is the last 7 days of transmissions.

```
raw   = Σ weightᵢ × subscoreᵢ / 100
score = max(0, raw − penalties), then caps
```

## Sub-scores

Sensitive data counts **3×**, internal data **2×** and public data **1×** in every weighted average below. "Sensitive" means listed in `policy.sensitive_classes`.

| Sub-score | Weight | How it is computed |
|---|---|---|
| Data residency | **30** | Per asset: primary in jurisdiction 40, replicas 20 (pro rata), backups 20 (pro rata), compute 10, cache/memory 10. Class-weighted mean over assets. |
| Transmission integrity | **25** | Per flow in the window (ATAG rules included): 100 − penalty of its worst hit (CRITICAL 100, HIGH 60, MEDIUM 30, LOW 10). Class-weighted mean. |
| Encryption & key custody | **20** | 70% asset key score (HSM 100, customer-managed 90, provider-managed 60 or 50 when policy requires in-jurisdiction KMS/HSM, key abroad 20, unencrypted 0) + 30% share of bytes encrypted in transit. |
| Access exposure | **15** | Per asset from 100: public write −100, public read −70 (−10 for PUBLIC data), wildcard grants −25 each (max −50), more than 5 admins −15, TLS not enforced −20 or below policy minimum −10. |
| Observability & tagging | **10** | 50% audit-log/versioning coverage of assets + 50% share of assets and flows carrying a registered ATAG. |

## Penalties for unresolved flags

- Open CRITICAL flags: **−3 each**, max −15.
- Open HIGH flags: **−1 each**, max −5.

Resolving flags therefore raises the score even before the underlying sub-score moves. It rewards triage.

## Caps

| Condition | Cap |
|---|---|
| A CRITICAL jurisdiction/residency flag (or an ATAG jurisdiction flag, `TX-ATG-001` / `ST-ATG-001`) is open | 74 (top of S3) |
| A store holding sensitive data allows public write | 54 (top of S4) |

The caps mean an app cannot look "substantially sovereign" while data is known to be abroad or open to the internet.

## Tiers

| Tier | Score | Label |
|---|---|---|
| S1 | ≥ 90 | Fully Sovereign |
| S2 | ≥ 75 | Substantially Sovereign |
| S3 | ≥ 55 | Partially Sovereign |
| S4 | ≥ 35 | Limited Sovereignty |
| S5 | < 35 | Non-Sovereign |

## Reason codes

Every lost point is attributed to a reason that names the asset, route or flag responsible. They are shown under **Why?** on the Overview page.

| Code | Sub-score |
|---|---|
| `RES-OUT-OF-JURISDICTION` | residency |
| `TX-FLAGGED-ROUTE` | transmission |
| `KEY-CUSTODY`, `TX-PLAINTEXT-BYTES` | key custody |
| `ACCESS-EXPOSURE` | access |
| `LOGGING-GAPS`, `TAG-COVERAGE` | observability |
| `OPEN-CRITICAL-FLAGS`, `OPEN-HIGH-FLAGS` | penalty |
| `CAP-CRITICAL-RESIDENCY`, `CAP-PUBLIC-WRITE` | cap |

Note: while a cap is active, new violations may not lower the displayed score (it stays at the cap) even though the raw score and sub-scores do drop. The Scenario lab shows this, for example "74.0 → 74.0" on an app already capped at 74.
