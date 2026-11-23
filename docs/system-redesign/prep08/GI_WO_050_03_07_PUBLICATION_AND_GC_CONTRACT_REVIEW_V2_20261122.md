# Stage 8 Step 8A.2 Non-Author Pre-Code Contract Review V2 (`GI-WO-050.03`..`GI-WO-050.07`)

- **Reviewer Role**: Independent Strictly Read-Only Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Date**: `2026-11-22`
- **Target Contract V2**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_V2_20261122.md` (`29618` bytes, `257` lines, SHA-256 `4a9d8aab8e0b087824192e3196308b46b8e58cdfc643cfdfcb00b08946f37ced`)
- **Preserved V1 Contract (Verified Unmodified)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_20261122.md` (`24741` bytes, `236` lines, SHA-256 `dfe0c957394480831aa88003eaeff8925385ee12f69c89c08e3268920c3c8cfb`)
- **Preserved V1 Review (Verified Unmodified)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_REVIEW_20261122.md` (`11567` bytes, `69` lines, SHA-256 `37431dd575c691cea57f746495ac19b89f38c2fced22e24d2a24792a1ab809e4`)
- **Isolated Base Reference (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `107` status entries untouched)
- **Target Worktree (`$WT8`) Status**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (`EXISTS: NO` at pre-code freeze)
- **Verdict**: **`ACCEPT_GI_WO_050_03_07_CONTRACT_FOR_STAGE8B_IMPLEMENTATION`**

---

## 1. Authoritative Input & Pinned Hash Parity (`15/15` Verified, `0` Mismatches)

All `15` inputs pinned in Section 1 (`4` formal contracts/ledgers + `11` `$WT7` files including `check_migration_cleanup_guards.py` and `document_scope_helpers.go`) matched disk byte-for-byte via `python3 -I` `hashlib.sha256` (`MISMATCH_COUNT: 0`):
- Formal docs (`4/4`): `PUBLICATION_JOB_CONTRACT.md` (`18548`), `LIFECYCLE_AUDIT_CONTRACT.md` (`7622`), `FAILURE_FIXTURES.json` (`477326`), `NEW_TASKS.json` (`124531`).
- `$WT7` files (`11/11`): `models.py` (`18033`), `job_service.py` (`120865`), `chunk_revision_lifecycle.py` (`11199`), `check_migration_cleanup_guards.py` (`50158`), `run_migration_rollback_smoke.py` (`2930`), `jobs.go` (`48167`), `document_registry.go` (`16069`), `handlers.go` (`79687`), `documents_native.go` (`73415`), `document_scope_helpers.go` (`14460`, SHA-256 `1d3987bb625398e875298b6e753c3724ba2a4457ef093a8a75dc34b87796b023`), `admin_jobs_native.go` (`44860`).

---

## 2. Verification of V1 Blocker & Advisory Closures (`4/4` Blockers + `2/2` Advisories Closed)

| V1 ID | Contract V2 Resolution | Verification Notes | Status |
|---|---|---|---|
| `BLOCKER-8A-01` | §1 (`L34`), §2.2 (`L71`), §4.6 item 6 (`L209`), `OV8-05` | Removes non-existent `'binding'` state and non-existent `bound_generation` / `live_binding_ref` columns on `document_upload_stagings`. Adds optional nullable `staging_id VARCHAR(64) NULL` on `publication_manifests` (keeping `document_upload_stagings` untouched) and checks active `admin_job_targets` (`state IN ('pending', 'running')`) + valid `document_upload_stagings` `state IN ('staged', 'bound')` matched by `staging_id` / `staged_rel_path = file_key` (plus `bound_doc_id = manifest.doc_id` for `'bound'`), blocking `F-P05-07` without permanently blocking retired `g0` after `g1` supersedes it. | **CLOSED** |
| `BLOCKER-8A-02` | §4.4 (`L177-L193`), `OV8-02` | Removes unfinished `"— wait:"` prose; orders `commit_publication` strictly per `§P1a` (`admin_users` lock + `is_active`/`auth_version` re-authorization FIRST -> `admin_jobs` -> `admin_job_targets` -> `knowledge_base_documents` -> `(kb_id, doc_id, idempotency_key)` replay check allowing `published`/`retired` matching `(manifest_id, revision_digest)` with `0` writes and rejecting mismatches as `IDEMPOTENCY_CONFLICT`). | **CLOSED** |
| `BLOCKER-8A-03` | §3.3 (`L145-L150`), §4.2 (`L165`), §4.4 (`L185`), §5 (`L221`), `OV8-03`/`OV8-06` | Pins exact cross-runtime `revision_digest`: UTF-8 lowercase `sha256` hex of `"\n".join(f"{chunk_id}:{int(content_revision)}")` over `chunk_revisions WHERE kb_id=:kb_id AND doc_id=:doc_id AND revision_status='current'`, plus empty-set sentinel `""` rejected by `stage_publication_manifest` / `commit_publication` and marked `Stale = true` in Go `GetCurrentPublication`. | **CLOSED** |
| `BLOCKER-8A-04` | §2 (`L42-L48`, `L60-L128`), §4.6 (`L212-L214`), §5 (`L223-L233`), `OV8-01`/`OV8-06` | (1) Mandates ZERO ORM `CheckConstraint`, `server_default=func.now()` for all `TIMESTAMPTZ` defaults in `models.py`, dual `postgresql_where`/`sqlite_where` on partial unique indexes, PG `NOW()` vs SQLite `CURRENT_TIMESTAMP`, and strict child-before-parent drop order (`publication_gc_ledger`, `publication_reader_pins`, `document_publications`, `publication_manifests`) in `migrate_publication_and_gc.py`. (2) `reconcile_manifest_gc` specifies idempotent return on `state == 'purged' AND full_purged == TRUE` (`deleted_calls: 0`, `F-L04-01` 3rd rerun). (3) Go `/api/v1/admin/documents/` specifies `404 NOT_FOUND` (`withRouteOwner`), `405`, `503 ADMIN_STORE_UNAVAILABLE` on nil stores, `guard.allowRequest` first, and `resolveAuthorizedKBForRequest` parity (`401`/`403`/`404`/`409`). | **CLOSED** |
| `ADV-8A-01` | §4.1 (`L157`), `OV8-03` | `write_revisions_on_connection(conn, ...)` runs on caller's locked connection without nested `begin()`, leaves `write_revisions_for_build_graph` intact, and coerces integer `expected_source_version` to `str(expected_source_version)` for `chunk_revisions.source_version` (`VARCHAR(100)`). | **CLOSED** |
| `ADV-8A-02` | §2.5 (`L128`), `OV8-07` | Requires `GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL`, and `engine.dialect.name != "sqlite"` guard on all new engine-building Python test scripts per `check_migration_cleanup_guards.py:804-885`. | **CLOSED** |

---

## 3. Non-Blocking Stage 8B Implementation Notes

1. **`NOTE-8A-V2-01` (Collation-neutral `chunk_id` sorting in `compute_revision_digest`)**: Because PostgreSQL locale collation (`LC_COLLATE`) can order punctuation/case (e.g., `-` vs `_`) differently from byte/code-point sorting in Python (`sorted(..., key=lambda r: r[0])`) and Go (`sort.Slice`), both Python (`publication_service.py`) and Go (`adminstore/publication.go`) MUST sort fetched `(chunk_id, content_revision)` pairs in memory by `chunk_id` ASCII/UTF-8 order (or query `COLLATE "C"` on PG) before hashing, ensuring `0` false `Stale` divergence across locales.
2. **`NOTE-8A-V2-02` (Clean handling of §4.6 & §5 target/auth wording)**: Implement §4.6 item 6 (`L209`) with `admin_job_targets` filter `state IN ('pending', 'running')` (not blocking completed superseded `publication_ref` targets that already transitioned `'succeeded'`) and §5 (`L230`) by running `guard.allowRequest(w, r, "kb:read")` first -> `nil` store `503` -> `resolveAuthorizedKBForRequest` -> tombstone/doc check -> `GetCurrentPublication`. Preserve `check_runtime_config_boundary_unit.py` boundaries if touching `job_service.py` or `job_runtime.py`.

---

## 4. Verdict & Audit Integrity Confirmation

- **Pre-Code Verdict**: **`ACCEPT_GI_WO_050_03_07_CONTRACT_FOR_STAGE8B_IMPLEMENTATION`**
- **Scope Integrity**: Strictly read-only inspection; zero edits to V1/V2 Stage 8 contracts, V1 review, `$WT3..$WT7`, main repo source/roadmap files, `.env`, or containers (`$WT8` does not exist yet; `$WT7=107` entries untouched).
