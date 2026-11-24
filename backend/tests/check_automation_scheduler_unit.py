"""Unit checks for stateless backend/services/automation_scheduler.py (ADV-21A-05)."""

from __future__ import annotations

import ast
from datetime import datetime, timezone
from pathlib import Path
import sys

BACKEND_ROOT = Path(__file__).resolve().parents[1]
if str(BACKEND_ROOT) not in sys.path:
    sys.path.insert(0, str(BACKEND_ROOT))

from services.automation_scheduler import evaluate_automation_dispatch, parse_schedule_due  # noqa: E402


def main() -> None:
    src = (BACKEND_ROOT / "services" / "automation_scheduler.py").read_text(encoding="utf-8")
    tree = ast.parse(src)
    forbidden = ("admin", "fastapi", "sqlalchemy")
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                assert not alias.name.startswith(forbidden), f"Forbidden import {alias.name}"
        elif isinstance(node, ast.ImportFrom):
            mod = node.module or ""
            assert not mod.startswith(forbidden), f"Forbidden import-from {mod}"

    now = datetime(2026, 11, 24, 9, 0, 0, tzinfo=timezone.utc)
    due, reason = parse_schedule_due("cron", "0 9 * * *", last_run_at=None, now=now)
    assert due is True and reason == "cron_due"

    due_same_min, _ = parse_schedule_due("cron", "0 9 * * *", last_run_at="2026-11-24T09:00:00Z", now=now)
    assert due_same_min is False

    auto = {
        "automation_uid": "auto_1",
        "schedule_type": "cron",
        "schedule_expr": "0 9 * * *",
        "is_enabled": True,
        "has_write_actions": True,
        "requires_hitl_approval": False,
    }

    # Write freeze skips cleanly
    frozen_res = evaluate_automation_dispatch(auto, ops_status={"write_freeze": True}, now=now)
    assert frozen_res["should_dispatch"] is False
    assert frozen_res["skip_reason"] == "skipped_write_freeze"

    # Active lease skips cleanly
    lease_res = evaluate_automation_dispatch(
        auto,
        ops_status={"write_freeze": False},
        active_lease={"lease_expires_at": "2026-11-24T09:05:00Z"},
        now=now,
    )
    assert lease_res["should_dispatch"] is False
    assert lease_res["skip_reason"] == "lease_held"

    # Normal due write automation forces HITL pending_approval
    ok_res = evaluate_automation_dispatch(auto, ops_status={"write_freeze": False}, now=now)
    assert ok_res["should_dispatch"] is True
    assert ok_res["requires_hitl_approval"] is True
    assert ok_res["initial_run_status"] == "pending_approval"

    print("AUTOMATION_SCHEDULER_UNIT_OK")


if __name__ == "__main__":
    main()
