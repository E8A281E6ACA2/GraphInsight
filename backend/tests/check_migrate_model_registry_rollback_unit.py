#!/usr/bin/env python3
"""Verify admin_model_configs SQLite migration, CHECK/partial-UNIQUE constraints, rollback & ORM parity."""
from __future__ import annotations

import os
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

from sqlalchemy import create_engine


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"
SCRIPT = BACKEND_DIR / "admin" / "migrate_model_registry.py"
EXPECTED_TABLE = "admin_model_configs"


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _table_exists(db_path: Path, table_name: str) -> bool:
    with sqlite3.connect(db_path) as conn:
        row = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ? LIMIT 1",
            (table_name,),
        ).fetchone()
    return row is not None


def _index_exists(db_path: Path, index_name: str) -> bool:
    with sqlite3.connect(db_path) as conn:
        row = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'index' AND name = ? LIMIT 1",
            (index_name,),
        ).fetchone()
    return row is not None


def _run(db_url: str, env_file: Path, *args: str) -> subprocess.CompletedProcess[str]:
    env = os.environ.copy()
    env["ADMIN_DATABASE_URL"] = db_url
    env["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    env["PYTHONUTF8"] = "1"
    return subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        cwd=str(REPO_ROOT),
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def _test_migrate_constraints_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="gi110-model-mig-") as tmpdir:
        db_path = Path(tmpdir) / "mig.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        probe_engine = create_engine(db_url, future=True)
        try:
            if probe_engine.dialect.name != "sqlite":
                raise SystemExit(9)
        finally:
            probe_engine.dispose()

        dry_mig = _run(db_url, env_file, "--action", "migrate", "--dry-run", "--database-url", db_url)
        _assert(dry_mig.returncode == 0, f"migrate dry-run failed: {dry_mig.stdout}\n{dry_mig.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "dry-run created admin_model_configs")

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate failed: {mig.stdout}\n{mig.stderr}")
        mig2 = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")
        _assert(_table_exists(db_path, EXPECTED_TABLE), "missing admin_model_configs")
        _assert(_index_exists(db_path, "uq_admin_model_configs_default_category"), "missing partial default index")
        _assert(_index_exists(db_path, "ix_admin_model_configs_category_enabled"), "missing category/enabled index")

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                """
                INSERT INTO admin_model_configs (
                    model_uid, name, category, provider, base_url, model_name, is_default, is_enabled
                ) VALUES ('mdl-1', 'Primary LLM', 'llm', 'openai', 'https://api.example.com/v1', 'gpt-test', 1, 1)
                """
            )
            # Second non-default in same category must succeed
            conn.execute(
                """
                INSERT INTO admin_model_configs (
                    model_uid, name, category, provider, base_url, model_name, is_default, is_enabled
                ) VALUES ('mdl-2', 'Backup LLM', 'llm', 'openai', 'https://api.example.com/v1', 'gpt-backup', 0, 1)
                """
            )
            # Second default in different category must succeed
            conn.execute(
                """
                INSERT INTO admin_model_configs (
                    model_uid, name, category, provider, base_url, model_name, is_default, is_enabled
                ) VALUES ('mdl-3', 'Embed V1', 'embedding', 'openai', 'https://api.example.com/v1', 'emb-1', 1, 1)
                """
            )
            # Second default in SAME category must violate uq_admin_model_configs_default_category
            try:
                conn.execute(
                    """
                    INSERT INTO admin_model_configs (
                        model_uid, name, category, provider, base_url, model_name, is_default, is_enabled
                    ) VALUES ('mdl-dup', 'Dup Default', 'llm', 'openai', 'https://api.example.com/v1', 'gpt-dup', 1, 1)
                    """
                )
                raise AssertionError("duplicate default in same category unexpectedly succeeded")
            except sqlite3.IntegrityError:
                pass

            # CHECK constraints
            for sql_stmt in (
                "INSERT INTO admin_model_configs (model_uid, name, category, provider, model_name) VALUES ('bad-cat', 'X', 'audio_other', 'openai', 'm')",
                "INSERT INTO admin_model_configs (model_uid, name, category, provider, model_name, last_test_status) VALUES ('bad-st', 'X', 'llm', 'openai', 'm', 'unknown')",
                "INSERT INTO admin_model_configs (model_uid, name, category, provider, model_name, last_test_latency_ms) VALUES ('bad-lat', 'X', 'llm', 'openai', 'm', -5)",
            ):
                try:
                    conn.execute(sql_stmt)
                    raise AssertionError(f"invalid row bypassed CHECK constraint: {sql_stmt}")
                except sqlite3.IntegrityError:
                    pass

        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback failed: {rb.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "rollback left admin_model_configs")

        rb2 = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb2.returncode == 0, f"idempotent rollback failed: {rb2.stderr}")

        mig3 = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig3.returncode == 0, f"re-migrate failed: {mig3.stderr}")
        _assert(_table_exists(db_path, EXPECTED_TABLE), "re-migrate failed to recreate admin_model_configs")


def _test_orm_create_all_parity_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="gi110-model-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.models import AdminModelConfig, Base  # noqa: E402

        engine = create_engine(db_url, future=True)
        try:
            if engine.dialect.name != "sqlite":
                raise SystemExit(9)
            Base.metadata.create_all(bind=engine, tables=[AdminModelConfig.__table__])
        finally:
            engine.dispose()

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM table failed: {mig.stderr}")

        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM table failed: {rb.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "ORM rollback left admin_model_configs")


def main() -> int:
    _test_migrate_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_MODEL_REGISTRY_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
