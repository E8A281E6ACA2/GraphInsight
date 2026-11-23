# Stage 9 Step 9A.2 Non-Author Pre-Code Contract Review V2 — `GI-WO-055.01`..`GI-WO-055.03`

- **Pre-Code Verdict**: **`ACCEPT_GI_WO_055_CONTRACT_FOR_STAGE9B_IMPLEMENTATION`**
- **Role / Reviewer**: Independent Strictly Read-Only Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Date**: `2026-11-23`
- **Target Contract V2**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_V2_20261122.md` (`24043` bytes, `161` lines, SHA-256 `0bc6998f6240a034789967f1ebacb958535ccec7419d3177028577b836247d10`)
- **Preserved V1 Contract (Verified Unmodified)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_20261122.md` (`18066` bytes, SHA-256 `af1b192d4a9d642471b550e5a3959ab6fe15f4a9cc352f640b1a75af1977a73d`)
- **Preserved V1 Review (Verified Unmodified)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_REVIEW_20261122.md` (`12991` bytes, SHA-256 `2807862fc7106838dd5d5ae894ee04d22f6311a4b9ceaabb7a51b57fe3e5a15c`)
- **Isolated Base Reference (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `117` status entries untouched)
- **Target Worktree (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (`EXISTS: False` at pre-code freeze)

---

## 1. Authoritative Input & Pinned Hash Parity (`14/14` + V1/V2 Docs Verified, `0` Mismatches)

All `14` pinned Section 1 inputs (`4` formal contracts/ledgers + `10` `$WT8` files) plus V1 Contract, V1 Review, and V2 Contract matched disk byte-for-byte via `python3 -I` `hashlib.sha256` (`V2_ALL_HASHES_CHECKED=17 MISMATCH=0`):
- Formal docs (`4/4`): `PUBLICATION_JOB_CONTRACT.md` (`18548`), `AUTH_GENERATION_CONTRACT.md` (`10211`), `FAILURE_FIXTURES.json` (`477326`), `NEW_TASKS.json` (`124531`).
- `$WT8` files (`10/10`): `publication_service.py` (`54904`), `retrieval_orchestrator.py` (`38948`), `doc_qa_service.py` (`49766`), `check_runtime_config_boundary_unit.py` (`6838`), `check_migration_cleanup_guards.py` (`50158`), `publication.go` (`16391`), `types.go` (`3616`), `handlers.go` (`79885`), `graph_service.go` (`1219`), `docqa_native.go` (`16381`).

---

## 2. Verification of V1 Blocker & Advisory Closures (`3/3` Blockers + `2/2` Advisories Closed)

| V1 ID | Contract V2 Resolution | Verification Notes | Status |
|---|---|---|---|
| `BLOCKER-9A-01` | §3 (`L69`), §4 (`L86-L99`), `OV9-01`, `OV9-03` | Keeps 12-method `graphService` interface & 7-arg `registerNativeGraphRoutes` intact (`m4r1_*_test.go`, `node_contract_test.go`), adds optional `attributedGraphReadService` (`DiscoverAttributedSubgraph`) + additive `AttributedGraphSubgraph`/`AttributedEntity`/`AttributedRelation`/`SourceFact` types so `/api/graph/schema` projects via `ProjectEntities` + `ProjectRelations` + `ProjectGraphSchema`. Defines fail-closed plain-`graphService` fallback when `snapshotStore != nil` (`len(AllowedDocs)==0` -> empty schema; `len(AllowedDocs)>0` -> `503 GRAPH_ATTRIBUTION_UNAVAILABLE`), pins `/api/node/{id}` `404 NODE_NOT_FOUND` on hidden nodes after `VerifyReadSnapshotActive`, and pins `/api/expand` dangling-edge stripping + `Stats.{NodeCount, EdgeCount}` recomputation. | **CLOSED** |
| `BLOCKER-9A-02` | §2.2 (`L57`), §5.2 (`L117-L118`), `OV9-02` | Requires `ReadSnapshotError` / `PublicationError` (`AuthorizationRevokedError`, `DocumentTombstonedError`, `SnapshotExpiredError`, `SnapshotPinLostError`) to propagate uncaught out of ALL `except Exception` fallback blocks in `DocQAService.answer`, `deep_research`, and `_decompose_question` (never swallowed into `_fallback_answer`), and mandates `verify_read_snapshot_active` BEFORE the `skipped_llm_not_configured` early return (`L125-130`), BEFORE LLM prompt submission (`L158-160`), and BEFORE returning final answer/citations (`L183`). | **CLOSED** |
| `BLOCKER-9A-03` | §2.1 (`L43-L54`), §2.2 (`L58-L60`), §5 (`L105-L116`), `OV9-04`/`OV9-05` | Clarifies `require_auth_version=True` vs `operator_id` supplied with `expected_auth_version=None`, skips `admin_users` re-verify in `VerifyReadSnapshotActive` only when `operator_id is None and not require_auth_version`, adds `LOWER(COALESCE(status, 'active')) <> 'deleted'`, confirms empty valid `ReadSnapshot` (`allowed_docs={}`, `pin_ids=[]`) when `0` published docs match, and defines explicit `'retired'` replay `manifest_ids` mode (rejecting `'cleaning'`/`'purged'`). Requires strict `content_revision` match (dropping unversioned `None` / unknown `chunk_id` when `chunk_revisions` non-empty), filters BEFORE `rerank_service.rerank` and `[:top_k]` (plus post-rerank check), recomputes `entity_names` from projected `graph_entities`, runs `filter_history_by_read_snapshot` BEFORE `_normalize_conversation_history` with defined turn metadata keys, and avoids adding `read_snapshot` kwargs when `None` (`check_internal_delegation_unit.py:328`). | **CLOSED** |
| `ADV-9A-01` | §5 (`L105`), `OV9-07` (`L161`) | Bans `admin.services.config_service` / `admin.database.SessionLocal` imports in `retrieval_orchestrator.py` and `doc_qa_service.py` (`check_runtime_config_boundary_unit.py`) and enforces SQLAlchemy test engine isolation (`check_migration_cleanup_guards.py`). | **CLOSED** |
| `ADV-9A-02` | §6 (`L124-L137`), `OV9-04`/`OV9-05` | Pins exact return schemas for `verify_citation_dimensions`, `score_citation_batch`, and `evaluate_fixed_quality_suite` (`cases_total=6`, `threshold_signoff_status="UNSIGNED_NOT_CLAIMED_PASSED"`, `unverified_dimensions`). | **CLOSED** |

---

## 3. Non-Blocking Stage 9B Implementation Note

1. **`NOTE-9A-V2-01` (Pre-404 Snapshot Re-Verification on `/api/node/{id}` & Projected Prompt Context)**: On `/api/node/{id}` when `snapshotStore != nil`, invoke `VerifyReadSnapshotActive` even if `graphSvc.GetNodeDetail` returns `graph.ErrNodeNotFound` (or node hidden after projection) so revoked/expired pins fail closed with `401`/`503` without leaking node existence. In `DocQAService.answer` (`read_snapshot != None`), serialize only projected `graph_entities` / `graph_relations` (never unprojected global labels/names) into `context_blocks`.

---

## 4. Verdict & Audit Integrity Confirmation

- **Pre-Code Verdict**: **`ACCEPT_GI_WO_055_CONTRACT_FOR_STAGE9B_IMPLEMENTATION`**
- **Scope Integrity**: Strictly read-only inspection; zero edits to V1/V2 Stage 9 contracts, V1 review, `$WT3..$WT8` (`$WT8=117` entries), main repo source/roadmap files, `.env`, or containers (`$WT9` does not exist yet).
