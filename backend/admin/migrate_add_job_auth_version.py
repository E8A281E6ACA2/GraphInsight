"""
数据库迁移脚本：添加或回滚 admin_jobs.requested_auth_version 与 admin_jobs.execution_plane 字段。
"""
from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

from dotenv import find_dotenv, load_dotenv
from sqlalchemy import text


backend_dir = Path(__file__).parent.parent
sys.path.insert(0, str(backend_dir))

from admin.database import ADMIN_DATABASE_URL, engine  # noqa: E402

if not os.getenv("GRAPHINSIGHT_BACKEND_ENV_FILE", "").strip():
    load_dotenv(find_dotenv(), override=True)


CONSTRAINT_NAME = "chk_admin_jobs_execution_plane"


def _safe_db_url(raw: str) -> str:
    if "@" not in raw:
        return raw
    left, right = raw.split("@", 1)
    if "://" in left and ":" in left.split("://", 1)[1]:
        prefix, account = left.split("://", 1)
        username = account.split(":", 1)[0]
        return f"{prefix}://{username}:****@{right}"
    return raw


def _dialect_name() -> str:
    dialect = engine.dialect.name
    if dialect not in {"postgresql", "sqlite"}:
        raise RuntimeError(f"unsupported dialect: {dialect}")
    return dialect


def _columns(conn) -> set[str]:
    dialect = _dialect_name()
    if dialect == "postgresql":
        rows = conn.execute(
            text(
                """
                SELECT column_name
                FROM information_schema.columns
                WHERE table_schema = ANY(current_schemas(false))
                  AND table_name = 'admin_jobs'
                """
            )
        ).fetchall()
        return {str(row[0]) for row in rows}
    rows = conn.execute(text("PRAGMA table_info(admin_jobs)")).fetchall()
    return {str(row[1]) for row in rows}


def _pg_constraint_exists(conn) -> bool:
    row = conn.execute(
        text(
            """
            SELECT 1
            FROM pg_constraint con
            JOIN pg_class rel ON rel.oid = con.conrelid
            WHERE rel.relname = 'admin_jobs'
              AND pg_table_is_visible(rel.oid)
              AND con.conname = :constraint_name
            LIMIT 1
            """
        ),
        {"constraint_name": CONSTRAINT_NAME},
    ).scalar()
    return bool(row)


def _print_plan(action: str, dialect: str) -> None:
    print("-" * 60)
    print(f"计划动作: {action} (dialect={dialect})")
    if action == "migrate":
        print("- ensure column admin_jobs.requested_auth_version BIGINT NULL")
        print("- ensure column admin_jobs.execution_plane VARCHAR(20) NOT NULL DEFAULT 'user'")
        print("- normalize blank/NULL execution_plane values to 'user'")
        if dialect == "postgresql":
            print(f"- ensure constraint {CONSTRAINT_NAME} CHECK (execution_plane IN ('user', 'system'))")
        else:
            print("- ensure inline CHECK (execution_plane IN ('user', 'system')) on SQLite column")
        return
    if dialect == "postgresql":
        print(f"- drop constraint {CONSTRAINT_NAME} if present")
    print("- drop column admin_jobs.execution_plane if present")
    print("- drop column admin_jobs.requested_auth_version if present")


def _run(action: str) -> None:
    dialect = _dialect_name()
    with engine.begin() as conn:
        cols = _columns(conn)
        if action == "migrate":
            if "requested_auth_version" not in cols:
                conn.execute(text("ALTER TABLE admin_jobs ADD COLUMN requested_auth_version BIGINT NULL"))
                print("✓ added column admin_jobs.requested_auth_version")
            else:
                print("✓ admin_jobs.requested_auth_version already exists")

            if "execution_plane" not in cols:
                if dialect == "postgresql":
                    conn.execute(
                        text(
                            "ALTER TABLE admin_jobs "
                            "ADD COLUMN execution_plane VARCHAR(20) NOT NULL DEFAULT 'user'"
                        )
                    )
                else:
                    conn.execute(
                        text(
                            "ALTER TABLE admin_jobs "
                            "ADD COLUMN execution_plane VARCHAR(20) NOT NULL DEFAULT 'user' "
                            "CHECK (execution_plane IN ('user', 'system'))"
                        )
                    )
                print("✓ added column admin_jobs.execution_plane")
            else:
                print("✓ admin_jobs.execution_plane already exists")

            conn.execute(
                text(
                    "UPDATE admin_jobs SET execution_plane = 'user' "
                    "WHERE execution_plane IS NULL OR TRIM(execution_plane) = ''"
                )
            )
            if dialect == "postgresql":
                if not _pg_constraint_exists(conn):
                    conn.execute(
                        text(
                            f"ALTER TABLE admin_jobs ADD CONSTRAINT {CONSTRAINT_NAME} "
                            "CHECK (execution_plane IN ('user', 'system'))"
                        )
                    )
                    print(f"✓ added constraint {CONSTRAINT_NAME}")
                else:
                    print(f"✓ constraint {CONSTRAINT_NAME} already exists")
            return

        if action == "rollback":
            if dialect == "postgresql" and _pg_constraint_exists(conn):
                conn.execute(text(f"ALTER TABLE admin_jobs DROP CONSTRAINT IF EXISTS {CONSTRAINT_NAME}"))
                print(f"✓ dropped constraint {CONSTRAINT_NAME}")
            if "execution_plane" in cols:
                conn.execute(text("ALTER TABLE admin_jobs DROP COLUMN execution_plane"))
                print("✓ dropped column admin_jobs.execution_plane")
            else:
                print("✓ admin_jobs.execution_plane already absent")
            if "requested_auth_version" in cols:
                conn.execute(text("ALTER TABLE admin_jobs DROP COLUMN requested_auth_version"))
                print("✓ dropped column admin_jobs.requested_auth_version")
            else:
                print("✓ admin_jobs.requested_auth_version already absent")
            return

        raise ValueError(f"unsupported action: {action}")


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    parser = argparse.ArgumentParser(description="Add or rollback admin_jobs delegation columns")
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    print(f"数据库 URL: {_safe_db_url(ADMIN_DATABASE_URL)}")
    dialect = _dialect_name()
    _print_plan(args.action, dialect)
    if args.dry_run:
        print("DRY_RUN_ONLY")
        return 0

    _run(args.action)
    print(f"MIGRATE_JOB_AUTH_VERSION_{args.action.upper()}_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
