"""
数据库迁移脚本：添加或回滚 admin_users.auth_version 字段。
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


CONSTRAINT_NAME = "chk_admin_users_auth_version_positive"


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


def _column_exists(conn) -> bool:
    dialect = _dialect_name()
    if dialect == "postgresql":
        row = conn.execute(
            text(
                """
                SELECT 1
                FROM information_schema.columns
                WHERE table_schema = ANY(current_schemas(false))
                  AND table_name = 'admin_users'
                  AND column_name = 'auth_version'
                LIMIT 1
                """
            )
        ).scalar()
        return bool(row)
    rows = conn.execute(text("PRAGMA table_info(admin_users)")).fetchall()
    return any(str(row[1]) == "auth_version" for row in rows)


def _pg_constraint_exists(conn) -> bool:
    row = conn.execute(
        text(
            """
            SELECT 1
            FROM pg_constraint con
            JOIN pg_class rel ON rel.oid = con.conrelid
            WHERE rel.relname = 'admin_users'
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
        print("- ensure column admin_users.auth_version BIGINT NOT NULL DEFAULT 1")
        print("- normalize NULL or < 1 auth_version values to 1")
        if dialect == "postgresql":
            print(f"- ensure constraint {CONSTRAINT_NAME} CHECK (auth_version >= 1)")
        else:
            print("- ensure inline CHECK (auth_version >= 1) on new SQLite column")
        return
    if dialect == "postgresql":
        print(f"- drop constraint {CONSTRAINT_NAME} if present")
    print("- drop column admin_users.auth_version if present")


def _run(action: str) -> None:
    dialect = _dialect_name()
    with engine.begin() as conn:
        if action == "migrate":
            if not _column_exists(conn):
                if dialect == "postgresql":
                    conn.execute(
                        text(
                            "ALTER TABLE admin_users "
                            "ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1"
                        )
                    )
                else:
                    conn.execute(
                        text(
                            "ALTER TABLE admin_users "
                            "ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1 CHECK (auth_version >= 1)"
                        )
                    )
                print("✓ added column admin_users.auth_version")
            else:
                print("✓ admin_users.auth_version already exists")

            conn.execute(
                text(
                    "UPDATE admin_users SET auth_version = 1 "
                    "WHERE auth_version IS NULL OR auth_version < 1"
                )
            )
            if dialect == "postgresql":
                if not _pg_constraint_exists(conn):
                    conn.execute(
                        text(
                            f"ALTER TABLE admin_users ADD CONSTRAINT {CONSTRAINT_NAME} "
                            "CHECK (auth_version >= 1)"
                        )
                    )
                    print(f"✓ added constraint {CONSTRAINT_NAME}")
                else:
                    print(f"✓ constraint {CONSTRAINT_NAME} already exists")
            return

        if action == "rollback":
            if dialect == "postgresql" and _pg_constraint_exists(conn):
                conn.execute(
                    text(
                        f"ALTER TABLE admin_users DROP CONSTRAINT IF EXISTS {CONSTRAINT_NAME}"
                    )
                )
                print(f"✓ dropped constraint {CONSTRAINT_NAME}")
            if not _column_exists(conn):
                print("✓ admin_users.auth_version already absent")
                return
            conn.execute(text("ALTER TABLE admin_users DROP COLUMN auth_version"))
            print("✓ dropped column admin_users.auth_version")
            return

    raise RuntimeError(f"unsupported action: {action}")


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Migrate or rollback admin_users.auth_version")
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--dry-run", action="store_true")
    return parser.parse_args()


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    args = parse_args()
    dialect = _dialect_name()
    print("=" * 60)
    print("GraphInsight admin_users auth_version migration")
    print("=" * 60)
    print(f"数据库: {_safe_db_url(os.getenv('ADMIN_DATABASE_URL', ADMIN_DATABASE_URL))}")
    print(f"方言: {dialect}")
    _print_plan(args.action, dialect)
    if args.dry_run:
        print("✓ dry-run completed, database not modified")
        return 0
    _run(args.action)
    print(f"✓ admin_users auth_version {args.action} completed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
