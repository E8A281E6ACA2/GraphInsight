#!/usr/bin/env python3
"""Verify Python data-plane document_registry hides tombstoned rows by default (F-L03 / GI-WO-045.03)."""
from __future__ import annotations

import datetime
import os
import sys
import tempfile
from pathlib import Path

from sqlalchemy import text


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    with tempfile.TemporaryDirectory(prefix="graphinsight-doc-registry-tombstone-") as tmpdir:
        db_path = Path(tmpdir) / "registry.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        os.environ["ADMIN_DATABASE_URL"] = db_url
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.database import Base, engine  # noqa: E402
        from admin.models import KnowledgeBase, KnowledgeBaseDocument  # noqa: F401, E402
        import services.document_registry as registry  # noqa: E402

        if engine.dialect.name != "sqlite":
            raise SystemExit(9)

        Base.metadata.create_all(bind=engine)
        now = datetime.datetime.now(datetime.timezone.utc)
        with engine.begin() as conn:
            conn.execute(
                text(
                    "INSERT INTO knowledge_bases (id, tenant_id, project_id, name, status, storage_prefix) "
                    "VALUES ('kb-1', 't-1', 'p-1', 'KB One', 'active', 't-1/p-1/kb-1')"
                )
            )
            conn.execute(
                text(
                    "INSERT INTO knowledge_base_documents "
                    "(doc_id, kb_id, tenant_id, project_id, name, relative_path, source_type, size, sha256, version, status, graph_status, vector_status, delete_epoch, deleted_at) "
                    "VALUES ('doc-active', 'kb-1', 't-1', 'p-1', 'active.txt', 'active.txt', 'upload', 5, '1111111111111111111111111111111111111111111111111111111111111111', 1, 'uploaded', 'pending', 'pending', 0, NULL)"
                )
            )
            conn.execute(
                text(
                    "INSERT INTO knowledge_base_documents "
                    "(doc_id, kb_id, tenant_id, project_id, name, relative_path, source_type, size, sha256, version, status, graph_status, vector_status, delete_epoch, deleted_at) "
                    "VALUES ('doc-deleted-ts', 'kb-1', 't-1', 'p-1', 'del1.txt', 'del1.txt', 'upload', 5, '2222222222222222222222222222222222222222222222222222222222222222', 1, 'deleted', 'pending', 'pending', 1, :deleted_at)"
                ),
                {"deleted_at": now},
            )
            conn.execute(
                text(
                    "INSERT INTO knowledge_base_documents "
                    "(doc_id, kb_id, tenant_id, project_id, name, relative_path, source_type, size, sha256, version, status, graph_status, vector_status, delete_epoch, deleted_at) "
                    "VALUES ('doc-deleted-status', 'kb-1', 't-1', 'p-1', 'del2.txt', 'del2.txt', 'upload', 5, '3333333333333333333333333333333333333333333333333333333333333333', 1, 'DELETED', 'pending', 'pending', 1, NULL)"
                )
            )

        _assert(registry.get_document("doc-active") is not None, "active doc should be visible")
        _assert(registry.get_document("doc-deleted-ts") is None, "tombstoned doc with deleted_at must be hidden")
        _assert(registry.get_document("doc-deleted-status") is None, "tombstoned doc with status=DELETED must be hidden")
        _assert(registry.get_document("doc-deleted-ts", include_deleted=True) is not None, "include_deleted=True should see tombstone")

        batch = registry.get_documents(["doc-active", "doc-deleted-ts", "doc-deleted-status"])
        _assert(list(batch.keys()) == ["doc-active"], f"unexpected get_documents keys: {list(batch.keys())}")

        listed = [d.doc_id for d in registry.list_kb_documents("kb-1")]
        _assert(listed == ["doc-active"], f"unexpected list_kb_documents: {listed}")

        listed_all = sorted(d.doc_id for d in registry.list_kb_documents("kb-1", include_deleted=True))
        _assert(listed_all == ["doc-active", "doc-deleted-status", "doc-deleted-ts"], f"unexpected include_deleted list: {listed_all}")

    print("DOCUMENT_REGISTRY_TOMBSTONE_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
