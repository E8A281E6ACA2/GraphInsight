"""
管理系统数据模型
"""
from sqlalchemy import (
    Column,
    Integer,
    BigInteger,
    String,
    Boolean,
    Float,
    Text,
    DateTime,
    ForeignKey,
    CheckConstraint,
    UniqueConstraint,
    Index,
)
from sqlalchemy import text
from sqlalchemy.sql import func
from .database import Base


class AdminUser(Base):
    """管理员用户表 - 所有注册用户都是管理员"""
    __tablename__ = "admin_users"

    id = Column(Integer, primary_key=True, index=True)
    username = Column(String(50), unique=True, nullable=False, index=True)
    password_hash = Column(String(255), nullable=False)
    email = Column(String(100), unique=True, nullable=False, index=True)

    # 基础信息
    full_name = Column(String(100))
    avatar = Column(String(255))  # 头像URL
    phone = Column(String(20))
    department = Column(String(100))
    preferred_home_path = Column(String(64), default="/admin/dashboard")

    # 状态
    is_active = Column(Boolean, default=True)
    # 令牌吊销代际版本（N-040.02，无二级索引以保留 SQLite 回滚能力）
    auth_version = Column(BigInteger, nullable=False, default=1, server_default="1")

    # 登录信息
    last_login = Column(DateTime(timezone=True))
    last_login_ip = Column(String(45))  # 支持IPv6
    login_count = Column(Integer, default=0)

    # 时间戳
    created_at = Column(DateTime(timezone=True), server_default=func.now())
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        CheckConstraint("auth_version >= 1", name="chk_admin_users_auth_version_positive"),
    )


class AdminConfig(Base):
    """配置表"""
    __tablename__ = "admin_configs"

    id = Column(Integer, primary_key=True, index=True)
    category = Column(String(50), nullable=False, index=True)
    key = Column(String(100), nullable=False)
    value = Column(Text, nullable=False)
    description = Column(Text)
    is_sensitive = Column(Boolean, default=False)
    is_encrypted = Column(Boolean, default=False)  # 新增：是否加密
    updated_by = Column(Integer, ForeignKey("admin_users.id"))
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), onupdate=func.now())
    version = Column(Integer, default=1)  # 新增：版本号

    __table_args__ = (
        UniqueConstraint("category", "key", name="uq_admin_config_category_key"),
        {'sqlite_autoincrement': True},
    )


class AdminLog(Base):
    """操作日志表"""
    __tablename__ = "admin_logs"

    id = Column(Integer, primary_key=True, index=True)
    user_id = Column(Integer, ForeignKey("admin_users.id"))
    operator_id = Column(Integer, ForeignKey("admin_users.id"), index=True)
    tenant_id = Column(String(100), index=True)
    project_id = Column(String(100), index=True)
    kb_id = Column(String(100), index=True)
    trace_id = Column(String(100), index=True)
    action = Column(String(100), nullable=False, index=True)
    resource = Column(String(100), index=True)
    resource_id = Column(String(100))  # 新增：资源ID
    details = Column(Text)
    ip_address = Column(String(50))
    user_agent = Column(String(500))  # 新增：User Agent
    status = Column(String(20), default="success", index=True)  # 新增：状态
    error_message = Column(Text)  # 新增：错误信息
    created_at = Column(DateTime(timezone=True), server_default=func.now(), index=True)


class AdminRole(Base):
    """角色表"""
    __tablename__ = "admin_roles"

    id = Column(Integer, primary_key=True, index=True)
    name = Column(String(50), unique=True, nullable=False, index=True)
    description = Column(Text)
    is_system = Column(Boolean, default=True, nullable=False)
    created_at = Column(DateTime(timezone=True), server_default=func.now())
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), onupdate=func.now())


class AdminPermission(Base):
    """权限表"""
    __tablename__ = "admin_permissions"

    id = Column(Integer, primary_key=True, index=True)
    code = Column(String(100), unique=True, nullable=False, index=True)
    resource_type = Column(String(50), nullable=False, index=True)
    action = Column(String(50), nullable=False, index=True)
    description = Column(Text)
    created_at = Column(DateTime(timezone=True), server_default=func.now())


class AdminRolePermission(Base):
    """角色权限关联表"""
    __tablename__ = "admin_role_permissions"

    id = Column(Integer, primary_key=True, index=True)
    role_id = Column(Integer, ForeignKey("admin_roles.id", ondelete="CASCADE"), nullable=False)
    permission_id = Column(Integer, ForeignKey("admin_permissions.id", ondelete="CASCADE"), nullable=False)
    created_at = Column(DateTime(timezone=True), server_default=func.now())

    __table_args__ = (
        UniqueConstraint("role_id", "permission_id", name="uq_admin_role_permission"),
    )


class AdminUserRoleBinding(Base):
    """用户角色绑定（支持资源作用域）"""
    __tablename__ = "admin_user_role_bindings"

    id = Column(Integer, primary_key=True, index=True)
    user_id = Column(Integer, ForeignKey("admin_users.id", ondelete="CASCADE"), nullable=False, index=True)
    role_id = Column(Integer, ForeignKey("admin_roles.id", ondelete="CASCADE"), nullable=False, index=True)
    scope_type = Column(String(20), nullable=False, default="global", index=True)  # global/tenant/project/kb
    tenant_id = Column(String(100), nullable=True, index=True)
    project_id = Column(String(100), nullable=True, index=True)
    kb_id = Column(String(100), nullable=True, index=True)
    expires_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(Integer, ForeignKey("admin_users.id"), nullable=True)
    created_at = Column(DateTime(timezone=True), server_default=func.now())

    __table_args__ = (
        UniqueConstraint(
            "user_id",
            "role_id",
            "scope_type",
            "tenant_id",
            "project_id",
            "kb_id",
            name="uq_admin_user_role_scope",
        ),
        Index("idx_admin_user_role_expire", "user_id", "expires_at"),
    )


class AdminJob(Base):
    """后台任务表"""
    __tablename__ = "admin_jobs"

    id = Column(Integer, primary_key=True, index=True)
    job_type = Column(String(50), nullable=False, index=True)  # build_graph/clear_kb/reindex/reindex_chunks
    status = Column(String(20), nullable=False, default="pending", index=True)
    tenant_id = Column(String(100), nullable=True, index=True)
    project_id = Column(String(100), nullable=True, index=True)
    kb_id = Column(String(100), nullable=True, index=True)
    payload = Column(Text)
    result = Column(Text)
    error_message = Column(Text)
    # §16.3 幂等去重键（admin/migrate_jobs_targets_hash.py 建的列 + 部分唯一索引
    # uq_admin_jobs_targets_hash）。这里补的是 ORM 与已迁移库结构的对齐，不是新增迁移：
    # 缺这一列时 ORM 读出的行没有 targets_hash，任务中心无法判断"同批 targets 已在排队"。
    # 不写 index=True：§16.3 唯一的索引是那条部分唯一索引（迁移脚本用原生 SQL 建），
    # ORM 再声明单列索引会让 create_all 出的库多出一个已迁移库没有的 ix_admin_jobs_targets_hash，
    # 而 SQLite 的 ALTER TABLE ... DROP COLUMN 在列仍被索引引用时直接报错，把迁移回滚堵死。
    targets_hash = Column(String(64), nullable=True)
    retry_count = Column(Integer, nullable=False, default=0)
    max_retries = Column(Integer, nullable=False, default=3)
    requested_by = Column(Integer, ForeignKey("admin_users.id"), nullable=True, index=True)
    requested_auth_version = Column(BigInteger, nullable=True)
    execution_plane = Column(String(20), nullable=False, default="user", server_default=text("'user'"))
    trace_id = Column(String(100), nullable=True, index=True)
    claimed_by = Column(String(100), nullable=True, index=True)
    claim_expires_at = Column(DateTime(timezone=True), nullable=True, index=True)
    last_heartbeat_at = Column(DateTime(timezone=True), nullable=True, index=True)
    started_at = Column(DateTime(timezone=True), nullable=True)
    finished_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), server_default=func.now(), index=True)
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), onupdate=func.now())
    # GI-WO-050.01/02 fencing & recovery columns (NO index=True, NO CheckConstraint in ORM metadata: ADV-6A-04)
    claim_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    run_round = Column(Integer, nullable=False, default=1, server_default=text("1"))
    version = Column(Integer, nullable=False, default=1, server_default=text("1"))
    cancel_requested = Column(Boolean, nullable=False, default=False, server_default=text("false"))


class AdminJobTarget(Base):
    """Frozen per-document batch targets for build_graph / target-aware jobs (GI-WO-050.01/02)."""
    __tablename__ = "admin_job_targets"

    id = Column(Integer, primary_key=True)
    job_id = Column(Integer, ForeignKey("admin_jobs.id", ondelete="CASCADE"), nullable=False)
    kb_id = Column(String(100), nullable=False)
    doc_id = Column(String(64), nullable=False)
    state = Column(String(20), nullable=False, default="pending", server_default=text("'pending'"))
    claim_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    attempt = Column(Integer, nullable=False, default=0, server_default=text("0"))
    claimed_by = Column(String(100), nullable=True)
    claim_expires_at = Column(DateTime(timezone=True), nullable=True)
    last_heartbeat_at = Column(DateTime(timezone=True), nullable=True)
    source_version = Column(BigInteger, nullable=True)
    delete_epoch = Column(BigInteger, nullable=True)
    expected_current_version = Column(BigInteger, nullable=True)
    publication_ref = Column(String(128), nullable=True)
    no_op = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    result = Column(Text, nullable=True)
    error_message = Column(Text, nullable=True)
    started_at = Column(DateTime(timezone=True), nullable=True)
    finished_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("job_id", "doc_id", name="uq_admin_job_targets_job_doc"),
        Index("ix_admin_job_targets_job_state", "job_id", "state"),
    )


class KnowledgeBase(Base):
    """知识库（一等资源，契约 §4.1：tenant -> project -> KnowledgeBase）"""
    __tablename__ = "knowledge_bases"

    id = Column(String(64), primary_key=True)  # 服务端 UUID，稳定且不可复用
    tenant_id = Column(String(100), nullable=False, index=True)
    project_id = Column(String(100), nullable=False, index=True)
    name = Column(String(200), nullable=False)
    slug = Column(String(100))
    description = Column(Text)
    status = Column(String(20), nullable=False, default="active", index=True)  # active/archived/deleting
    storage_prefix = Column(String(255), nullable=False)  # 系统生成的安全前缀，禁止路径逃逸
    parser_profile = Column(Text)  # JSON 快照
    retrieval_profile = Column(Text)  # JSON 快照
    created_by = Column(Integer, ForeignKey("admin_users.id"), nullable=True)
    updated_by = Column(Integer, ForeignKey("admin_users.id"), nullable=True)
    created_at = Column(DateTime(timezone=True), server_default=func.now())
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), onupdate=func.now())
    archived_at = Column(DateTime(timezone=True), nullable=True)
    # SQLAlchemy Declarative 保留 metadata 属性，列名仍为 metadata
    extra_metadata = Column("metadata", Text)

    __table_args__ = (
        UniqueConstraint("tenant_id", "project_id", "name", name="uq_knowledge_base_scope_name"),
        Index("idx_knowledge_base_project_status", "tenant_id", "project_id", "status"),
    )


class KnowledgeBaseDocument(Base):
    """知识库文档元数据（契约 §4.2：文件系统的权威内容 + 本表的权威元数据）"""
    __tablename__ = "knowledge_base_documents"

    id = Column(Integer, primary_key=True, index=True)
    doc_id = Column(String(64), nullable=False, unique=True, index=True)  # 服务端 UUID，与路径解耦
    kb_id = Column(String(100), nullable=False, index=True)
    tenant_id = Column(String(100), nullable=False, index=True)
    project_id = Column(String(100), nullable=False, index=True)
    name = Column(String(255), nullable=False)
    relative_path = Column(String(500), nullable=False)  # 仅允许 storage_prefix 下相对路径
    source_type = Column(String(20), nullable=False, default="upload", index=True)  # upload/url/connector/import
    source_uri = Column(String(500))
    mime_type = Column(String(120))
    size = Column(BigInteger, nullable=False, default=0)
    sha256 = Column(String(64), nullable=False, index=True)
    version = Column(Integer, nullable=False, default=1)
    status = Column(String(20), nullable=False, default="uploaded", index=True)  # uploaded/parsing/indexed/failed/archived
    parser_provider = Column(String(50))
    parser_version = Column(String(50))
    graph_status = Column(String(20), nullable=False, default="pending", index=True)  # pending/stale/indexed/failed
    vector_status = Column(String(20), nullable=False, default="pending", index=True)
    error_summary = Column(Text)
    created_by = Column(Integer, ForeignKey("admin_users.id"), nullable=True)
    updated_by = Column(Integer, ForeignKey("admin_users.id"), nullable=True)
    delete_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), server_default=func.now())
    updated_at = Column(DateTime(timezone=True), server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("kb_id", "sha256", "version", name="uq_kb_document_content_version"),
        Index("idx_kb_document_kb_status", "kb_id", "status"),
    )


class DocumentUploadStaging(Base):
    """文档上传暂存与幂等绑定状态表（GI-WO-045.01 / 045.02）"""
    __tablename__ = "document_upload_stagings"

    id = Column(Integer, primary_key=True)
    staging_id = Column(String(64), nullable=False, unique=True)
    kb_id = Column(String(100), nullable=False)
    tenant_id = Column(String(100), nullable=False)
    project_id = Column(String(100), nullable=False)
    principal_id = Column(Integer, ForeignKey("admin_users.id", ondelete="SET NULL"), nullable=True)
    idempotency_key = Column(String(128), nullable=True)
    request_fingerprint = Column(String(64), nullable=False)
    original_name = Column(String(255), nullable=False)
    staged_rel_path = Column(String(500), nullable=False)
    size = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    sha256 = Column(String(64), nullable=False)
    state = Column(String(20), nullable=False, default="staged", server_default=text("'staged'"))
    state_epoch = Column(BigInteger, nullable=False, default=1, server_default=text("1"))
    bound_doc_id = Column(String(64), nullable=True)
    cleaner_owner = Column(String(100), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        CheckConstraint(
            "state IN ('staged', 'bound', 'abandoned', 'collectible', 'collected')",
            name="chk_doc_upload_staging_state",
        ),
        CheckConstraint("state_epoch >= 1", name="chk_doc_upload_staging_state_epoch"),
        Index("idx_doc_upload_staging_kb_state", "kb_id", "state"),
        Index(
            "uq_doc_upload_staging_kb_idem_bound",
            "kb_id",
            "idempotency_key",
            unique=True,
            postgresql_where=text("idempotency_key IS NOT NULL AND state = 'bound'"),
            sqlite_where=text("idempotency_key IS NOT NULL AND state = 'bound'"),
        ),
    )


class AdminQATrace(Base):
    """问答链路追踪表"""
    __tablename__ = "admin_qa_traces"

    id = Column(Integer, primary_key=True, index=True)
    trace_id = Column(String(100), nullable=True, index=True)
    qa_type = Column(String(50), nullable=False, index=True)  # docqa/deep_research
    status = Column(String(20), nullable=False, default="success", index=True)
    question = Column(Text, nullable=False)
    operator_id = Column(Integer, ForeignKey("admin_users.id"), nullable=True, index=True)
    tenant_id = Column(String(100), nullable=True, index=True)
    project_id = Column(String(100), nullable=True, index=True)
    kb_id = Column(String(100), nullable=True, index=True)
    model = Column(String(120), nullable=True)
    top_k = Column(Integer, nullable=True)
    latency_ms = Column(Integer, nullable=True)
    retrieval_count = Column(Integer, nullable=False, default=0)
    citation_count = Column(Integer, nullable=False, default=0)
    answer_preview = Column(Text, nullable=True)
    retrieval_snapshot = Column(Text, nullable=True)
    generation_snapshot = Column(Text, nullable=True)
    response_snapshot = Column(Text, nullable=True)
    error_message = Column(Text, nullable=True)
    created_at = Column(DateTime(timezone=True), server_default=func.now(), index=True)

    __table_args__ = (
        Index("idx_admin_qa_trace_type_created", "qa_type", "created_at"),
        Index("idx_admin_qa_trace_status_created", "status", "created_at"),
    )


class DocumentPublication(Base):
    """Per-document authoritative current published generation pointer (GI-WO-050.03..07)."""
    __tablename__ = "document_publications"

    id = Column(Integer, primary_key=True)
    kb_id = Column(String(100), nullable=False)
    doc_id = Column(String(64), nullable=False)
    current_generation = Column(BigInteger, nullable=False)
    current_manifest_id = Column(String(128), nullable=False)
    current_source_version = Column(BigInteger, nullable=True)
    current_delete_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    current_revision_digest = Column(String(64), nullable=False)
    version = Column(Integer, nullable=False, default=1, server_default=text("1"))
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("kb_id", "doc_id", name="uq_doc_pub_kb_doc"),
    )


class PublicationManifest(Base):
    """Immutable generation publication manifest & multi-leg GC state (GI-WO-050.03..07)."""
    __tablename__ = "publication_manifests"

    manifest_id = Column(String(128), primary_key=True)
    kb_id = Column(String(100), nullable=False)
    doc_id = Column(String(64), nullable=False)
    generation = Column(BigInteger, nullable=False)
    job_id = Column(Integer, ForeignKey("admin_jobs.id", ondelete="SET NULL"), nullable=True)
    target_claim_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    worker_id = Column(String(100), nullable=True)
    staging_id = Column(String(64), nullable=True)
    source_version = Column(BigInteger, nullable=True)
    delete_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    expected_current_generation = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    chunk_revision_set_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    revision_digest = Column(String(64), nullable=False)
    config_version = Column(String(128), nullable=True)
    graph_namespace = Column(String(128), nullable=False)
    vector_namespace = Column(String(128), nullable=True)
    file_key = Column(String(255), nullable=False)
    graph_required = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    vector_required = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    graph_status = Column(String(32), nullable=False, default="pending", server_default=text("'pending'"))
    vector_status = Column(String(32), nullable=False, default="pending", server_default=text("'pending'"))
    readability_receipt_json = Column(Text, nullable=True)
    state = Column(String(32), nullable=False, default="staging", server_default=text("'staging'"))
    idempotency_key = Column(String(128), nullable=True)
    legal_hold = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    history_hold = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    retention_until = Column(DateTime(timezone=True), nullable=True)
    retired_at = Column(DateTime(timezone=True), nullable=True)
    cleaning_claimed_by = Column(String(100), nullable=True)
    cleaning_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    full_purged = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    gc_legs_json = Column(Text, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("kb_id", "doc_id", "generation", name="uq_pub_manifest_kb_doc_gen"),
        Index(
            "uq_pub_manifest_kb_doc_idem",
            "kb_id",
            "doc_id",
            "idempotency_key",
            unique=True,
            postgresql_where=text("idempotency_key IS NOT NULL"),
            sqlite_where=text("idempotency_key IS NOT NULL"),
        ),
        Index("ix_pub_manifest_kb_doc_state", "kb_id", "doc_id", "state"),
    )


class PublicationReaderPin(Base):
    """Finite lease pin protecting an old publication generation during long-running QA reads."""
    __tablename__ = "publication_reader_pins"

    pin_id = Column(String(128), primary_key=True)
    manifest_id = Column(String(128), ForeignKey("publication_manifests.manifest_id", ondelete="CASCADE"), nullable=False)
    kb_id = Column(String(100), nullable=False)
    doc_id = Column(String(64), nullable=False)
    generation = Column(BigInteger, nullable=False)
    reader_id = Column(String(128), nullable=False)
    expires_at = Column(DateTime(timezone=True), nullable=False)
    released_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        Index("ix_pub_pin_manifest_active", "manifest_id", "released_at", "expires_at"),
    )


class PublicationGCLedger(Base):
    """Per-leg persistent reconciliation state for retired publication manifests."""
    __tablename__ = "publication_gc_ledger"

    id = Column(Integer, primary_key=True)
    manifest_id = Column(String(128), ForeignKey("publication_manifests.manifest_id", ondelete="CASCADE"), nullable=False)
    leg = Column(String(32), nullable=False)
    artifact_key = Column(String(255), nullable=False)
    status = Column(String(32), nullable=False, default="pending", server_default=text("'pending'"))
    attempts = Column(Integer, nullable=False, default=0, server_default=text("0"))
    last_error = Column(Text, nullable=True)
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("manifest_id", "leg", name="uq_pub_gc_ledger_manifest_leg"),
    )


class DocQAGeneration(Base):
    """Persistent DocQA generation lifecycle record (GI-WO-060.01..06)."""
    __tablename__ = "docqa_generations"

    generation_id = Column(String(128), primary_key=True)
    stream_id = Column(String(128), nullable=False)
    parent_generation_id = Column(String(128), nullable=True)
    attempt = Column(Integer, nullable=False, default=1, server_default=text("1"))
    is_regenerate = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    principal_id = Column(Integer, ForeignKey("admin_users.id", ondelete="CASCADE"), nullable=False)
    auth_version = Column(BigInteger, nullable=False)
    tenant_id = Column(String(100), nullable=True)
    project_id = Column(String(100), nullable=True)
    kb_id = Column(String(100), nullable=False)
    idempotency_key = Column(String(128), nullable=True)
    request_fingerprint = Column(String(128), nullable=False)
    state = Column(String(32), nullable=False, default="accepted", server_default=text("'accepted'"))
    error_code = Column(String(64), nullable=True)
    error_message = Column(Text, nullable=True)
    generation_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    claimed_by = Column(String(128), nullable=True)
    lease_expires_at = Column(DateTime(timezone=True), nullable=True)
    last_progress_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    no_progress_deadline = Column(DateTime(timezone=True), nullable=False)
    absolute_deadline = Column(DateTime(timezone=True), nullable=False)
    evidence_manifest_json = Column(Text, nullable=True)
    final_answer = Column(Text, nullable=True)
    final_citations_json = Column(Text, nullable=True)
    retention_until = Column(DateTime(timezone=True), nullable=True)
    min_available_seq = Column(Integer, nullable=False, default=1, server_default=text("1"))
    trace_id = Column(String(100), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())
    finished_at = Column(DateTime(timezone=True), nullable=True)

    __table_args__ = (
        UniqueConstraint("stream_id", name="uq_docqa_gen_stream_id"),
        Index(
            "uq_docqa_gen_scope_idem",
            "principal_id",
            "kb_id",
            "idempotency_key",
            unique=True,
            postgresql_where=text("idempotency_key IS NOT NULL"),
            sqlite_where=text("idempotency_key IS NOT NULL"),
        ),
        Index(
            "ix_docqa_gen_state_lease",
            "state",
            "lease_expires_at",
            "no_progress_deadline",
            "absolute_deadline",
        ),
    )


class DocQAStreamEvent(Base):
    """Persist-before-send replay log for DocQA SSE streams (GI-WO-060.02..05)."""
    __tablename__ = "docqa_stream_events"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    generation_id = Column(String(128), ForeignKey("docqa_generations.generation_id", ondelete="CASCADE"), nullable=False)
    stream_id = Column(String(128), nullable=False)
    seq = Column(Integer, nullable=False)
    kind = Column(String(32), nullable=False)
    payload_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    generation_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))
    quarantined = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        UniqueConstraint("stream_id", "seq", name="uq_docqa_stream_events_stream_seq"),
        Index(
            "uq_docqa_stream_events_terminal",
            "stream_id",
            unique=True,
            postgresql_where=text("kind IN ('completed', 'failed', 'cancelled')"),
            sqlite_where=text("kind IN ('completed', 'failed', 'cancelled')"),
        ),
        Index("ix_docqa_stream_events_gen_seq", "generation_id", "quarantined", "seq"),
    )


class AdminAuditEventLedger(Base):
    """Fail-closed business action & durable rejection audit ledger (GI-WO-070.02)."""
    __tablename__ = "audit_event_ledger"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    event_id = Column(String(128), nullable=False)
    trace_id = Column(String(100), nullable=True)
    # Deliberately no FK to admin_users(id) so deleted/unknown/unauthenticated rejections never fail with PG 23503.
    actor_id = Column(Integer, nullable=True)
    actor_subject = Column(String(255), nullable=True)
    actor_auth_version = Column(BigInteger, nullable=True)
    scope_type = Column(String(32), nullable=False, default="global", server_default=text("'global'"))
    tenant_id = Column(String(100), nullable=True)
    project_id = Column(String(100), nullable=True)
    kb_id = Column(String(100), nullable=True)
    action = Column(String(100), nullable=False)
    resource = Column(String(100), nullable=False)
    resource_id = Column(String(128), nullable=True)
    outcome = Column(String(32), nullable=False)
    error_code = Column(String(64), nullable=True)
    source_plane = Column(String(32), nullable=False, default="go_control", server_default=text("'go_control'"))
    delivery_mode = Column(String(32), nullable=False, default="same_tx", server_default=text("'same_tx'"))
    details_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    occurred_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    persisted_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        UniqueConstraint("event_id", name="uq_audit_event_ledger_event_id"),
        Index("ix_audit_event_ledger_trace_occurred", "trace_id", "occurred_at"),
        Index("ix_audit_event_ledger_action_outcome", "action", "outcome", "occurred_at"),
        Index("ix_audit_event_ledger_scope_occurred", "kb_id", "resource", "occurred_at"),
        Index("ix_audit_event_ledger_actor_occurred", "actor_id", "occurred_at"),
    )


class AdminAuditEventConsumption(Base):
    """Consumer-scoped idempotent terminal effect guard for audit events (F-U01-01)."""
    __tablename__ = "audit_event_consumptions"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    consumer_id = Column(String(128), nullable=False)
    event_id = Column(String(128), nullable=False)
    outcome = Column(String(32), nullable=False, default="applied", server_default=text("'applied'"))
    effect_hash = Column(String(64), nullable=True)
    consumed_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        UniqueConstraint("consumer_id", "event_id", name="uq_audit_event_consumptions_consumer_event"),
        Index("ix_audit_event_consumptions_event_id", "event_id"),
    )


class AdminOpsProtocolState(Base):
    """Controlled protocol switchover, write freeze & compatibility state (GI-WO-090.01)."""
    __tablename__ = "ops_protocol_state"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    state_key = Column(String(64), nullable=False, default="default", server_default=text("'default'"))
    protocol_version = Column(Integer, nullable=False, default=1, server_default=text("1"))
    schema_version = Column(String(64), nullable=False, default="stage12_ops_v1", server_default=text("'stage12_ops_v1'"))
    switchover_state = Column(String(32), nullable=False, default="active", server_default=text("'active'"))
    write_freeze = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    min_reader_version = Column(Integer, nullable=False, default=1, server_default=text("1"))
    frozen_pre_digest = Column(String(64), nullable=True)
    frozen_post_digest = Column(String(64), nullable=True)
    last_error_code = Column(String(64), nullable=True)
    updated_by = Column(Integer, nullable=True)
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("state_key", name="uq_ops_protocol_state_key"),
        CheckConstraint("protocol_version >= 1", name="ck_ops_protocol_state_protocol_version"),
        CheckConstraint("min_reader_version >= 1", name="ck_ops_protocol_state_min_reader_version"),
        CheckConstraint(
            "switchover_state IN ('active', 'migrating', 'write_frozen', 'reconciling', 'rolled_back', 'aborted')",
            name="ck_ops_protocol_state_switchover_state",
        ),
    )
class AdminModelConfig(Base):
    """Multi-model registry with AEAD encrypted credentials (GI-WO-110.03)."""
    __tablename__ = "admin_model_configs"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    model_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    category = Column(String(16), nullable=False)
    provider = Column(String(64), nullable=False)
    base_url = Column(String(512), nullable=False, default="", server_default=text("''"))
    model_name = Column(String(256), nullable=False)
    api_key_encrypted = Column(Text, nullable=False, default="", server_default=text("''"))
    api_key_masked = Column(String(64), nullable=False, default="", server_default=text("''"))
    is_default = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    extra_config_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    last_test_status = Column(String(32), nullable=True)
    last_test_latency_ms = Column(Integer, nullable=True)
    last_tested_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(Integer, nullable=True)
    updated_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("model_uid", name="uq_admin_model_configs_uid"),
        CheckConstraint(
            "category IN ('llm', 'embedding', 'rerank', 'vlm', 'asr')",
            name="ck_admin_model_configs_category",
        ),
        CheckConstraint(
            "last_test_status IS NULL OR last_test_status IN ('success', 'failed', 'timeout', 'unreachable')",
            name="ck_admin_model_configs_test_status",
        ),
        CheckConstraint(
            "last_test_latency_ms IS NULL OR last_test_latency_ms >= 0",
            name="ck_admin_model_configs_latency_nonneg",
        ),
        Index("ix_admin_model_configs_category_enabled", "category", "is_enabled"),
        Index(
            "uq_admin_model_configs_default_category",
            "category",
            unique=True,
            postgresql_where=text("is_default IS TRUE"),
            sqlite_where=text("is_default = 1"),
        ),
    )


class ChatSession(Base):
    """Multi-session AI chat workbench session metadata (GI-WO-110.02)."""
    __tablename__ = "chat_sessions"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    session_uid = Column(String(64), nullable=False)
    owner_user_id = Column(Integer, ForeignKey("admin_users.id", ondelete="CASCADE"), nullable=False)
    title = Column(String(200), nullable=False, default="新对话", server_default=text("'新对话'"))
    kb_id = Column(String(100), nullable=True)
    kb_ids_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    model_uid = Column(String(64), nullable=True)
    pinned = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    archived = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    message_count = Column(Integer, nullable=False, default=0, server_default=text("0"))
    last_generation_id = Column(String(128), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("session_uid", name="uq_chat_sessions_uid"),
        CheckConstraint("message_count >= 0", name="chk_chat_sessions_msg_count_nonneg"),
        Index("idx_chat_sessions_owner_updated", "owner_user_id", "archived", "updated_at"),
    )


class ChatMessage(Base):
    """Multi-session AI chat message turn with citations & graph entity links (GI-WO-110.02)."""
    __tablename__ = "chat_messages"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    message_uid = Column(String(64), nullable=False)
    session_id = Column(
        BigInteger().with_variant(Integer, "sqlite"),
        ForeignKey("chat_sessions.id", ondelete="CASCADE"),
        nullable=False,
    )
    owner_user_id = Column(Integer, ForeignKey("admin_users.id", ondelete="CASCADE"), nullable=False)
    seq = Column(Integer, nullable=False)
    role = Column(String(16), nullable=False)
    content = Column(Text, nullable=False, default="", server_default=text("''"))
    generation_id = Column(String(128), nullable=True)
    citations_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    graph_entities_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    mention_doc_ids_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        UniqueConstraint("message_uid", name="uq_chat_messages_uid"),
        UniqueConstraint("session_id", "seq", name="uq_chat_messages_session_seq"),
        CheckConstraint("role IN ('user', 'assistant', 'system')", name="chk_chat_messages_role"),
        CheckConstraint("seq >= 1", name="chk_chat_messages_seq_pos"),
        Index("idx_chat_messages_generation", "generation_id"),
    )


class AgentProfile(Base):
    """Custom & builtin ReAct / QA agent profile registry (GI-WO-120.01)."""
    __tablename__ = "agent_profiles"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    agent_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    description = Column(Text, nullable=False, default="", server_default=text("''"))
    mode = Column(String(32), nullable=False)
    is_builtin = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    model_uid = Column(String(64), nullable=True)
    system_prompt = Column(Text, nullable=False, default="", server_default=text("''"))
    prompt_template = Column(Text, nullable=False, default="", server_default=text("''"))
    max_iterations = Column(Integer, nullable=False, default=6, server_default=text("6"))
    temperature = Column(Float, nullable=False, default=0.2, server_default=text("0.2"))
    enabled_tools_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    kb_scope_ids_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    extra_config_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    created_by = Column(Integer, nullable=True)
    updated_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("agent_uid", name="uq_agent_profiles_uid"),
        CheckConstraint(
            "mode IN ('fast_qa', 'react', 'graph_analyst', 'wiki_qa', 'custom')",
            name="ck_agent_profiles_mode",
        ),
        CheckConstraint(
            "max_iterations >= 1 AND max_iterations <= 12",
            name="ck_agent_profiles_max_iterations",
        ),
        CheckConstraint(
            "temperature >= 0.0 AND temperature <= 2.0",
            name="ck_agent_profiles_temperature",
        ),
        Index("ix_agent_profiles_mode_enabled", "mode", "is_enabled"),
    )


class AdminWebSearchProvider(Base):
    """Encrypted pluggable web search provider registry (GI-WO-120.03)."""
    __tablename__ = "admin_web_search_providers"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    provider_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    provider_type = Column(String(32), nullable=False)
    base_url = Column(String(512), nullable=False, default="", server_default=text("''"))
    api_key_encrypted = Column(Text, nullable=False, default="", server_default=text("''"))
    api_key_masked = Column(String(64), nullable=False, default="", server_default=text("''"))
    is_default = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    extra_config_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    last_test_status = Column(String(32), nullable=True)
    last_test_latency_ms = Column(Integer, nullable=True)
    last_tested_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(Integer, nullable=True)
    updated_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("provider_uid", name="uq_admin_web_search_providers_uid"),
        CheckConstraint(
            "provider_type IN ('duckduckgo', 'searxng', 'tavily', 'bing')",
            name="ck_web_search_provider_type",
        ),
        CheckConstraint(
            "last_test_status IS NULL OR last_test_status IN ('success', 'failed', 'timeout', 'unreachable')",
            name="ck_web_search_test_status",
        ),
        CheckConstraint(
            "last_test_latency_ms IS NULL OR last_test_latency_ms >= 0",
            name="ck_web_search_latency_nonneg",
        ),
        Index("ix_web_search_type_enabled", "provider_type", "is_enabled"),
        Index(
            "uq_web_search_single_default",
            "is_default",
            unique=True,
            postgresql_where=text("is_default IS TRUE"),
            sqlite_where=text("is_default = 1"),
        ),
    )


class MCPServer(Base):
    """Registered external MCP server registry with encrypted auth headers (GI-WO-120.02)."""
    __tablename__ = "mcp_servers"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    server_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    description = Column(Text, nullable=False, default="", server_default=text("''"))
    transport = Column(String(32), nullable=False)
    endpoint_url = Column(String(512), nullable=False, default="", server_default=text("''"))
    command_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    auth_headers_encrypted = Column(Text, nullable=False, default="", server_default=text("''"))
    auth_headers_masked_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    has_auth_headers = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    timeout_seconds = Column(Integer, nullable=False, default=15, server_default=text("15"))
    allow_private_hosts = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    last_sync_status = Column(String(32), nullable=True)
    last_sync_error = Column(Text, nullable=True)
    last_synced_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(Integer, nullable=True)
    updated_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("server_uid", name="uq_mcp_servers_uid"),
        CheckConstraint(
            "transport IN ('sse', 'streamable_http', 'stdio')",
            name="ck_mcp_servers_transport",
        ),
        CheckConstraint(
            "timeout_seconds >= 1 AND timeout_seconds <= 60",
            name="ck_mcp_servers_timeout",
        ),
        CheckConstraint(
            "last_sync_status IS NULL OR last_sync_status IN ('success', 'failed', 'timeout', 'unreachable')",
            name="ck_mcp_servers_sync_status",
        ),
        Index("idx_mcp_servers_transport_enabled", "transport", "is_enabled"),
    )


class MCPTool(Base):
    """Discovered MCP server tools & per-tool governance policy (GI-WO-120.02)."""
    __tablename__ = "mcp_tools"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    tool_uid = Column(String(64), nullable=False)
    server_id = Column(
        BigInteger().with_variant(Integer, "sqlite"),
        ForeignKey("mcp_servers.id", ondelete="CASCADE"),
        nullable=False,
    )
    server_uid = Column(String(64), nullable=False)
    tool_name = Column(String(128), nullable=False)
    description = Column(Text, nullable=False, default="", server_default=text("''"))
    input_schema_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    permission_mode = Column(String(32), nullable=False, default="read_only", server_default=text("'read_only'"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("tool_uid", name="uq_mcp_tools_uid"),
        UniqueConstraint("server_id", "tool_name", name="uq_mcp_tools_server_name"),
        CheckConstraint(
            "permission_mode IN ('read_only', 'confirm_before_write', 'auto')",
            name="ck_mcp_tools_permission_mode",
        ),
        Index("idx_mcp_tools_server_enabled", "server_uid", "is_enabled"),
    )


class ScopedAPIKey(Base):
    """Scoped external API key metadata and SHA-256 hash registry (GI-WO-130.01)."""
    __tablename__ = "api_keys"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    key_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    description = Column(Text, nullable=False, default="", server_default=text("''"))
    key_prefix = Column(String(24), nullable=False)
    key_hash = Column(String(64), nullable=False)
    owner_user_id = Column(Integer, nullable=False)
    owner_subject = Column(String(255), nullable=False, default="", server_default=text("''"))
    auth_version = Column(BigInteger().with_variant(Integer, "sqlite"), nullable=False, default=1, server_default=text("1"))
    kb_ids_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    agent_uid = Column(String(64), nullable=True)
    permissions_json = Column(
        Text,
        nullable=False,
        default='["qa:ask","graph:read"]',
        server_default=text("'[\"qa:ask\",\"graph:read\"]'"),
    )
    rate_limit_rpm = Column(Integer, nullable=False, default=60, server_default=text("60"))
    expires_at = Column(DateTime(timezone=True), nullable=True)
    revoked_at = Column(DateTime(timezone=True), nullable=True)
    revoked_by = Column(Integer, nullable=True)
    last_used_at = Column(DateTime(timezone=True), nullable=True)
    total_requests = Column(BigInteger().with_variant(Integer, "sqlite"), nullable=False, default=0, server_default=text("0"))
    created_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("key_uid", name="uq_api_keys_uid"),
        UniqueConstraint("key_hash", name="uq_api_keys_hash"),
        CheckConstraint("rate_limit_rpm >= 1 AND rate_limit_rpm <= 6000", name="ck_api_keys_rpm"),
        Index("idx_api_keys_owner_active", "owner_user_id", "revoked_at"),
        Index(
            "uq_api_keys_active_name",
            "owner_user_id",
            "name",
            unique=True,
            postgresql_where=text("revoked_at IS NULL"),
            sqlite_where=text("revoked_at IS NULL"),
        ),
    )


class EmbedWidgetConfig(Base):
    """Embeddable web chat widget config with B10 origin allowlist (GI-WO-130.01)."""
    __tablename__ = "embed_widget_configs"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    widget_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    slug = Column(String(64), nullable=False)
    api_key_uid = Column(String(64), nullable=False)
    kb_id = Column(String(64), nullable=False)
    agent_uid = Column(String(64), nullable=True)
    title = Column(String(128), nullable=False, default="GraphInsight 问答助手", server_default=text("'GraphInsight 问答助手'"))
    welcome_message = Column(Text, nullable=False, default="", server_default=text("''"))
    theme_mode = Column(String(16), nullable=False, default="light", server_default=text("'light'"))
    primary_color = Column(String(16), nullable=False, default="#2563EB", server_default=text("'#2563EB'"))
    allowed_origins_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(Integer, nullable=True)
    updated_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("widget_uid", name="uq_embed_widgets_uid"),
        CheckConstraint("theme_mode IN ('light', 'dark', 'auto')", name="ck_embed_widgets_theme"),
        Index("idx_embed_widgets_enabled", "is_enabled", "deleted_at"),
        Index(
            "uq_embed_widgets_active_slug",
            "slug",
            unique=True,
            postgresql_where=text("deleted_at IS NULL"),
            sqlite_where=text("deleted_at IS NULL"),
        ),
    )


class IMWebhookChannel(Base):
    """Enterprise IM webhook connector channel registry (GI-WO-130.02)."""
    __tablename__ = "im_webhook_channels"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    channel_uid = Column(String(64), nullable=False)
    provider = Column(String(24), nullable=False)
    name = Column(String(128), nullable=False)
    description = Column(Text, nullable=False, default="", server_default=text("''"))
    signing_secret_encrypted = Column(Text, nullable=False)
    signing_secret_masked = Column(String(64), nullable=False)
    kb_ids_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    agent_uid = Column(String(64), nullable=True)
    owner_user_id = Column(Integer, nullable=False)
    owner_subject = Column(String(255), nullable=False, default="", server_default=text("''"))
    auth_version = Column(BigInteger().with_variant(Integer, "sqlite"), nullable=False, default=1, server_default=text("1"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    last_event_at = Column(DateTime(timezone=True), nullable=True)
    total_events = Column(BigInteger().with_variant(Integer, "sqlite"), nullable=False, default=0, server_default=text("0"))
    created_by = Column(Integer, nullable=True)
    updated_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("channel_uid", name="uq_im_channels_uid"),
        CheckConstraint("provider IN ('wecom', 'feishu', 'dingtalk', 'slack')", name="ck_im_channels_provider"),
        Index("idx_im_channels_provider_enabled", "provider", "is_enabled", "deleted_at"),
        Index(
            "uq_im_channels_active_name",
            "provider",
            "name",
            unique=True,
            postgresql_where=text("deleted_at IS NULL"),
            sqlite_where=text("deleted_at IS NULL"),
        ),
    )


class WebhookNonce(Base):
    """Atomic anti-replay webhook nonce ledger (GI-WO-130.02)."""
    __tablename__ = "webhook_nonces"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    provider = Column(String(24), nullable=False)
    channel_uid = Column(String(64), nullable=False)
    nonce_hash = Column(String(64), nullable=False)
    expires_at = Column(DateTime(timezone=True), nullable=False)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        UniqueConstraint("provider", "channel_uid", "nonce_hash", name="uq_webhook_nonces_provider_channel_hash"),
        Index("idx_webhook_nonces_expires_at", "expires_at"),
    )


class WikiPage(Base):
    """ReadSnapshot-pinned compiled knowledge base wiki pages (GI-WO-130.03)."""
    __tablename__ = "wiki_pages"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    page_uid = Column(String(64), nullable=False)
    kb_id = Column(String(64), nullable=False)
    slug = Column(String(128), nullable=False)
    title = Column(String(255), nullable=False)
    summary = Column(Text, nullable=False, default="", server_default=text("''"))
    content_md = Column(Text, nullable=False, default="", server_default=text("''"))
    parent_page_uid = Column(String(64), nullable=True)
    source_doc_ids_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    source_epochs_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    graph_entities_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    citations_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    read_snapshot_id = Column(String(64), nullable=True)
    version = Column(Integer, nullable=False, default=1, server_default=text("1"))
    is_stale = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    stale_reason = Column(String(255), nullable=True)
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(Integer, nullable=True)
    updated_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("page_uid", name="uq_wiki_pages_uid"),
        Index("idx_wiki_pages_kb_stale", "kb_id", "is_stale", "deleted_at"),
        Index(
            "uq_wiki_pages_active_kb_slug",
            "kb_id",
            "slug",
            unique=True,
            postgresql_where=text("deleted_at IS NULL"),
            sqlite_where=text("deleted_at IS NULL"),
        ),
    )


class GeneratedArtifact(Base):
    """Sandboxed versioned generated artifacts (GI-WO-130.03)."""
    __tablename__ = "generated_artifacts"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    artifact_uid = Column(String(64), nullable=False)
    kb_id = Column(String(64), nullable=True)
    session_uid = Column(String(64), nullable=True)
    title = Column(String(255), nullable=False)
    artifact_type = Column(String(24), nullable=False)
    mime_type = Column(String(64), nullable=False, default="text/markdown", server_default=text("'text/markdown'"))
    content_text = Column(Text, nullable=False, default="", server_default=text("''"))
    metadata_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    version = Column(Integer, nullable=False, default=1, server_default=text("1"))
    owner_user_id = Column(Integer, nullable=True)
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("artifact_uid", name="uq_generated_artifacts_uid"),
        CheckConstraint(
            "artifact_type IN ('markdown', 'table', 'chart', 'html', 'svg', 'json')",
            name="ck_generated_artifacts_type",
        ),
        Index("idx_generated_artifacts_type_owner", "artifact_type", "owner_user_id", "deleted_at"),
    )


class AIAutomation(Base):
    """Fenced-lease scheduled AI automation rule (GI-WO-130.03)."""
    __tablename__ = "ai_automations"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    automation_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    description = Column(Text, nullable=False, default="", server_default=text("''"))
    kb_id = Column(String(64), nullable=False)
    agent_uid = Column(String(64), nullable=True)
    prompt_template = Column(Text, nullable=False, default="", server_default=text("''"))
    schedule_type = Column(String(24), nullable=False, default="manual", server_default=text("'manual'"))
    schedule_expr = Column(String(128), nullable=False, default="", server_default=text("''"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    has_write_actions = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    requires_hitl_approval = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    lease_owner = Column(String(128), nullable=True)
    lease_epoch = Column(BigInteger().with_variant(Integer, "sqlite"), nullable=False, default=0, server_default=text("0"))
    lease_expires_at = Column(DateTime(timezone=True), nullable=True)
    last_run_at = Column(DateTime(timezone=True), nullable=True)
    next_run_at = Column(DateTime(timezone=True), nullable=True)
    owner_user_id = Column(Integer, nullable=True)
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("automation_uid", name="uq_ai_automations_uid"),
        CheckConstraint(
            "schedule_type IN ('cron', 'interval', 'manual')",
            name="ck_ai_automations_schedule_type",
        ),
        Index(
            "uq_ai_automations_active_name",
            "kb_id",
            "name",
            unique=True,
            postgresql_where=text("deleted_at IS NULL"),
            sqlite_where=text("deleted_at IS NULL"),
        ),
    )


class AutomationRun(Base):
    """Fenced execution & HITL approval ledger for AI automations (GI-WO-130.03)."""
    __tablename__ = "automation_runs"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    run_uid = Column(String(64), nullable=False)
    automation_uid = Column(String(64), nullable=False)
    kb_id = Column(String(64), nullable=False)
    status = Column(String(32), nullable=False)
    fencing_epoch = Column(BigInteger().with_variant(Integer, "sqlite"), nullable=False, default=0, server_default=text("0"))
    read_snapshot_id = Column(String(64), nullable=True)
    trigger_source = Column(String(32), nullable=False, default="manual", server_default=text("'manual'"))
    action_payload_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    output_artifact_uid = Column(String(64), nullable=True)
    output_summary = Column(Text, nullable=False, default="", server_default=text("''"))
    error_message = Column(Text, nullable=True)
    approval_token_hash = Column(String(64), nullable=True)
    approved_by = Column(Integer, nullable=True)
    approved_at = Column(DateTime(timezone=True), nullable=True)
    started_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    finished_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        UniqueConstraint("run_uid", name="uq_automation_runs_uid"),
        CheckConstraint(
            "status IN ('queued', 'pending', 'running', 'pending_approval', 'approved', 'rejected', 'completed', 'skipped_write_freeze', 'failed')",
            name="ck_automation_runs_status",
        ),
        Index("idx_automation_runs_auto_status", "automation_uid", "status", "created_at"),
    )


class SharedSpace(Base):
    """Collaborative shared workspace for invite-code KB/agent access (GI-WO-130.04)."""
    __tablename__ = "shared_spaces"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    space_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    description = Column(Text, nullable=False, default="", server_default=text("''"))
    owner_user_id = Column(Integer, nullable=False)
    owner_subject = Column(String(255), nullable=False, default="", server_default=text("''"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("space_uid", name="uq_shared_spaces_uid"),
        Index(
            "uq_shared_spaces_active_owner_name",
            "owner_user_id",
            "name",
            unique=True,
            postgresql_where=text("deleted_at IS NULL"),
            sqlite_where=text("deleted_at IS NULL"),
        ),
    )


class SpaceMember(Base):
    """Membership & grant_version fence for shared spaces (GI-WO-130.04)."""
    __tablename__ = "space_members"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    member_uid = Column(String(64), nullable=False)
    space_uid = Column(String(64), nullable=False)
    user_id = Column(Integer, nullable=False)
    user_subject = Column(String(255), nullable=False, default="", server_default=text("''"))
    role = Column(String(24), nullable=False, default="viewer", server_default=text("'viewer'"))
    status = Column(String(24), nullable=False, default="active", server_default=text("'active'"))
    grant_version = Column(BigInteger().with_variant(Integer, "sqlite"), nullable=False, default=1, server_default=text("1"))
    invited_by = Column(Integer, nullable=True)
    revoked_by = Column(Integer, nullable=True)
    revoked_at = Column(DateTime(timezone=True), nullable=True)
    joined_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("member_uid", name="uq_space_members_uid"),
        UniqueConstraint("space_uid", "user_id", name="uq_space_members_space_user"),
        CheckConstraint("role IN ('owner', 'contributor', 'viewer')", name="ck_space_members_role"),
        CheckConstraint("status IN ('active', 'revoked')", name="ck_space_members_status"),
        Index("idx_space_members_user_active", "user_id", "status"),
    )


class SpaceInvite(Base):
    """Hashed invite tokens for joining shared spaces (GI-WO-130.04)."""
    __tablename__ = "space_invites"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    invite_uid = Column(String(64), nullable=False)
    space_uid = Column(String(64), nullable=False)
    code_prefix = Column(String(24), nullable=False)
    code_hash = Column(String(64), nullable=False)
    role = Column(String(24), nullable=False, default="viewer", server_default=text("'viewer'"))
    max_uses = Column(Integer, nullable=False, default=10, server_default=text("10"))
    used_count = Column(Integer, nullable=False, default=0, server_default=text("0"))
    expires_at = Column(DateTime(timezone=True), nullable=True)
    revoked_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        UniqueConstraint("invite_uid", name="uq_space_invites_uid"),
        UniqueConstraint("code_hash", name="uq_space_invites_code_hash"),
        CheckConstraint("role IN ('contributor', 'viewer')", name="ck_space_invites_role"),
        CheckConstraint("max_uses >= 1 AND max_uses <= 1000", name="ck_space_invites_max_uses"),
        CheckConstraint("used_count >= 0", name="ck_space_invites_used_count"),
        Index("idx_space_invites_space_active", "space_uid", "revoked_at"),
    )


class SpaceResource(Base):
    """Shared KB and agent grants inside a shared space (GI-WO-130.04)."""
    __tablename__ = "space_resources"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    resource_uid = Column(String(64), nullable=False)
    space_uid = Column(String(64), nullable=False)
    resource_type = Column(String(24), nullable=False)
    resource_id = Column(String(64), nullable=False)
    access_level = Column(String(24), nullable=False, default="read", server_default=text("'read'"))
    shared_by = Column(Integer, nullable=True)
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())

    __table_args__ = (
        UniqueConstraint("resource_uid", name="uq_space_resources_uid"),
        CheckConstraint("resource_type IN ('kb', 'agent')", name="ck_space_resources_type"),
        CheckConstraint("access_level IN ('read', 'contribute')", name="ck_space_resources_access"),
        Index(
            "uq_space_resources_active_unique",
            "space_uid",
            "resource_type",
            "resource_id",
            unique=True,
            postgresql_where=text("deleted_at IS NULL"),
            sqlite_where=text("deleted_at IS NULL"),
        ),
    )


class UserMemory(Base):
    """Strictly user-private cross-session long-term memory ledger (GI-WO-130.04)."""
    __tablename__ = "user_memories"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    memory_uid = Column(String(64), nullable=False)
    user_id = Column(Integer, nullable=False)
    user_subject = Column(String(255), nullable=False, default="", server_default=text("''"))
    kb_id = Column(String(64), nullable=True)
    session_uid = Column(String(64), nullable=True)
    category = Column(String(32), nullable=False, default="fact", server_default=text("'fact'"))
    title = Column(String(255), nullable=False)
    content = Column(Text, nullable=False)
    confidence = Column(Integer, nullable=False, default=80, server_default=text("80"))
    status = Column(String(24), nullable=False, default="pending_review", server_default=text("'pending_review'"))
    source = Column(String(32), nullable=False, default="manual", server_default=text("'manual'"))
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    approved_at = Column(DateTime(timezone=True), nullable=True)
    archived_at = Column(DateTime(timezone=True), nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("memory_uid", name="uq_user_memories_uid"),
        CheckConstraint("category IN ('preference', 'fact', 'project_context', 'workflow')", name="ck_user_memories_category"),
        CheckConstraint("confidence >= 0 AND confidence <= 100", name="ck_user_memories_confidence"),
        CheckConstraint("status IN ('pending_review', 'active', 'archived')", name="ck_user_memories_status"),
        CheckConstraint("source IN ('manual', 'extracted')", name="ck_user_memories_source"),
        Index("idx_user_memories_user_status", "user_id", "status", "deleted_at"),
    )


class DocumentParserEngine(Base):
    """Pluggable document parser engine registry (GI-WO-140.01)."""
    __tablename__ = "admin_parser_engines"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    engine_uid = Column(String(64), nullable=False)
    name = Column(String(128), nullable=False)
    provider = Column(String(32), nullable=False)
    deployment_mode = Column(String(32), nullable=False)
    base_url = Column(String(512), nullable=False, default="", server_default=text("''"))
    endpoint_path = Column(String(128), nullable=False, default="/file_parse", server_default=text("'/file_parse'"))
    api_key_encrypted = Column(Text, nullable=True)
    api_key_masked = Column(String(64), nullable=False, default="", server_default=text("''"))
    supported_extensions_json = Column(
        Text,
        nullable=False,
        default='["pdf","docx","md","txt"]',
        server_default=text("'[\"pdf\",\"docx\",\"md\",\"txt\"]'"),
    )
    fallback_policy = Column(String(32), nullable=False, default="fallback_native", server_default=text("'fallback_native'"))
    timeout_seconds = Column(Integer, nullable=False, default=120, server_default=text("120"))
    extra_config_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    is_builtin = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    is_default = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    last_health_status = Column(String(24), nullable=True)
    last_health_version = Column(String(64), nullable=True)
    last_health_checked_at = Column(DateTime(timezone=True), nullable=True)
    last_health_error = Column(Text, nullable=True)
    deleted_at = Column(DateTime(timezone=True), nullable=True)
    created_by = Column(Integer, nullable=True)
    updated_by = Column(Integer, nullable=True)
    created_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("engine_uid", name="uq_admin_parser_engines_uid"),
        CheckConstraint(
            "provider IN ('native', 'mineru', 'doc2x', 'docreader', 'vlm_ocr', 'paddleocr_vl', 'markitdown', 'asr')",
            name="ck_admin_parser_engines_provider",
        ),
        CheckConstraint(
            "deployment_mode IN ('builtin', 'local_self_hosted', 'cloud_api')",
            name="ck_admin_parser_engines_mode",
        ),
        CheckConstraint(
            "fallback_policy IN ('fallback_native', 'strict_fail')",
            name="ck_admin_parser_engines_fallback",
        ),
        CheckConstraint(
            "timeout_seconds >= 5 AND timeout_seconds <= 600",
            name="ck_admin_parser_engines_timeout",
        ),
        CheckConstraint(
            "last_health_status IS NULL OR last_health_status IN ('healthy', 'degraded', 'unreachable', 'error')",
            name="ck_admin_parser_engines_health",
        ),
        Index(
            "uq_admin_parser_engines_active_name",
            "name",
            unique=True,
            postgresql_where=text("deleted_at IS NULL"),
            sqlite_where=text("deleted_at IS NULL"),
        ),
        Index(
            "uq_admin_parser_engines_single_default",
            "is_default",
            unique=True,
            postgresql_where=text("is_default = true AND deleted_at IS NULL"),
            sqlite_where=text("is_default = 1 AND deleted_at IS NULL"),
        ),
        Index("idx_admin_parser_engines_provider_mode", "provider", "deployment_mode", "deleted_at"),
    )


class SystemLicenseState(Base):
    """Single-active offline Ed25519 commercial license ledger (GI-WO-140.02)."""
    __tablename__ = "system_license_state"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    state_key = Column(String(32), nullable=False, default="active", server_default=text("'active'"))
    license_token = Column(Text, nullable=False)
    license_id = Column(String(64), nullable=False)
    customer_name = Column(String(128), nullable=False)
    edition = Column(String(32), nullable=False)
    issued_at = Column(DateTime(timezone=True), nullable=False)
    expires_at = Column(DateTime(timezone=True), nullable=False)
    grace_days = Column(Integer, nullable=False, default=14, server_default=text("14"))
    machine_fingerprint = Column(String(128), nullable=False, default="", server_default=text("''"))
    quotas_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    features_json = Column(Text, nullable=False, default="{}", server_default=text("'{}'"))
    activated_by = Column(Integer, nullable=True)
    activated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now())
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("state_key", name="uq_system_license_state_key"),
        CheckConstraint("edition IN ('community', 'pro', 'enterprise', 'oem')", name="ck_system_license_edition"),
        CheckConstraint("grace_days >= 0 AND grace_days <= 90", name="ck_system_license_grace_days"),
    )


class SystemBrandingConfig(Base):
    """Dynamic OEM white-label branding configuration & sanitized assets (GI-WO-140.03)."""
    __tablename__ = "system_branding_configs"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    brand_key = Column(String(32), nullable=False, default="default", server_default=text("'default'"))
    brand_name = Column(String(128), nullable=False, default="GraphInsight", server_default=text("'GraphInsight'"))
    brand_subtitle = Column(String(255), nullable=False, default="知识库工作台", server_default=text("'知识库工作台'"))
    browser_title = Column(String(255), nullable=False, default="GraphInsight · 知识图谱智能工作台", server_default=text("'GraphInsight · 知识图谱智能工作台'"))
    login_heading = Column(String(255), nullable=False, default="沉淀团队知识，洞察深层关联", server_default=text("'沉淀团队知识，洞察深层关联'"))
    login_subheading = Column(String(512), nullable=False, default="将零散文档转化为结构化知识网络，提供有据可查的精准问答体验。", server_default=text("'将零散文档转化为结构化知识网络，提供有据可查的精准问答体验。'"))
    footer_copyright = Column(String(255), nullable=False, default="企业级数据隔离保护 · 全链路操作可追溯", server_default=text("'企业级数据隔离保护 · 全链路操作可追溯'"))
    hide_powered_by = Column(Boolean, nullable=False, default=False, server_default=text("false"))
    primary_color = Column(String(16), nullable=False, default="#1B7F79", server_default=text("'#1B7F79'"))
    accent_color = Column(String(16), nullable=False, default="#2563EB", server_default=text("'#2563EB'"))
    logo_mime = Column(String(64), nullable=True)
    logo_data_b64 = Column(Text, nullable=True)
    favicon_mime = Column(String(64), nullable=True)
    favicon_data_b64 = Column(Text, nullable=True)
    login_hero_mime = Column(String(64), nullable=True)
    login_hero_data_b64 = Column(Text, nullable=True)
    updated_by = Column(Integer, nullable=True)
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("brand_key", name="uq_system_branding_key"),
    )
class ChunkOverride(Base):
    """Scoped single-chunk content, enablement, and QA hint overrides (GI-WO-140.04)."""
    __tablename__ = "chunk_overrides"

    id = Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)
    kb_id = Column(String(64), nullable=False)
    doc_id = Column(String(64), nullable=False)
    chunk_id = Column(String(128), nullable=False)
    override_content = Column(Text, nullable=True)
    is_enabled = Column(Boolean, nullable=False, default=True, server_default=text("true"))
    qa_hints_json = Column(Text, nullable=False, default="[]", server_default=text("'[]'"))
    updated_by = Column(Integer, nullable=True)
    updated_at = Column(DateTime(timezone=True), nullable=False, server_default=func.now(), onupdate=func.now())

    __table_args__ = (
        UniqueConstraint("kb_id", "doc_id", "chunk_id", name="uq_chunk_overrides_kb_doc_chunk"),
        Index("idx_chunk_overrides_kb_doc_enabled", "kb_id", "doc_id", "is_enabled"),
    )
