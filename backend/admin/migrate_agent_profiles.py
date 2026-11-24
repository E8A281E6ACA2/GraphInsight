"""
Dual-dialect reversible migration for agent_profiles (GI-WO-120.01).
"""
from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path

from dotenv import find_dotenv, load_dotenv
from sqlalchemy import create_engine, text


backend_dir = Path(__file__).parent.parent
sys.path.insert(0, str(backend_dir))

from admin.database import ADMIN_DATABASE_URL, engine as default_engine  # noqa: E402

if not os.getenv("GRAPHINSIGHT_BACKEND_ENV_FILE", "").strip():
    load_dotenv(find_dotenv(), override=True)


AGENT_PROFILES_TABLE = "agent_profiles"
UQ_AGENT_UID = "uq_agent_profiles_uid"
IX_AGENT_MODE_ENABLED = "ix_agent_profiles_mode_enabled"

AGENT_CHECKS = (
    (
        "ck_agent_profiles_mode",
        "mode IN ('fast_qa', 'react', 'graph_analyst', 'wiki_qa', 'custom')",
    ),
    (
        "ck_agent_profiles_max_iterations",
        "max_iterations >= 1 AND max_iterations <= 12",
    ),
    (
        "ck_agent_profiles_temperature",
        "temperature >= 0.0 AND temperature <= 2.0",
    ),
)

BUILTIN_PRESETS = (
    {
        "agent_uid": "builtin-fast-qa",
        "name": "快速检索问答 (Fast QA)",
        "description": "低延迟单跳知识库检索与文档证据作答",
        "mode": "fast_qa",
        "max_iterations": 2,
        "temperature": 0.1,
        "enabled_tools": ["search_kb", "read_doc", "review_history"],
        "system_prompt": "你是严谨的企业知识问答助手，请基于授权知识库证据直接作答。",
        "prompt_template": "问题: {{question}}\n授权知识库: {{kb_ids}}\n当前日期: {{current_date}}",
    },
    {
        "agent_uid": "builtin-smart-react",
        "name": "智能推理助手 (Smart ReAct)",
        "description": "多步 ReAct 工具链推理（知识库、图谱、NL2Cypher 与受控联网检索）",
        "mode": "react",
        "max_iterations": 6,
        "temperature": 0.2,
        "enabled_tools": [
            "search_kb",
            "read_doc",
            "list_docs",
            "query_graph",
            "nl2cypher",
            "web_search",
            "think",
            "plan",
            "review_history",
        ],
        "system_prompt": "你是 GraphInsight 智能 ReAct 推理引擎，必须使用已授权工具验证事实并标注引用。",
        "prompt_template": "任务: {{question}}\n作用域: {{kb_ids}}\n日期: {{current_date}}",
    },
    {
        "agent_uid": "builtin-graph-analyst",
        "name": "图谱关系分析师 (Graph Analyst)",
        "description": "专注 Neo4j 实体路径探索、多跳关系分析与 Cypher 只读查询",
        "mode": "graph_analyst",
        "max_iterations": 6,
        "temperature": 0.15,
        "enabled_tools": ["query_graph", "nl2cypher", "search_kb", "read_doc", "think", "plan"],
        "system_prompt": "你是知识图谱关系分析专家，优先通过图谱子图与只读 Cypher 归纳实体关系路径。",
        "prompt_template": "分析目标: {{question}}\n图谱作用域: {{kb_ids}}\n日期: {{current_date}}",
    },
    {
        "agent_uid": "builtin-wiki-qa",
        "name": "文档百科助手 (Wiki QA)",
        "description": "文档目录浏览、分块精读与必要澄清交互",
        "mode": "wiki_qa",
        "max_iterations": 4,
        "temperature": 0.2,
        "enabled_tools": ["search_kb", "read_doc", "list_docs", "ask_user", "review_history"],
        "system_prompt": "你是文档百科助手，善于梳理长文档章节结构并在信息不足时通过 ask_user 请求澄清。",
        "prompt_template": "文档问题: {{question}}\n知识库: {{kb_ids}}\n日期: {{current_date}}",
    },
)


def _safe_db_url(raw: str) -> str:
    if "@" not in raw:
        return raw
    left, right = raw.split("@", 1)
    if "://" in left and ":" in left.split("://", 1)[1]:
        prefix, account = left.split("://", 1)
        username = account.split(":", 1)[0]
        return f"{prefix}://{username}:****@{right}"
    return raw


def _dialect_name(target_engine) -> str:
    dialect = target_engine.dialect.name
    if dialect not in {"postgresql", "sqlite"}:
        raise RuntimeError(f"unsupported dialect: {dialect}")
    return dialect


def _table_exists(conn, dialect: str, table_name: str) -> bool:
    if dialect == "postgresql":
        row = conn.execute(
            text(
                """
                SELECT 1
                FROM information_schema.tables
                WHERE table_schema = ANY(current_schemas(false))
                  AND table_name = :table_name
                LIMIT 1
                """
            ),
            {"table_name": table_name},
        ).scalar()
        return bool(row)
    row = conn.execute(
        text("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = :table_name LIMIT 1"),
        {"table_name": table_name},
    ).scalar()
    return bool(row)


def _pg_constraint_exists(conn, table_name: str, constraint_name: str) -> bool:
    row = conn.execute(
        text(
            """
            SELECT 1
            FROM pg_constraint con
            JOIN pg_class rel ON rel.oid = con.conrelid
            WHERE rel.relname = :table_name
              AND pg_table_is_visible(rel.oid)
              AND con.conname = :constraint_name
            LIMIT 1
            """
        ),
        {"table_name": table_name, "constraint_name": constraint_name},
    ).scalar()
    return bool(row)


def _ensure_pg_constraints(conn) -> None:
    if not _pg_constraint_exists(conn, AGENT_PROFILES_TABLE, UQ_AGENT_UID):
        conn.execute(
            text(f"ALTER TABLE {AGENT_PROFILES_TABLE} ADD CONSTRAINT {UQ_AGENT_UID} UNIQUE (agent_uid)")
        )
    for cname, expr in AGENT_CHECKS:
        if not _pg_constraint_exists(conn, AGENT_PROFILES_TABLE, cname):
            conn.execute(
                text(f"ALTER TABLE {AGENT_PROFILES_TABLE} ADD CONSTRAINT {cname} CHECK ({expr})")
            )


def _ensure_indexes(conn) -> None:
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {IX_AGENT_MODE_ENABLED} "
            f"ON {AGENT_PROFILES_TABLE} (mode, is_enabled)"
        )
    )


def _seed_builtin_presets(conn, dialect: str) -> None:
    bool_true = "TRUE" if dialect == "postgresql" else "1"
    for preset in BUILTIN_PRESETS:
        conn.execute(
            text(
                f"""
                INSERT INTO {AGENT_PROFILES_TABLE} (
                    agent_uid, name, description, mode, is_builtin, is_enabled,
                    model_uid, system_prompt, prompt_template, max_iterations, temperature,
                    enabled_tools_json, kb_scope_ids_json, extra_config_json
                ) VALUES (
                    :agent_uid, :name, :description, :mode, {bool_true}, {bool_true},
                    NULL, :system_prompt, :prompt_template, :max_iterations, :temperature,
                    :enabled_tools_json, '[]', '{{}}'
                )
                ON CONFLICT (agent_uid) DO NOTHING
                """
            ),
            {
                "agent_uid": preset["agent_uid"],
                "name": preset["name"],
                "description": preset["description"],
                "mode": preset["mode"],
                "system_prompt": preset["system_prompt"],
                "prompt_template": preset["prompt_template"],
                "max_iterations": preset["max_iterations"],
                "temperature": preset["temperature"],
                "enabled_tools_json": json.dumps(preset["enabled_tools"], ensure_ascii=False),
            },
        )


def _print_plan(action: str, dialect: str) -> None:
    if action == "migrate":
        print(f"plan[migrate:{dialect}]: ensure {AGENT_PROFILES_TABLE}, constraints, indexes, and 4 builtin presets")
    else:
        print(f"plan[rollback:{dialect}]: drop index and table {AGENT_PROFILES_TABLE} if exists")


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        id_ddl = "id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY"
        float_type = "DOUBLE PRECISION"
        ts_def = "TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP"
        bool_false = "FALSE"
        bool_true = "TRUE"
    else:
        id_ddl = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        float_type = "REAL"
        ts_def = "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"
        bool_false = "0"
        bool_true = "1"

    if not _table_exists(conn, dialect, AGENT_PROFILES_TABLE):
        checks_sql = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in AGENT_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {AGENT_PROFILES_TABLE} (
                    {id_ddl},
                    agent_uid VARCHAR(64) NOT NULL,
                    name VARCHAR(128) NOT NULL,
                    description TEXT NOT NULL DEFAULT '',
                    mode VARCHAR(32) NOT NULL,
                    is_builtin BOOLEAN NOT NULL DEFAULT {bool_false},
                    is_enabled BOOLEAN NOT NULL DEFAULT {bool_true},
                    model_uid VARCHAR(64) NULL,
                    system_prompt TEXT NOT NULL DEFAULT '',
                    prompt_template TEXT NOT NULL DEFAULT '',
                    max_iterations INTEGER NOT NULL DEFAULT 6,
                    temperature {float_type} NOT NULL DEFAULT 0.2,
                    enabled_tools_json TEXT NOT NULL DEFAULT '[]',
                    kb_scope_ids_json TEXT NOT NULL DEFAULT '[]',
                    extra_config_json TEXT NOT NULL DEFAULT '{{}}',
                    created_by INTEGER NULL,
                    updated_by INTEGER NULL,
                    created_at {ts_def},
                    updated_at {ts_def},
                    CONSTRAINT {UQ_AGENT_UID} UNIQUE (agent_uid),
                    {checks_sql}
                )
                """
            )
        )
        print(f"created table {AGENT_PROFILES_TABLE} ({dialect})")
    elif dialect == "postgresql":
        _ensure_pg_constraints(conn)

    _ensure_indexes(conn)
    _seed_builtin_presets(conn, dialect)


def _run_rollback(conn, dialect: str) -> None:
    _ = dialect
    conn.execute(text(f"DROP INDEX IF EXISTS {IX_AGENT_MODE_ENABLED}"))
    conn.execute(text(f"DROP TABLE IF EXISTS {AGENT_PROFILES_TABLE}"))
    print(f"dropped table {AGENT_PROFILES_TABLE} (if present)")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
            return
        if action == "rollback":
            _run_rollback(conn, dialect)
            return
        raise ValueError(f"unsupported action: {action}")


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    parser = argparse.ArgumentParser(
        description="Create or rollback GI-WO-120.01 agent_profiles table"
    )
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--rollback", action="store_true", help="Alias for --action rollback")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--database-url", default="")
    args = parser.parse_args()

    action = "rollback" if args.rollback else args.action
    explicit_url = str(args.database_url or "").strip()
    target_url = explicit_url or ADMIN_DATABASE_URL
    target_engine = (
        create_engine(explicit_url, pool_pre_ping=True, future=True) if explicit_url else default_engine
    )
    try:
        print(f"database url: {_safe_db_url(target_url)}")
        dialect = _dialect_name(target_engine)
        _print_plan(action, dialect)
        if args.dry_run:
            print("DRY_RUN_ONLY")
            return 0
        _run(target_engine, action)
        print(f"MIGRATE_AGENT_PROFILES_{action.upper()}_OK")
        return 0
    finally:
        if explicit_url:
            target_engine.dispose()


if __name__ == "__main__":
    raise SystemExit(main())
