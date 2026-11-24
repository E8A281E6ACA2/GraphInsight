#!/usr/bin/env python3
"""Verify wiki_pages, generated_artifacts, ai_automations, automation_runs SQLite migration, constraints, rollback & ORM parity."""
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
SCRIPT = BACKEND_DIR / "admin" / "migrate_wiki_artifacts_automations.py"
TABLES = ("wiki_pages", "generated_artifacts", "ai_automations", "automation_runs")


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


def _run(db_url: str, env_file: Path, *args: str) -> subprocess.CompletedProcess[str]:
    env = os.environ.copy()
    env["ADMIN_DATABASE_URL"] = db_url
    env["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    return subprocess.run(  # noqa: S603
        [sys.executable, str(SCRIPT), *args],
        cwd=str(REPO_ROOT),
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def _test_migrate_constraints_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="wiki-art-auto-mig-") as tmpdir:
        db_path = Path(tmpdir) / "test.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        dry = _run(db_url, env_file, "--dry-run")
        _assert(dry.returncode == 0, f"dry-run failed: {dry.stderr}")
        _assert(not _table_exists(db_path, "wiki_pages"), "dry-run must not create wiki_pages")

        mig = _run(db_url, env_file, "--action", "migrate")
        _assert(mig.returncode == 0, f"migrate failed: {mig.stderr}")
        for tbl in TABLES:
            _assert(_table_exists(db_path, tbl), f"{tbl} not created")

        mig2 = _run(db_url, env_file, "--action", "migrate")
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")
        status = _run(db_url, env_file, "--action", "status")
        _assert(status.returncode == 0 and "wiki_pages=True" in status.stdout and "automation_runs=True" in status.stdout, f"unexpected status: {status.stdout}")

        with sqlite3.connect(db_path) as conn:
            conn.execute("PRAGMA foreign_keys = ON")
            conn.execute(
                "INSERT INTO wiki_pages (page_uid, kb_id, slug, title) VALUES ('wp-1', 'kb-1', 'intro', 'Intro')"
            )
            dup_slug = False
            try:
                conn.execute(
                    "INSERT INTO wiki_pages (page_uid, kb_id, slug, title) VALUES ('wp-2', 'kb-1', 'intro', 'Intro 2')"
                )
            except sqlite3.IntegrityError:
                dup_slug = True
            _assert(dup_slug, "uq_wiki_pages_active_kb_slug must reject duplicate active slug")

            conn.execute("UPDATE wiki_pages SET deleted_at = CURRENT_TIMESTAMP WHERE page_uid = 'wp-1'")
            conn.execute(
                "INSERT INTO wiki_pages (page_uid, kb_id, slug, title) VALUES ('wp-3', 'kb-1', 'intro', 'Intro 3')"
            )

            conn.execute(
                "INSERT INTO generated_artifacts (artifact_uid, title, artifact_type, content_text) "
                "VALUES ('art-1', 'Summary HTML', 'html', '<p>hi</p>')"
            )
            bad_art = False
            try:
                conn.execute(
                    "INSERT INTO generated_artifacts (artifact_uid, title, artifact_type) VALUES ('art-bad', 'Bad', 'exe')"
                )
            except sqlite3.IntegrityError:
                bad_art = True
            _assert(bad_art, "ck_generated_artifacts_type must reject invalid artifact_type")

            conn.execute(
                "INSERT INTO ai_automations (automation_uid, name, kb_id, schedule_type) "
                "VALUES ('auto-1', 'Daily Digest', 'kb-1', 'cron')"
            )
            dup_auto = False
            try:
                conn.execute(
                    "INSERT INTO ai_automations (automation_uid, name, kb_id, schedule_type) "
                    "VALUES ('auto-2', 'Daily Digest', 'kb-1', 'manual')"
                )
            except sqlite3.IntegrityError:
                dup_auto = True
            _assert(dup_auto, "uq_ai_automations_active_name must reject duplicate active name")

            bad_sched = False
            try:
                conn.execute(
                    "INSERT INTO ai_automations (automation_uid, name, kb_id, schedule_type) "
                    "VALUES ('auto-bad', 'Bad Sched', 'kb-1', 'yearly')"
                )
            except sqlite3.IntegrityError:
                bad_sched = True
            _assert(bad_sched, "ck_ai_automations_schedule_type must reject invalid schedule_type")

            conn.execute(
                "INSERT INTO automation_runs (run_uid, automation_uid, kb_id, status) "
                "VALUES ('run-1', 'auto-1', 'kb-1', 'skipped_write_freeze')"
            )
            bad_run = False
            try:
                conn.execute(
                    "INSERT INTO automation_runs (run_uid, automation_uid, kb_id, status) "
                    "VALUES ('run-bad', 'auto-1', 'kb-1', 'exploded')"
                )
            except sqlite3.IntegrityError:
                bad_run = True
            _assert(bad_run, "ck_automation_runs_status must reject invalid status")

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stderr}")
        for tbl in TABLES:
            _assert(not _table_exists(db_path, tbl), f"{tbl} remained after rollback")


def _test_orm_create_all_parity_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="wiki-art-auto-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.models import (  # noqa: E402
            AIAutomation,
            AdminUser,
            AutomationRun,
            Base,
            GeneratedArtifact,
            WikiPage,
        )

        engine = create_engine(db_url, future=True)
        try:
            if engine.dialect.name != "sqlite":
                raise SystemExit(9)
            Base.metadata.create_all(
                bind=engine,
                tables=[
                    AdminUser.__table__,
                    WikiPage.__table__,
                    GeneratedArtifact.__table__,
                    AIAutomation.__table__,
                    AutomationRun.__table__,
                ],
            )
        finally:
            engine.dispose()

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM tables failed: {mig.stderr}")
        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM tables failed: {rb.stderr}")
        for tbl in TABLES:
            _assert(not _table_exists(db_path, tbl), f"ORM rollback left {tbl}")


def main() -> int:
    _test_migrate_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_WIKI_ARTIFACTS_AUTOMATIONS_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
