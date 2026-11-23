# Stage 12 Step 12C Independent QA Verification Report (`GI-WO-090.01..03`, `GI-WO-100.01..03`, `B01–B08`)

- **QA Role**: `gi_independent_qa` (`antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`)
- **Target Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi090-100-ops-e2e` (`$WT12`, strictly read-only)
- **Authoritative Contract**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_V3_20261123.md` (`SHA-256: cdf19012eb2ff8a9b03b4163df3805c9f89d46d913499bb123538abe2b77fd7f`)
- **Pre-Code Review**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_REVIEW_V3_20261123.md` (`SHA-256: 3d5aecc92e6f50f81c6181d81819031ed945a73c30f3e0027fc83d02f4fade28`, `ACCEPT_GI_WO_090_100_CONTRACT_FOR_STAGE12B_IMPLEMENTATION`)
- **Operator Delivery**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI090_100_OPS_AND_E2E_IMPLEMENTATION_DELIVERY.md` (`11831` B, `SHA-256: 4babed629448ed23a4fe6a7d901108162a4fe69bfafc93ef8dea1a8906a7abb646`)
- **Layered Conclusion**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI100_B01_B08_LAYERED_DELIVERY_CONCLUSION_20261123.md` (`5708` B, `SHA-256: 369aeffddfae7ba000fecf3aae18762de2ac80dba85662ce87ca6482ea3670a8`)
- **Author Manifest**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi090-100-author-evidence-20261123/MANIFEST.json` (`16157` B, `SHA-256: e086a5223d172bf55e329a3b236414387c52c50619ff80b850c0b0946c5b5d2b`, `71/71` verified)
- **QA Evidence Directory**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi090-100-qa-evidence-20261123/` (`QA_MANIFEST.json`)
- **Verdict**: **`FAIL_STAGE12_090_100_OPS_E2E`**

---

## Executive Decision & Blocking Findings

Stage 12 cannot be signed off at V1 because live cross-stage E2E adversarial verification against real PostgreSQL 16 and compiled `-race` `cmd/api` proved a **Python read-snapshot stale resurrection regression** in `backend/services/read_snapshot.py:open_read_snapshot` (**`BLOCKER-12C-01`** & **`BLOCKER-12C-02`**), leaving Go and Python read gates asymmetric on `F-UI01-02` / `F-C02-01`.

### `BLOCKER-12C-01` & `BLOCKER-12C-02`: Python `open_read_snapshot` Resurrects Pre-Delete Publications After `DELETE -> RESTORE`
- **Root Cause**:
  - In `go-backend/internal/adminstore/read_snapshot.go` (lines `344`, `395`, `468`), the operator fixed `OpenReadSnapshot` to load `publication_manifests.delete_epoch` and enforce `mr.DeleteEpoch == dm.DeleteEpoch` (and store `mr.DeleteEpoch` in `AllowedDocumentSnapshot.DeleteEpoch`), preventing restored documents (`delete_epoch` bumped on delete, `deleted_at = NULL`, `status='uploaded'`, `graph_status='pending'`, `vector_status='pending'`) from resurrecting stale pre-delete `delete_epoch=0` publications before rebuild.
  - However, the Python counterpart in `$WT12/backend/services/read_snapshot.py:open_read_snapshot` (called by `backend/services/generation_service.py:1006` `run_generation_with_read_snapshot`) was **not** updated with the same `delete_epoch` check:
    1. **Normal `document_publications` resolution (`read_snapshot.py` lines `225-234`, `BLOCKER-12C-01`)**: checks `active_docs`, `m.state == "published"`, `m.kb_id`, `m.doc_id`, but **omits `int(m.delete_epoch or 0) != int(doc_row.delete_epoch or 0)`**.
    2. **Historical `manifest_ids` replay resolution (`read_snapshot.py` lines `275-282`, `BLOCKER-12C-02`)**: checks `m.state in {"published", "retired"}` against `active_docs`, **omitting `int(m.delete_epoch or 0) != int(doc_row.delete_epoch or 0)`**.
    3. **Snapshot construction (`read_snapshot.py` line `343`)**: assigns `delete_epoch=int(doc_row.delete_epoch or 0)` instead of `int(m.delete_epoch or 0)`, which masks the stale manifest (`manifest.delete_epoch=0`) under the document's bumped epoch (`doc.delete_epoch=1`) so even subsequent `verify_read_snapshot_active` calls accept the resurrected pre-delete manifest.
- **Live PG16 + `-race` `cmd/api` Reproduction (`qa-live-stage12-probes.json`)**:
  - Uploaded & published `doc_pub` (`45e89562-ee1d-4f50-a258-401bc52dffa2`, `generation=1`, `manifest_delete_epoch_in_db=0`).
  - `DELETE /api/documents/{doc_pub}` returned `200`, bumped `knowledge_base_documents.delete_epoch` to `1`; `GET /api/documents/{doc_pub}/content` returned `404`; pre-delete `ReadSnapshot` failed `verify_read_snapshot_active` cleanly.
  - `POST /api/documents/{doc_pub}/restore` returned `200`, restoring `status='uploaded'`, `graph_status='pending'`, `vector_status='pending'`, `deleted_at=NULL`, `delete_epoch=1`.
  - Opening a fresh Python `open_read_snapshot(db, kb_ids=["kb-qa12"], ...)` **resurrected** `("kb-qa12", doc_pub)` (`generation=1`, `snapshot_delete_epoch=1` vs `manifest_delete_epoch_in_db=0`) in **both** current publication resolution (`py_resurrected_current=true`) **and** explicit `manifest_ids` replay (`py_resurrected_replay=true`).
- **Required V2 Repair**:
  1. In `$WT12/backend/services/read_snapshot.py:open_read_snapshot`:
     - Current-publication loop: skip if `int(m.delete_epoch or 0) != int(doc_row.delete_epoch or 0)` (mirroring `read_snapshot.go:344`).
     - `manifest_ids` replay loop: raise `SnapshotManifestInvalidError` if `int(m.delete_epoch or 0) != int(doc_row.delete_epoch or 0)` (mirroring `read_snapshot.go:395`).
     - Set `AllowedDocumentSnapshot.delete_epoch = int(m.delete_epoch or 0)` (mirroring `read_snapshot.go:468`).
  2. Add unit/E2E assertions in `$WT12/backend/tests/check_ops_and_e2e_unit.py` / `check_read_gates_and_projection_unit.py` verifying Python `open_read_snapshot` (both `kb_ids` and `manifest_ids` paths) excludes/rejects pre-delete manifests after `delete -> restore` until rebuilt at the new `delete_epoch`.
  3. Update Stage 12 delivery/conclusion documents if V2 artifacts are emitted, preserving V1 artifacts untouched.

---

## Verified Integrity, Layer 1 & Layer 2 Results (All Other Checks Clean)

| Check / Gate | Outcome | Exact Measured Evidence | Evidence File |
|---|---|---|---|
| **Host Preflight** | PASS | `0` `gi*` containers/networks, `0` `/tmp/gi12*` temp files, `0` lingering procs | `qa-host-preflight.json` |
| **Integrity & Freeze Parity** | PASS | `STAGE12_INTEG_OK=True`, `71/71` author manifest SHA-256 + bytes verified, `17/17` Stage 2–11 frozen/readonly parity files byte-identical to `$WT11`, `0` `doc_qa -> admin` imports, `$WT12` delta `36` matches manifest `1:1` | `integrity-verification.json` |
| **Go Offline `-race`** | PASS | `ok_pkgs=9`, `no_test=3`, `fail=0`, `top_pass=365`, `all_pass=1125`, `skips=24` (`12` `RealPG` + `12` `TestP6` with PG unset), `races=0` | `qa-go-test-race-offline.log` |
| **Frontend Offline + Triple `tsc`** | PASS | `node --test`: `22/22` passed (`fail=0`); `tsconfig.{json,app.json,node.json} --noEmit --incremental false`: `TSC_JSON_OK`, `TSC_APP_OK`, `TSC_NODE_OK`, `NO_TSBUILDINFO` | `qa-frontend-offline-and-tsc.log` |
| **Python Rollback + Units + AST** | PASS (bounded) | `run_migration_rollback_smoke.py`: `16/16` passed; `14/14` Stage 5–12 units `EXIT=0`; Stage 12 AST selfcheck: `files=12 db_findings=0 real_findings=0`; pre-existing `main HEAD` baseline `check_docqa_reasoning_profile_unit.py` `EXIT=1` (`handle_doc_qa() missing 'scope'`) | `qa-python-offline-units-and-smoke.log`, `qa-python-stage12-ast-selfcheck.log` |
| **Python Unified Boundary Guards** | PASS (bounded) | `29/30` `[OK]`, `1/30` pre-existing `main HEAD` `[FAIL] migration_cleanup` (`MAIN_MC_EXIT=1 == WT12_MC_EXIT=1` on `check_test_stack_reindex.py`, `check_test_stack_services.py`) | `qa-python-unified-boundary-guards.log`, `qa-{main-head,wt12}-migration-cleanup-direct.log` |
| **PG16 Stage 4–12 Migrations & Constraints** | PASS | Forward x2 idempotent (`MIGRATE_*_OK`), `ops_protocol_state` `23514` (`CHECK` x3) & `23505` (`UNIQUE`) verified, `migrate_ops_control_plane.py --action rollback` x2 + Stage 11->4 reverse rollback (`NONE`) + clean re-migrate (`seed=1`) | `qa-pg16-migrations-and-constraints.log` |
| **Go Real-PG16 `-race` L2** | PASS | `12/12` `Test.*RealPG` passed (`skip=0, fail=0, races=0`); `17/17` (`12` `RealPG` + `5` `NL2Cypher`) passed (`skip=0, fail=0, races=0`) | `qa-l2-real-pg-all12.log`, `qa-go-test-httpserver-l2-realpg.log` |
| **`F-O01-01..02` Startup / Freeze / Rollback** | PASS | Read-only startup compat + mismatch `ProtocolCompatibilityError`; interrupted migration PG residue -> `DIGEST_MISMATCH` on bad undo -> clean restore; live `-race` `cmd/api` `503 WRITE_FROZEN` on 5 mutation routes, `503 WRITE_FREEZE_UNAVAILABLE` on missing table, `200` on 5 exempt routes; `DirectRollbackForbiddenError` -> ordered cutback `v2->v1` | `qa-live-stage12-probes.json` |
| **`GI-WO-090.03` Reconcile Supervisor** | PASS | AST `0` calls in `startup_event`; sweep 1 purged `2` (`retired`+`cleaning` partial-leg) + `1` orphan staging, deferred `2` (`legal_hold`+active pin); sweeps 2 & 3 had `0` deleter calls; sweep 4 purged pin-released manifest | `qa-live-stage12-probes.json` |
| **`F-O01-03..04`, `F-J02-01` Live `SIGTERM` Drain** | PASS | Python `graceful_drain_worker_and_close`: `drain_timed_out=True`, `invalidated_jobs=1`, `invalidated_generations=1`, `dependencies_closed_after_drain=True`, late write fenced; Live `-race` `cmd/api` with active SSE + `SIGTERM`: `gw_exit=0`, `stderr=0` B, `races=0`, owned generation `failed` (`GENERATION_LOST`, terminal event persisted) | `qa-live-stage12-probes.json`, `qa-go-gateway.{stdout,stderr}` |
| **`F-UI01-01..03` Cross-Stage Journey** | **FAIL** | Upload -> job -> reclaim -> fenced write -> publish -> Go/PG `doc_pub` (`200`), staged hidden (`404`), SSE `last_seq=2` resume (`seq 3+` + `completed`), CAS `409 VERSION_CONFLICT`, `audit_event_ledger` trace (`7` rows, `0` canary leaks), rebuild `gen=2` (`delete_epoch=1`) all passed; **FAILED `restore_non_resurrection_delete_epoch_ok` (`BLOCKER-12C-01`, `BLOCKER-12C-02`)** in Python `read_snapshot.py` | `qa-live-stage12-probes.json` |
| **`F-Q01-01`, `F-Q02-01` Quality & Capacity** | PASS (honest) | `6/6` fixed quality cases (`resource=1.0, version=1.0, auth=1.0, support=1.0`), live `cmd/api` `24` reqs @ concurrency `8` (`0` errors, `p50=12.26` ms, `p95=56.41` ms, `max=59.28` ms); `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"` | `qa-live-stage12-probes.json` |
| **Host Cleanup & Secret Hygiene** | PASS | `0` containers, `0` networks, `0` `/tmp/gi*` files, `0` lingering procs, `0` secret/canary leaks across all QA logs, `main` repo code untouched (`0` entries) | `qa-cleanup-proof.json` |

---

## Conclusion & Threshold Honesty Audit (`GI100_B01_B08_LAYERED_DELIVERY_CONCLUSION_20261123.md`)
- `threshold_signoff_status` is accurately reported as `"UNSIGNED_NOT_CLAIMED_PASSED"`, and Layer 3 (`NOT_PROVED` / `HOLD` on live `docker-compose.test.yml` / Neo4j / LLM / unsigned `C-*`) is preserved without overclaiming.
- However, the conclusion's Layer 2 claim of complete `F-UI01-02` / `F-C02-01` zero-resurrection coverage (`0` resurrected tombstones) is **blocked** until `backend/services/read_snapshot.py:open_read_snapshot` enforces `m.delete_epoch == doc_row.delete_epoch` in parity with `go-backend/internal/adminstore/read_snapshot.go`.

**Final QA Verdict**: `FAIL_STAGE12_090_100_OPS_E2E`
