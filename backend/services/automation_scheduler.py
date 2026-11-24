"""Stateless AI Automation schedule evaluator (Stage 21, GI-WO-130.03).

Contract & ADV-21A-05:
- Zero database/ORM/FastAPI imports (pure standard library only).
- Evaluates cron/interval/manual due status cleanly.
- Enforces write_freeze skip and HITL gating for write-capable automations.
"""

from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Any, Dict, Optional, Tuple


def _coerce_utc(value: Any) -> Optional[datetime]:
    if value is None:
        return None
    if isinstance(value, datetime):
        return value.astimezone(timezone.utc) if value.tzinfo else value.replace(tzinfo=timezone.utc)
    if isinstance(value, str) and value.strip():
        txt = value.strip().replace("Z", "+00:00")
        dt = datetime.fromisoformat(txt)
        return dt.astimezone(timezone.utc) if dt.tzinfo else dt.replace(tzinfo=timezone.utc)
    return None


def _match_cron_field(expr: str, current: int, minimum: int, maximum: int) -> bool:
    expr = expr.strip()
    if expr == "*":
        return True
    for part in expr.split(","):
        part = part.strip()
        if not part:
            continue
        if part.startswith("*/"):
            step = int(part[2:])
            if step <= 0:
                raise ValueError("cron step must be positive")
            if (current - minimum) % step == 0:
                return True
        elif "-" in part:
            lo_s, hi_s = part.split("-", 1)
            lo, hi = int(lo_s), int(hi_s)
            if lo <= current <= hi and minimum <= current <= maximum:
                return True
        else:
            if int(part) == current:
                return True
    return False


def _parse_interval_seconds(expr: str) -> int:
    raw = (expr or "").strip().lower()
    if not raw:
        raise ValueError("interval expression is required")
    if raw.endswith("s"):
        return max(1, int(raw[:-1]))
    if raw.endswith("m"):
        return max(1, int(raw[:-1]) * 60)
    if raw.endswith("h"):
        return max(1, int(raw[:-1]) * 3600)
    if raw.endswith("d"):
        return max(1, int(raw[:-1]) * 86400)
    return max(1, int(raw))


def parse_schedule_due(
    schedule_type: str,
    schedule_expr: str,
    last_run_at: Any = None,
    now: Optional[datetime] = None,
) -> Tuple[bool, str]:
    """Return (is_due, reason) for cron / interval / manual schedules."""
    stype = (schedule_type or "").strip().lower()
    cur = _coerce_utc(now) or datetime.now(timezone.utc)
    last_dt = _coerce_utc(last_run_at)

    if stype == "manual":
        return False, "manual_trigger_only"

    if stype == "interval":
        seconds = _parse_interval_seconds(schedule_expr)
        if last_dt is None:
            return True, "never_run_interval_due"
        if cur - last_dt >= timedelta(seconds=seconds):
            return True, "interval_elapsed"
        return False, "interval_not_elapsed"

    if stype == "cron":
        fields = (schedule_expr or "").strip().split()
        if len(fields) != 5:
            raise ValueError("cron expression must have 5 fields")
        min_f, hour_f, dom_f, mon_f, dow_f = fields
        # Python weekday(): Monday=0..Sunday=6 -> POSIX cron Sunday=0..Saturday=6
        cron_dow = (cur.weekday() + 1) % 7
        matched = (
            _match_cron_field(min_f, cur.minute, 0, 59)
            and _match_cron_field(hour_f, cur.hour, 0, 23)
            and _match_cron_field(dom_f, cur.day, 1, 31)
            and _match_cron_field(mon_f, cur.month, 1, 12)
            and _match_cron_field(dow_f, cron_dow, 0, 6)
        )
        if not matched:
            return False, "cron_window_not_matched"
        if last_dt is not None and last_dt.replace(second=0, microsecond=0) >= cur.replace(second=0, microsecond=0):
            return False, "already_ran_this_minute"
        return True, "cron_due"

    raise ValueError(f"unsupported schedule_type: {schedule_type}")


def evaluate_automation_dispatch(
    automation: Dict[str, Any],
    ops_status: Optional[Dict[str, Any]] = None,
    active_lease: Optional[Dict[str, Any]] = None,
    now: Optional[datetime] = None,
) -> Dict[str, Any]:
    """Evaluate whether a scheduled automation should dispatch, skip, or gate behind HITL."""
    cur = _coerce_utc(now) or datetime.now(timezone.utc)
    has_write = bool(automation.get("has_write_actions"))
    requires_hitl = bool(automation.get("requires_hitl_approval")) or has_write

    if not bool(automation.get("is_enabled", True)):
        return {
            "should_dispatch": False,
            "skip_reason": "disabled",
            "requires_hitl_approval": requires_hitl,
        }

    if ops_status and bool(ops_status.get("write_freeze")):
        return {
            "should_dispatch": False,
            "skip_reason": "skipped_write_freeze",
            "requires_hitl_approval": requires_hitl,
        }

    if active_lease:
        lease_exp = _coerce_utc(active_lease.get("lease_expires_at"))
        if lease_exp is not None and lease_exp > cur:
            return {
                "should_dispatch": False,
                "skip_reason": "lease_held",
                "requires_hitl_approval": requires_hitl,
            }

    is_due, reason = parse_schedule_due(
        str(automation.get("schedule_type") or "manual"),
        str(automation.get("schedule_expr") or ""),
        automation.get("last_run_at"),
        now=cur,
    )
    if not is_due:
        return {
            "should_dispatch": False,
            "skip_reason": reason,
            "requires_hitl_approval": requires_hitl,
        }

    return {
        "should_dispatch": True,
        "skip_reason": "",
        "requires_hitl_approval": requires_hitl,
        "initial_run_status": "pending_approval" if requires_hitl else "running",
    }
