#!/usr/bin/env python3
"""Run database migration rollback smoke coverage."""
from __future__ import annotations

import subprocess
import sys
import time
from dataclasses import dataclass
from pathlib import Path


TESTS_DIR = Path(__file__).resolve().parent


@dataclass(frozen=True)
class SmokeCase:
    name: str
    script: str
    timeout_seconds: int


CASES: tuple[SmokeCase, ...] = (
    SmokeCase("migrate_job_worker_lease", "check_migrate_job_worker_lease_rollback_unit.py", 120),
    SmokeCase("migrate_admin_log_audit_fields", "check_migrate_admin_log_audit_fields_rollback_unit.py", 120),
    SmokeCase("migrate_add_login_count", "check_migrate_add_login_count_rollback_unit.py", 120),
    SmokeCase("migrate_add_preferred_home_path", "check_migrate_add_preferred_home_path_rollback_unit.py", 120),
    SmokeCase("migrate_add_is_encrypted", "check_migrate_add_is_encrypted_rollback_unit.py", 120),
    SmokeCase("migrate_rbac_core", "check_migrate_rbac_core_rollback_unit.py", 120),
    SmokeCase("migrate_jobs_table", "check_migrate_jobs_table_rollback_unit.py", 120),
    SmokeCase("migrate_qa_traces_table", "check_migrate_qa_traces_table_rollback_unit.py", 120),
    SmokeCase("migrate_add_auth_version", "check_migrate_add_auth_version_rollback_unit.py", 120),
    SmokeCase("migrate_add_job_auth_version", "check_migrate_add_job_auth_version_rollback_unit.py", 120),
    SmokeCase("migrate_document_upload_staging", "check_migrate_document_upload_staging_rollback_unit.py", 120),
    SmokeCase("migrate_job_fencing_epoch", "check_migrate_job_fencing_epoch_rollback_unit.py", 120),
    SmokeCase("migrate_publication_and_gc", "check_migrate_publication_and_gc_rollback_unit.py", 120),
    SmokeCase("migrate_generations_and_streams", "check_migrate_generations_and_streams_rollback_unit.py", 120),
    SmokeCase("migrate_audit_event_ledger", "check_migrate_audit_event_ledger_rollback_unit.py", 120),
    SmokeCase("migrate_ops_control_plane", "check_migrate_ops_control_plane_rollback_unit.py", 120),
    SmokeCase("migrate_model_registry", "check_migrate_model_registry_rollback_unit.py", 120),
    SmokeCase("migrate_chat_sessions", "check_migrate_chat_sessions_rollback_unit.py", 120),
    SmokeCase("migrate_agent_profiles", "check_migrate_agent_profiles_rollback_unit.py", 120),
    SmokeCase("migrate_parent_child_chunks", "check_migrate_parent_child_chunks_rollback_unit.py", 120),
    SmokeCase("migrate_mcp_registry", "check_migrate_mcp_registry_rollback_unit.py", 120),
    SmokeCase("migrate_api_keys_and_embed", "check_migrate_api_keys_and_embed_rollback_unit.py", 120),
    SmokeCase("migrate_im_channels", "check_migrate_im_channels_rollback_unit.py", 120),
    SmokeCase("migrate_wiki_artifacts_automations", "check_migrate_wiki_artifacts_automations_rollback_unit.py", 120),
    SmokeCase("migrate_spaces_and_memory", "check_migrate_spaces_and_memory_rollback_unit.py", 120),
    SmokeCase("migrate_parser_engines", "check_migrate_parser_engines_rollback_unit.py", 120),
    SmokeCase("migrate_license_state", "check_migrate_license_state_rollback_unit.py", 120),
    SmokeCase("migrate_branding_config", "check_migrate_branding_config_rollback_unit.py", 120),
    SmokeCase("migrate_chunk_overrides", "check_migrate_chunk_overrides_rollback_unit.py", 120),
)


def _run_case(case: SmokeCase) -> tuple[bool, float, str]:
    started = time.perf_counter()
    proc = subprocess.run(  # noqa: S603
        [sys.executable, str(TESTS_DIR / case.script)],
        cwd=str(TESTS_DIR.parent.parent),
        capture_output=True,
        text=True,
        timeout=case.timeout_seconds,
        check=False,
    )
    duration = time.perf_counter() - started
    output = (proc.stdout or "").strip()
    err = (proc.stderr or "").strip()
    combined = output
    if err:
        combined = f"{combined}\n[stderr]\n{err}".strip()
    return proc.returncode == 0, duration, combined


def main() -> int:
    failed = 0
    for case in CASES:
        print("=" * 72)
        print(f"CASE {case.name}")
        try:
            success, duration, output = _run_case(case)
        except subprocess.TimeoutExpired:
            failed += 1
            print(f"[FAIL] {case.name} timeout>{case.timeout_seconds}s")
            continue

        print(output[:12000] if output else "(no output)")
        print(f"[{'OK' if success else 'FAIL'}] {case.name} duration={duration:.1f}s")
        if not success:
            failed += 1

    print("=" * 72)
    print(f"SUMMARY total={len(CASES)} failed={failed}")
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
