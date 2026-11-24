"""chunk_revisions 权威 revision 生命周期（M5 Wave 2 / §16.1 S1 建图入口）。

口径：build_graph 每处理一次文档内容变化，必须在同一个数据库事务里建立/推进每个
chunk 的权威 revision，之后才允许写 Milvus / Neo4j 投影；否则 §8.5 shadow 侧
`content_revision` 缺源，且投影状态回写没有可 CAS 的目标行。

复用面（**不新增迁移**，用户 2026-10-04 定案）：
- `chunk_revisions` 表本身（`backend/admin/migrate_chunk_revisions.py` 建）；
- UNIQUE (kb_id, chunk_id, content_revision) 约束（版本单调，防重放）；
- 部分唯一索引 `uq_chunk_revisions_current` (kb_id, chunk_id) WHERE revision_status='current'
  （数据库级"至多一个 current"保证，不用应用层锁）；
- 状态字段 `revision_status` ∈ {current, superseded}，默认 'current'。

CAS 语义（单事务）：
- 无 current 行 → INSERT rev=1 current；
- current 存在且 content_hash 一致 → 保持不动，返回现有 revision（幂等重试）；
- current 存在且 content_hash 不同 → UPDATE old→superseded + INSERT rev=max(rev)+1 current；
- 事务任一步失败 → 整体 rollback，调用方不得进入 Milvus/Neo4j 写。

并发保证：partial unique index 让"两个并发事务都把 old→superseded + 都 INSERT new current"
必然有一个失败（第二条 current 违反 uq_chunk_revisions_current），SQLAlchemy rollback 后
调用方重试即可；不需要应用层锁。

边界（Wave 3 已落地，仍不在本模块）：本模块只负责建立 revision 真相源；影子失败持久转交与
targets_hash 去重入队在 `services/reindex_queue.py`，作业（父）终态→投影（子）状态回写在
`services/chunk_projection_state.py:write_back_job_failure`（由 `admin/services/job_service.py`
在不再自动重试时调用）。
"""
from __future__ import annotations

import hashlib
from typing import Any, Dict, Iterable, List, Optional

from sqlalchemy import Engine, text


def _engine_default() -> Engine:
    from admin.database import engine

    return engine


def _sha256(value: str) -> str:
    return hashlib.sha256((value or "").encode("utf-8")).hexdigest()


def _normalize_chunk(chunk: Dict[str, Any]) -> Optional[Dict[str, str]]:
    """把 build_graph 的 chunk_payload 元素归一化为 revision 行需要的最小字段集。

    - `chunk_id`、`doc_id` 必须非空，否则该 chunk 被跳过（返回 None）并计入 skipped。
    - `text` 空 → 跳过（不写空投影，也不建立 revision；§8.2 步骤 1 同源）。
    - `source_content` 若缺失则退化为 `text`（backfill M5-A 也按同规则）。
    """
    chunk_id = str(chunk.get("chunk_id") or "").strip()
    doc_id = str(chunk.get("doc_id") or "").strip()
    text_value = str(chunk.get("text") or "")
    source_content = str(chunk.get("source_content") or text_value)
    if not chunk_id or not doc_id or not text_value.strip():
        return None
    return {
        "chunk_id": chunk_id,
        "doc_id": doc_id,
        "content": text_value,
        "source_content": source_content,
        "content_hash": _sha256(text_value),
        "source_content_hash": _sha256(source_content),
    }


def write_revisions_on_connection(
    conn,
    *,
    kb_id: str,
    tenant_id: str,
    project_id: str,
    doc_id: str,
    chunks: Iterable[Dict[str, Any]],
    source_version: Any = "",
    parser_version: str = "",
    revision_source: str = "system_initial",
    reason: str = "build_graph_m5_wave2",
    trace_id: str = "",
) -> Dict[str, Any]:
    """Write/bump chunk_revisions on a caller-supplied open DB connection without starting nested TX."""
    if not str(kb_id or "").strip():
        raise ValueError("write_revisions_on_connection 需要非空 kb_id")
    if not str(doc_id or "").strip():
        raise ValueError("write_revisions_on_connection 需要非空 doc_id")

    source_version_str = "" if source_version is None else str(source_version)
    prepared: List[Dict[str, str]] = []
    skipped: List[str] = []
    seen: set = set()
    for raw in chunks:
        item = _normalize_chunk(raw)
        if item is None:
            cid = str(raw.get("chunk_id") or "")
            skipped.append(cid)
            continue
        # 同一批次里同 chunk_id 只处理一次（后到覆盖）；build_graph 理论上不会重
        # 复，但保留 dedup 让调用方 payload 有轻微异常也不至于让事务失败。
        if item["chunk_id"] in seen:
            continue
        seen.add(item["chunk_id"])
        prepared.append(item)

    revisions: Dict[str, int] = {}
    inserted: List[str] = []
    kept: List[str] = []
    superseded: List[str] = []

    for item in prepared:
        current = conn.execute(
            text(
                "SELECT revision_id, content_revision, content_hash "
                "FROM chunk_revisions "
                "WHERE kb_id = :kb_id AND chunk_id = :chunk_id AND revision_status = 'current'"
            ),
            {"kb_id": kb_id, "chunk_id": item["chunk_id"]},
        ).fetchone()
        max_rev_row = conn.execute(
            text(
                "SELECT COALESCE(MAX(content_revision), 0) FROM chunk_revisions "
                "WHERE kb_id = :kb_id AND chunk_id = :chunk_id"
            ),
            {"kb_id": kb_id, "chunk_id": item["chunk_id"]},
        ).scalar()
        max_rev = int(max_rev_row or 0)

        if current is None:
            new_rev = max_rev + 1
            _insert_current(
                conn,
                kb_id=kb_id,
                tenant_id=tenant_id,
                project_id=project_id,
                doc_id=item["doc_id"],
                chunk_id=item["chunk_id"],
                source_content=item["source_content"],
                source_content_hash=item["source_content_hash"],
                content=item["content"],
                content_hash=item["content_hash"],
                content_revision=new_rev,
                revision_source=revision_source,
                source_version=source_version_str,
                parser_version=parser_version,
                reason=reason,
                trace_id=trace_id,
            )
            revisions[item["chunk_id"]] = new_rev
            inserted.append(item["chunk_id"])
            continue

        existing_rev = int(current[1])
        existing_hash = str(current[2] or "")
        if existing_hash == item["content_hash"]:
            # 内容未变：保持 current 不动，返回既有 revision。幂等重试路径。
            revisions[item["chunk_id"]] = existing_rev
            kept.append(item["chunk_id"])
            continue

        # 内容变化：old→superseded 再 INSERT new current。CAS 谓词锁定 old revision_id +
        # revision_status='current'，若并发事务已经抢先移动 current，rowcount=0 →
        # 由外层 raise 触发 rollback（不能出现"两条 current"）。
        moved = conn.execute(
            text(
                "UPDATE chunk_revisions SET revision_status = 'superseded' "
                "WHERE revision_id = :revision_id AND revision_status = 'current'"
            ),
            {"revision_id": int(current[0])},
        )
        if int(moved.rowcount or 0) != 1:
            raise RuntimeError(
                f"chunk_revisions current 已移动（并发建图）：kb_id={kb_id} "
                f"chunk_id={item['chunk_id']} expected_revision_id={int(current[0])}"
            )
        new_rev = max_rev + 1
        _insert_current(
            conn,
            kb_id=kb_id,
            tenant_id=tenant_id,
            project_id=project_id,
            doc_id=item["doc_id"],
            chunk_id=item["chunk_id"],
            source_content=item["source_content"],
            source_content_hash=item["source_content_hash"],
            content=item["content"],
            content_hash=item["content_hash"],
            content_revision=new_rev,
            revision_source=revision_source,
            source_version=source_version_str,
            parser_version=parser_version,
            reason=reason,
            trace_id=trace_id,
        )
        revisions[item["chunk_id"]] = new_rev
        superseded.append(item["chunk_id"])

    return {
        "revisions": revisions,
        "inserted": inserted,
        "kept": kept,
        "superseded": superseded,
        "skipped": skipped,
    }


def write_revisions_for_build_graph(
    *,
    kb_id: str,
    tenant_id: str,
    project_id: str,
    doc_id: str,
    chunks: Iterable[Dict[str, Any]],
    source_version: Any = "",
    parser_version: str = "",
    revision_source: str = "system_initial",
    reason: str = "build_graph_m5_wave2",
    trace_id: str = "",
    engine: Optional[Engine] = None,
) -> Dict[str, Any]:
    """事务内建立/推进 chunk 权威 revision；返回 {revisions, inserted, kept, superseded, skipped}.

    - revisions: `Dict[chunk_id, int]`，本轮结束后每个 chunk 的权威 current revision；
      调用方必须把这个 map 传给 `retrieval_orchestrator.index_chunks`，让 Milvus
      VectorChunk 拿到 §8.5 要求的显式 content_revision。
    - inserted: 新建立 current 的 chunk_id 集合（首轮或老 current 缺失）。
    - kept: 内容与既有 current 一致、未 bump 的 chunk_id 集合（幂等重试）。
    - superseded: 内容变化被推入新 revision 的 chunk_id 集合（old→superseded, new→current）。
    - skipped: 因缺关键字段（chunk_id/doc_id/text 空）被跳过的 chunk_id 列表。
    """
    if not str(kb_id or "").strip():
        raise ValueError("write_revisions_for_build_graph 需要非空 kb_id")
    if not str(doc_id or "").strip():
        raise ValueError("write_revisions_for_build_graph 需要非空 doc_id")

    conn_engine = engine or _engine_default()
    with conn_engine.begin() as conn:
        return write_revisions_on_connection(
            conn,
            kb_id=kb_id,
            tenant_id=tenant_id,
            project_id=project_id,
            doc_id=doc_id,
            chunks=chunks,
            source_version=source_version,
            parser_version=parser_version,
            revision_source=revision_source,
            reason=reason,
            trace_id=trace_id,
        )


def _insert_current(
    conn,
    *,
    kb_id: str,
    tenant_id: str,
    project_id: str,
    doc_id: str,
    chunk_id: str,
    source_content: str,
    source_content_hash: str,
    content: str,
    content_hash: str,
    content_revision: int,
    revision_source: str,
    source_version: str,
    parser_version: str,
    reason: str,
    trace_id: str,
) -> None:
    conn.execute(
        text(
            "INSERT INTO chunk_revisions (kb_id, tenant_id, project_id, doc_id, chunk_id, "
            "source_content, source_content_hash, content, content_hash, content_revision, "
            "revision_status, graph_status, vector_status, revision_source, "
            "source_version, parser_version, reason, trace_id) "
            "VALUES (:kb_id, :tenant_id, :project_id, :doc_id, :chunk_id, "
            ":source_content, :source_content_hash, :content, :content_hash, :content_revision, "
            "'current', 'pending', 'pending', :revision_source, "
            ":source_version, :parser_version, :reason, :trace_id)"
        ),
        {
            "kb_id": kb_id,
            "tenant_id": tenant_id,
            "project_id": project_id,
            "doc_id": doc_id,
            "chunk_id": chunk_id,
            "source_content": source_content,
            "source_content_hash": source_content_hash,
            "content": content,
            "content_hash": content_hash,
            "content_revision": content_revision,
            "revision_source": revision_source,
            "source_version": source_version or None,
            "parser_version": parser_version or None,
            "reason": reason,
            "trace_id": trace_id or None,
        },
    )


def AppendWithExactOverlap(prev_text: str, next_text: str, max_overlap: int) -> str:
    """B11 clean-room overlap merger in Unicode codepoints.

    Finds the longest exact suffix of `prev_text` matching a prefix of `next_text`
    bounded by `min(len(prev_text), len(next_text), max_overlap)`.
    """
    prev = str(prev_text or "")
    nxt = str(next_text or "")
    if not prev:
        return nxt
    if not nxt:
        return prev
    limit = int(max_overlap or 0)
    if limit <= 0:
        return prev + nxt
    max_k = min(len(prev), len(nxt), limit)
    for k in range(max_k, 0, -1):
        if prev.endswith(nxt[:k]):
            return prev + nxt[k:]
    return prev + nxt


class ParentChildSplitter:
    """Clean-room two-level parent-child chunk splitter for GraphInsight Stage 16."""

    def __init__(
        self,
        *,
        parent_chunk_size: int = 1200,
        child_chunk_size: int = 320,
        child_overlap: int = 64,
    ) -> None:
        p_size = int(parent_chunk_size)
        c_size = int(child_chunk_size)
        c_ov = int(child_overlap)
        if c_size <= 0 or p_size <= c_size:
            raise ValueError("parent_chunk_size must be greater than child_chunk_size > 0")
        if c_ov < 0 or c_ov >= c_size:
            raise ValueError("child_overlap must satisfy 0 <= child_overlap < child_chunk_size")
        self.parent_chunk_size = p_size
        self.child_chunk_size = c_size
        self.child_overlap = c_ov

    def split(self, text_value: str, *, doc_id: str) -> List[Dict[str, Any]]:
        clean_doc_id = str(doc_id or "").strip()
        if not clean_doc_id:
            raise ValueError("doc_id is required for ParentChildSplitter")
        body = str(text_value or "")
        if not body.strip():
            return []

        chunks: List[Dict[str, Any]] = []
        seq = 0
        p_start = 0
        p_idx = 0
        total_len = len(body)
        step_child = self.child_chunk_size - self.child_overlap

        while p_start < total_len:
            p_end = min(total_len, p_start + self.parent_chunk_size)
            parent_text = body[p_start:p_end]
            if parent_text.strip():
                parent_id = f"{clean_doc_id}::p{p_idx}"
                chunks.append(
                    {
                        "chunk_id": parent_id,
                        "doc_id": clean_doc_id,
                        "chunk_index": seq,
                        "text": parent_text,
                        "source_content": parent_text,
                        "chunk_level": "parent",
                        "parent_chunk_id": None,
                    }
                )
                seq += 1

                c_start = 0
                c_idx = 0
                p_len = len(parent_text)
                while c_start < p_len:
                    c_end = min(p_len, c_start + self.child_chunk_size)
                    child_text = parent_text[c_start:c_end]
                    if child_text.strip():
                        chunks.append(
                            {
                                "chunk_id": f"{parent_id}::c{c_idx}",
                                "doc_id": clean_doc_id,
                                "chunk_index": seq,
                                "text": child_text,
                                "source_content": child_text,
                                "chunk_level": "child",
                                "parent_chunk_id": parent_id,
                            }
                        )
                        seq += 1
                        c_idx += 1
                    if c_end >= p_len:
                        break
                    c_start += step_child
                p_idx += 1
            p_start = p_end
        return chunks


def generate_chunk_questions_heuristic_or_llm(
    content: str,
    *,
    max_questions: int = 3,
    llm_callable: Optional[Any] = None,
) -> List[str]:
    """Generate concise chunk questions via optional LLM with fail-closed heuristic fallback."""
    limit = max(1, min(int(max_questions or 3), 8))
    clean = " ".join(str(content or "").split()).strip()
    if not clean:
        return []

    if llm_callable is not None:
        try:
            raw = llm_callable(clean)
            if isinstance(raw, (list, tuple)):
                out = [str(item).strip()[:200] for item in raw if str(item).strip()][:limit]
                if out:
                    return out
        except Exception:
            pass

    # Deterministic heuristic fallback: extract first sentence / clauses cleanly.
    import re as _re

    sentences = [
        seg.strip(" .。?!？！:：;-")
        for seg in _re.split(r"[。！？.!?;\n]+", clean)
        if seg.strip(" .。?!？！:：;-")
    ]
    questions: List[str] = []
    for seg in sentences[:limit]:
        snippet = seg[:60]
        questions.append(f"What does this section state about: {snippet}?")
    return questions


def write_parent_child_revisions_on_connection(
    conn,
    *,
    kb_id: str,
    tenant_id: str,
    project_id: str,
    doc_id: str,
    chunks: Iterable[Dict[str, Any]],
    source_version: Any = "",
    parser_version: str = "",
    revision_source: str = "system_initial",
    reason: str = "parent_child_stage16",
    trace_id: str = "",
) -> Dict[str, Any]:
    """Persist parent-child chunk revisions while preserving base 23-column compatibility."""
    import json as _json
    from sqlalchemy import inspect as _sa_inspect

    chunk_list = list(chunks)
    result = write_revisions_on_connection(
        conn,
        kb_id=kb_id,
        tenant_id=tenant_id,
        project_id=project_id,
        doc_id=doc_id,
        chunks=chunk_list,
        source_version=source_version,
        parser_version=parser_version,
        revision_source=revision_source,
        reason=reason,
        trace_id=trace_id,
    )

    cols = {c["name"] for c in _sa_inspect(conn).get_columns("chunk_revisions")}
    if {"parent_chunk_id", "chunk_level", "generated_questions_json"}.issubset(cols):
        for item in chunk_list:
            cid = str(item.get("chunk_id") or "").strip()
            if not cid or cid not in result["revisions"]:
                continue
            level = str(item.get("chunk_level") or "child").strip() or "child"
            if level not in ("parent", "child"):
                level = "child"
            parent_id = str(item.get("parent_chunk_id") or "").strip() or None
            questions = item.get("generated_questions")
            if questions is None:
                questions = generate_chunk_questions_heuristic_or_llm(
                    str(item.get("text") or item.get("content") or "")
                )
            q_json = _json.dumps(list(questions), ensure_ascii=False)
            conn.execute(
                text(
                    "UPDATE chunk_revisions "
                    "SET parent_chunk_id = :pid, chunk_level = :lvl, generated_questions_json = :qjson "
                    "WHERE kb_id = :kb_id AND doc_id = :doc_id AND chunk_id = :cid "
                    "AND content_revision = :rev AND revision_status = 'current'"
                ),
                {
                    "pid": parent_id,
                    "lvl": level,
                    "qjson": q_json,
                    "kb_id": kb_id,
                    "doc_id": doc_id,
                    "cid": cid,
                    "rev": int(result["revisions"][cid]),
                },
            )
    return result
