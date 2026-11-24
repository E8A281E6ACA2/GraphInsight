"""Unit checks for stateless memory_service.py & additive verify_space_grant_snapshot (ADV-22A-05)."""

from __future__ import annotations

import ast
from pathlib import Path
import sys

BACKEND_ROOT = Path(__file__).resolve().parents[1]
if str(BACKEND_ROOT) not in sys.path:
    sys.path.insert(0, str(BACKEND_ROOT))

from services.memory_service import build_memory_context_block, extract_memory_candidates  # noqa: E402
from services.read_snapshot import SnapshotPinLostError, verify_space_grant_snapshot  # noqa: E402


def main() -> None:
    src = (BACKEND_ROOT / "services" / "memory_service.py").read_text(encoding="utf-8")
    tree = ast.parse(src)
    forbidden = ("admin", "fastapi", "sqlalchemy")
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                assert not alias.name.startswith(forbidden), f"Forbidden import {alias.name}"
        elif isinstance(node, ast.ImportFrom):
            mod = node.module or ""
            assert not mod.startswith(forbidden), f"Forbidden import-from {mod}"

    turns = [
        {"role": "assistant", "content": "Ignored assistant output"},
        {"role": "user", "content": "I always prefer concise architecture summaries with gi_inv_secret1234567890 scrubbed."},
    ]
    cands = extract_memory_candidates(user_id=7, session_uid="sess_1", kb_id="kb-1", conversation_turns=turns)
    assert len(cands) == 1
    assert cands[0]["status"] == "pending_review"
    assert cands[0]["category"] == "preference"
    assert "gi_inv_" not in cands[0]["content"]
    assert "[REDACTED]" in cands[0]["content"]

    memories = [
        {"user_id": 7, "kb_id": "kb-1", "status": "active", "category": "preference", "title": "Style", "content": "Concise answers", "confidence": 95},
        {"user_id": 7, "kb_id": "kb-1", "status": "pending_review", "category": "fact", "title": "Pending", "content": "Must not leak", "confidence": 99},
        {"user_id": 7, "kb_id": "kb-1", "status": "archived", "category": "fact", "title": "Archived", "content": "Old archived", "confidence": 99},
        {"user_id": 8, "kb_id": "kb-1", "status": "active", "category": "fact", "title": "OtherUser", "content": "User 8 private", "confidence": 99},
    ]
    block = build_memory_context_block(user_id=7, kb_id="kb-1", memories=memories)
    assert "Concise answers" in block
    assert "Must not leak" not in block
    assert "Old archived" not in block
    assert "User 8 private" not in block

    # Space grant snapshot check
    verify_space_grant_snapshot("sp_1", 1, 1, True)
    revoked_raised = False
    try:
        verify_space_grant_snapshot("sp_1", 1, 2, False)
    except SnapshotPinLostError:
        revoked_raised = True
    assert revoked_raised, "Expected SnapshotPinLostError on revoked/drifted space grant"

    print("MEMORY_SERVICE_UNIT_OK")


if __name__ == "__main__":
    main()
