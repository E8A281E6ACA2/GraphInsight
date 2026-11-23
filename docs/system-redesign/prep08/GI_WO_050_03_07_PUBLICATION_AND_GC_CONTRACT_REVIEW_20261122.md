# Stage 8 Step 8A.2 Non-Author Pre-Code Contract Review (`GI-WO-050.03`..`GI-WO-050.07`)

- **Reviewer Role**: Independent Strictly Read-Only Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Date**: `2026-11-22`
- **Target Contract**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_20261122.md` (`24741` bytes, `236` lines, SHA-256 `dfe0c957394480831aa88003eaeff8925385ee12f69c89c08e3268920c3c8cfb`)
- **Isolated Base Reference (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `107` status entries untouched)
- **Target Worktree (`$WT8`) Status**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (`EXISTS: NO` at pre-code freeze)
- **Verdict**: **`CHANGES_REQUIRED`** (4 concrete pre-code blockers `BLOCKER-8A-01`..`BLOCKER-8A-04` + 2 advisories `ADV-8A-01`..`ADV-8A-02`)

---

## 1. Authoritative Input & Pinned Hash Parity (`13/13` Verified, `0` Mismatches)

All `13` pinned inputs in Section 1 (`4` formal contracts/ledgers + `9` `$WT7` source/test files) matched disk byte-for-byte via `python3 -I` `hashlib.sha256` (`MISMATCH_COUNT: 0`). Verified key files directly inspected in `$WT7`:
- `$WT7/backend/admin/models.py` (`18033` B, `f2c85e8e...`)
- `$WT7/backend/services/chunk_revision_lifecycle.py` (`11199` B, `d2aa9290...`)
- `$WT7/backend/admin/m5a_schema_check.py` & `migrate_chunk_revisions.py`
- `$WT7/go-backend/internal/adminstore/document_registry.go` (`16069` B, `8a5c69f9...`) & `document_staging.go`
- `$WT7/go-backend/internal/httpserver/handlers.go` (`79687` B, `9461c546...`), `documents_native.go` (`73415` B, `aa5c92a5...`), `authz_middleware.go`, `document_scope_helpers.go`, `admin_control_plane_routes_test.go`

---

## 2. Blocking Findings Requiring V2 Contract Revision (`4` Blockers)

### `BLOCKER-8A-01`: `document_upload_stagings` Schema Contradiction in §4.6 item 6 (`L193`, `F-P05-07`)
- **Contract Defect**: §4.6 item 6 (`L193`) specifies checking:
  `state IN ('staged','binding') or bound_doc_id == doc_id AND bound_generation == generation / explicit live_binding_ref`.
- **Verified `$WT7` Schema Reality** (`backend/admin/models.py:303-341`, `go-backend/internal/adminstore/document_staging.go:15-42, 530-542`, `document_lifecycle_l2_pg_test.go:64-90`):
  1. `chk_doc_upload_staging_state` restricts `document_upload_stagings.state` strictly to `('staged', 'bound', 'abandoned', 'collectible', 'collected')` — **there is NO `'binding'` state**, so checking `state IN ('staged', 'binding')` fails to detect actual `'bound'` rows.
  2. **`document_upload_stagings` has NO `bound_generation` column and NO `live_binding_ref` column.** Executing SQL referencing either column will fail immediately (`UndefinedColumn` SQLSTATE `42703` on PG16, `OperationalError` on SQLite).
  3. Because Stage 6 `BindStagedDocument` (`document_staging.go:530-542`) leaves `state = 'bound', bound_doc_id = doc_id` permanently after bind, matching `bound_doc_id = :doc_id AND state = 'bound'` unconditionally would permanently block GC of superseded `g0` after `g1` publishes unless scoped precisely.
- **Required Fix**:
  - Replace `'binding'` with valid `'bound'` (`state IN ('staged', 'bound')`) and remove all references to `bound_generation` / `live_binding_ref` on `document_upload_stagings`.
  - Define the exact schema-valid `live_binding` check without altering Stage 6 `document_upload_stagings` DDL: e.g., add an optional nullable `staging_id VARCHAR(64) NULL` column on **`publication_manifests`** (new Stage 8 table) and block GC whenever `document_upload_stagings` (`kb_id = :kb_id AND state IN ('staged', 'bound')`) matches via `(staging_id = :manifest_staging_id)` or `staged_rel_path = :file_key` or active `(bound_doc_id = :doc_id)` where not yet collected/abandoned (`F-P05-07`), PLUS active `admin_job_targets` (`state IN ('pending', 'running')` for `(kb_id, doc_id)` / `publication_ref = :manifest_id`).

### `BLOCKER-8A-02`: `commit_publication` Replay Fast-Path Ambiguity & Missing Re-Authorization (`§4.4` step 1, `L162`, `F-P02-01` & `F-P01-04/05`)
- **Contract Defect**: §4.4 step 1 (`L162`) still contains unfinished drafting prose (`"— wait: check BEFORE locking or after locking admin_jobs -> admin_job_targets..."`), mixes `state IN ('published', 'retired')` with `already reached 'published'`, and checks replay **before** step 2 (`admin_users` lock + `is_active` / `auth_version` check).
- **Verified Risk**: Per `F-P02-01` (`"同主体/scope/K/Q重试并重读结果；捕获重新授权决定"`), `LIFECYCLE_AUDIT_CONTRACT.md` L1, and `F-P01-04/05`, replaying `commit_publication` with an already-committed `idempotency_key` MUST still re-authorize the operator (`admin_users` `is_active` & `auth_version`) BEFORE returning replay success, AND must reject conflicting payloads (same `(kb_id, doc_id, idempotency_key)` with different `manifest_id` / `revision_digest` / `job_id`).
- **Required Fix**:
  - Remove the unresolved `"— wait:"` phrasing and specify strict order: (1) Lock `admin_users` (`is_active=TRUE, auth_version==expected_auth_version`) FIRST per `§P1a` (`AUTHORIZATION_REVOKED` on mismatch); (2) query/lock `(kb_id, doc_id, idempotency_key)` in `publication_manifests`: if present with `state IN ('published', 'retired')` and matching `(manifest_id, revision_digest, job_id)`, return `{job_id, target_id, publication_ref, generation, replayed: True}` with `0` mutations and `0` external writes; if present with mismatched identity/digest, reject as conflict; otherwise continue to `admin_jobs -> admin_job_targets -> ...`.

### `BLOCKER-8A-03`: Unpinned Cross-Runtime Canonical `revision_digest` Serialization & Empty-Set Rule (`§4.2` `L150`, `§4.4` `L166`, `§5` `L205`)
- **Contract Defect**: §4.2 (`L150`) only states `sha256 of sorted chunk_id:content_revision map` without specifying exact canonical byte serialization or empty-`chunk_revisions` behavior. `$WT7` currently has zero existing `revision_digest` implementation (`chunk_revisions` columns checked in `migrate_chunk_revisions.py:53-75` and `m5a_schema_check.py:42-66`).
- **Verified Risk**: Python `publication_service.py` (`stage_publication_manifest` & `commit_publication`) and Go `adminstore/publication.go` (`GetCurrentPublication` computing `Stale`) independently compute this SHA-256 from `chunk_revisions WHERE kb_id=$1 AND doc_id=$2 AND revision_status='current'`. Any ambiguity in delimiters/JSON formatting/key escaping (`": "` vs `":"` vs `"chunk_id:content_revision\n"`) causes Go and Python to disagree and falsely return `stale: true` on newly published documents (`F-P03-01` & `OV8-06`).
- **Required Fix**:
  - Pin the exact cross-runtime canonical byte representation (e.g., UTF-8 `sha256` lowercase hex over `chunk_revisions WHERE kb_id=:kb_id AND doc_id=:doc_id AND revision_status='current' ORDER BY chunk_id ASC` joined as `"\n".join(f"{chunk_id}:{int(content_revision)}")`), AND explicitly require `len(rows) > 0` for `stage_publication_manifest`/`commit_publication` while defining `GetCurrentPublication.Stale = true` when live `'current'` rows are empty or digest differs.

### `BLOCKER-8A-04`: ORM SQLite `Base.metadata.create_all()` Compatibility & Go HTTP / Reconcile Semantics (`§2`, `§4.6`, `§5`)
1. **SQLite `Base.metadata.create_all()` Safety (`§2`, `L40-L126`)**:
   - §2 specifies `DEFAULT NOW()` on `TIMESTAMPTZ` columns (`L52`, `L87-L88`, `L103`, `L114`) and `server_default=text(...)` on defaulted columns (`L40`), plus partial unique index `uq_pub_manifest_kb_doc_idem ... WHERE idempotency_key IS NOT NULL` (`L91`).
   - Putting `server_default=text("NOW()")` inside `models.py` crashes SQLite `Base.metadata.create_all()`, breaking all `12` existing migration rollback smoke tests (`check_migrate_job_fencing_epoch_rollback_unit.py` imports `AdminUser`/`AdminJob` from `admin.models` and runs `Base.metadata.create_all()` on SQLite!). Contract V2 MUST mandate `server_default=func.now()` in `models.py` (matching `AdminJobTarget` at `models.py:230-231`) alongside `sqlite_where=text("idempotency_key IS NOT NULL")` + `postgresql_where=text("idempotency_key IS NOT NULL")` (matching `DocumentUploadStaging` at `models.py:338-339`), while `migrate_publication_and_gc.py` maps PG `NOW()` vs SQLite `CURRENT_TIMESTAMP` and drops tables in strict child-before-parent order (`publication_gc_ledger`, `publication_reader_pins`, `document_publications`, `publication_manifests`).
2. **Idempotent 3rd Rerun in `reconcile_manifest_gc` (`§4.6`, `L197-L198`, `F-L04-01`)**:
   - §4.6 `L197` states `reconcile_manifest_gc` verifies `manifest.state == 'cleaning'`, yet `F-L04-01` explicitly requires rerunning the same cleanup command **a third time** after `full_purged=true` (`state='purged'`) and observing `0` extra deletes. Contract V2 must specify idempotent early-return when `manifest.state == 'purged' AND manifest.full_purged == TRUE` (`{full_purged: True, deleted_calls: 0}`) instead of failing on `state != 'cleaning'`.
3. **Go `/api/v1/admin/documents/` Route & Scope Semantics (`§5`, `L207-L212`)**:
   - Specify explicit `404 NOT_FOUND` (`withRouteOwner("go-native", ...)`) for unknown `/api/v1/admin/documents/...` subpaths, `405 Method Not Allowed` for non-GET methods, `503 ADMIN_STORE_UNAVAILABLE` when `asAdminPublicationStore(adminStore)` / `asAdminKBStore(adminStore)` is `nil` (`TestUnknownAdminRouteIsOwnedByGoNative404` passes `adminStore=nil`), and clarify archived/deleting KB handling (`resolveAuthorizedKBForRequest` in `document_scope_helpers.go:110-117` returns `409 KB_ARCHIVED`/`KB_INVALID_STATE`, vs `authorizeGraphKBReadScope` at `L120-L197` which permits reads on archived KBs after scoped authz).

---

## 3. Non-Blocking Advisories (`ADV-8A-01`..`ADV-8A-02`)

1. **`ADV-8A-01` (`write_revisions_fenced` & `chunk_revisions` Types)**: In `$WT7/backend/services/chunk_revision_lifecycle.py:215-266` and `migrate_chunk_revisions.py:70`, `chunk_revisions.source_version` is `VARCHAR(100)` (while `knowledge_base_documents.version` is `INTEGER`), and `write_revisions_for_build_graph` opens its own `with conn_engine.begin() as conn:`. Ensure `write_revisions_on_connection` accepts an already-open locked SQLAlchemy connection/TX without nested `begin()`, coerces integer `expected_source_version` to `str(expected_source_version)` when writing `chunk_revisions.source_version`, and acquires row locks cleanly on PG before updating/inserting.
2. **`ADV-8A-02` (`check_migration_cleanup_guards.py` Isolation Compliance)**: Per `$WT7/backend/tests/check_migration_cleanup_guards.py:804-885`, every new Python script under `backend/tests/` that builds an engine (`create_engine`, `SessionLocal`, `Base.metadata.create_all`) MUST pin `GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL`, and an explicit `engine.dialect.name != "sqlite"` fail-closed gate so `run_unified_boundary_guards.py` passes `29/30` (ONLY pre-existing `main HEAD` `CASE migration_cleanup`) per `OV8-07`.

---

## 4. Verdict & Audit Integrity Confirmation

- **Pre-Code Verdict**: **`CHANGES_REQUIRED`** (Revise as Contract V2 closing `BLOCKER-8A-01`..`BLOCKER-8A-04` and incorporating `ADV-8A-01`..`ADV-8A-02` before creating `$WT8` or writing Stage 8 code).
- **Scope Integrity**: Strictly read-only inspection; zero edits to Stage 8 Contract V1, `$WT3..$WT7`, main repo source/roadmap files, `.env`, or containers (`$WT8` does not exist yet; `$WT7=107` entries untouched).
