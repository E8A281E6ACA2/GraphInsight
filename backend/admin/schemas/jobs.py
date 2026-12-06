"""
任务中心 Schema
"""
from __future__ import annotations

from datetime import datetime
from typing import Any, Dict, List, Literal, Optional
from pydantic import BaseModel, Field


JobType = Literal["build_graph", "clear_kb", "reindex", "reindex_chunks", "import_mineru_bundle"]
JobStatus = Literal["pending", "running", "succeeded", "failed", "cancelled"]
JobTargetState = Literal["pending", "running", "succeeded", "failed", "cancelled"]


class JobCreateRequest(BaseModel):
    tenant_id: Optional[str] = None
    project_id: Optional[str] = None
    kb_id: Optional[str] = None
    payload: Dict[str, Any] = Field(default_factory=dict)
    max_retries: int = Field(default=3, ge=0, le=10)


class JobTargetItem(BaseModel):
    id: int
    job_id: int
    kb_id: str
    doc_id: str
    state: JobTargetState
    claim_epoch: int = 0
    attempt: int = 0
    claimed_by: Optional[str] = None
    claim_expires_at: Optional[datetime] = None
    last_heartbeat_at: Optional[datetime] = None
    source_version: Optional[int] = None
    delete_epoch: Optional[int] = None
    expected_current_version: Optional[int] = None
    publication_ref: Optional[str] = None
    no_op: bool = False
    result: Optional[Dict[str, Any]] = None
    error_message: Optional[str] = None
    started_at: Optional[datetime] = None
    finished_at: Optional[datetime] = None
    created_at: Optional[datetime] = None
    updated_at: Optional[datetime] = None


class JobTargetSummary(BaseModel):
    total: int = 0
    pending: int = 0
    running: int = 0
    succeeded: int = 0
    failed: int = 0
    cancelled: int = 0
    no_op: int = 0
    outcome: str = "in_progress"
    pending_ids: List[str] = Field(default_factory=list)
    running_ids: List[str] = Field(default_factory=list)
    succeeded_ids: List[str] = Field(default_factory=list)
    failed_ids: List[str] = Field(default_factory=list)
    cancelled_ids: List[str] = Field(default_factory=list)
    skipped_noop_ids: List[str] = Field(default_factory=list)


class JobItem(BaseModel):
    id: int
    job_type: JobType
    status: JobStatus
    tenant_id: Optional[str] = None
    project_id: Optional[str] = None
    kb_id: Optional[str] = None
    payload: Dict[str, Any] = Field(default_factory=dict)
    result: Optional[Dict[str, Any]] = None
    error_message: Optional[str] = None
    retry_count: int = 0
    max_retries: int = 3
    requested_by: Optional[int] = None
    trace_id: Optional[str] = None
    targets_hash: Optional[str] = None
    claim_epoch: int = 0
    run_round: int = 1
    version: int = 1
    cancel_requested: bool = False
    targets: Optional[List[JobTargetItem]] = None
    target_summary: Optional[JobTargetSummary] = None
    started_at: Optional[datetime] = None
    finished_at: Optional[datetime] = None
    created_at: datetime
    updated_at: Optional[datetime] = None


class JobQuery(BaseModel):
    job_type: Optional[JobType] = None
    status: Optional[JobStatus] = None
    tenant_id: Optional[str] = None
    project_id: Optional[str] = None
    kb_id: Optional[str] = None
    page: int = Field(default=1, ge=1)
    page_size: int = Field(default=20, ge=1, le=200)
