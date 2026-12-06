package adminstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrJobNotFound = errors.New("admin job not found")
var ErrJobValidation = errors.New("admin job validation failed")
var ErrJobInvalidTransition = errors.New("admin job invalid status transition")
var ErrJobMaxRetriesReached = errors.New("admin job max retries reached")
var ErrSystemGovernanceDisabled = errors.New("system governance execution is disabled")

const (
	JobStatusPending   = "pending"
	JobStatusRunning   = "running"
	JobStatusSucceeded = "succeeded"
	JobStatusFailed    = "failed"
	JobStatusCancelled = "cancelled"

	JobPlaneUser   = "user"
	JobPlaneSystem = "system"
)

var systemMaintenanceJobTypes = map[string]struct{}{
	"clear_kb": {},
	"reindex":  {},
}

var supportedJobTypes = map[string]struct{}{
	"build_graph":          {},
	"clear_kb":             {},
	"reindex":              {},
	"import_mineru_bundle": {},
}

// jobColumns 是 JobItem 读取投影的唯一真相源：顺序必须与 scanJobItem 的 Scan 目标一一对应。
// claim_epoch/run_round/version/cancel_requested 放在 targets_hash 之前，保持最后一列为 targets_hash。
const jobColumns = `id,
	job_type,
	status,
	tenant_id,
	project_id,
	kb_id,
	payload,
	result,
	error_message,
	retry_count,
	max_retries,
	requested_by,
	requested_auth_version,
	execution_plane,
	trace_id,
	started_at,
	finished_at,
	created_at,
	updated_at,
	claim_epoch,
	run_round,
	version,
	cancel_requested,
	targets_hash`

const jobTargetColumns = `id,
	job_id,
	kb_id,
	doc_id,
	state,
	claim_epoch,
	attempt,
	claimed_by,
	claim_expires_at,
	last_heartbeat_at,
	source_version,
	delete_epoch,
	expected_current_version,
	publication_ref,
	no_op,
	result,
	error_message,
	started_at,
	finished_at,
	created_at,
	updated_at`

type JobTargetItem struct {
	ID                     int                    `json:"id"`
	JobID                  int                    `json:"job_id"`
	KBID                   string                 `json:"kb_id"`
	DocID                  string                 `json:"doc_id"`
	State                  string                 `json:"state"`
	ClaimEpoch             int64                  `json:"claim_epoch"`
	Attempt                int                    `json:"attempt"`
	ClaimedBy              *string                `json:"claimed_by,omitempty"`
	ClaimExpiresAt         *time.Time             `json:"claim_expires_at,omitempty"`
	LastHeartbeatAt        *time.Time             `json:"last_heartbeat_at,omitempty"`
	SourceVersion          *int64                 `json:"source_version,omitempty"`
	DeleteEpoch            *int64                 `json:"delete_epoch,omitempty"`
	ExpectedCurrentVersion *int64                 `json:"expected_current_version,omitempty"`
	PublicationRef         *string                `json:"publication_ref,omitempty"`
	NoOp                   bool                   `json:"no_op"`
	Result                 map[string]interface{} `json:"result,omitempty"`
	ErrorMessage           *string                `json:"error_message,omitempty"`
	StartedAt              *time.Time             `json:"started_at,omitempty"`
	FinishedAt             *time.Time             `json:"finished_at,omitempty"`
	CreatedAt              time.Time              `json:"created_at"`
	UpdatedAt              *time.Time             `json:"updated_at,omitempty"`
}

type JobTargetSummary struct {
	Total          int      `json:"total"`
	Pending        int      `json:"pending"`
	Running        int      `json:"running"`
	Succeeded      int      `json:"succeeded"`
	Failed         int      `json:"failed"`
	Cancelled      int      `json:"cancelled"`
	NoOp           int      `json:"no_op"`
	Outcome        string   `json:"outcome"`
	PendingIDs     []string `json:"pending_ids"`
	RunningIDs     []string `json:"running_ids"`
	SucceededIDs   []string `json:"succeeded_ids"`
	FailedIDs      []string `json:"failed_ids"`
	CancelledIDs   []string `json:"cancelled_ids"`
	SkippedNoopIDs []string `json:"skipped_noop_ids"`
}

type JobItem struct {
	ID                   int                    `json:"id"`
	JobType              string                 `json:"job_type"`
	Status               string                 `json:"status"`
	TenantID             *string                `json:"tenant_id,omitempty"`
	ProjectID            *string                `json:"project_id,omitempty"`
	KBID                 *string                `json:"kb_id,omitempty"`
	Payload              map[string]interface{} `json:"payload"`
	Result               map[string]interface{} `json:"result,omitempty"`
	ErrorMessage         *string                `json:"error_message,omitempty"`
	RetryCount           int                    `json:"retry_count"`
	MaxRetries           int                    `json:"max_retries"`
	RequestedBy          *int                   `json:"requested_by,omitempty"`
	RequestedAuthVersion *int64                 `json:"requested_auth_version,omitempty"`
	ExecutionPlane       string                 `json:"execution_plane"`
	TraceID              *string                `json:"trace_id,omitempty"`
	StartedAt            *time.Time             `json:"started_at,omitempty"`
	FinishedAt           *time.Time             `json:"finished_at,omitempty"`
	CreatedAt            time.Time              `json:"created_at"`
	UpdatedAt            *time.Time             `json:"updated_at,omitempty"`
	ClaimEpoch           int64                  `json:"claim_epoch"`
	RunRound             int                    `json:"run_round"`
	Version              int                    `json:"version"`
	CancelRequested      bool                   `json:"cancel_requested"`
	Targets              []JobTargetItem        `json:"targets,omitempty"`
	TargetSummary        *JobTargetSummary      `json:"target_summary,omitempty"`
	TargetsHash          *string                `json:"targets_hash,omitempty"`
}

type JobLogItem struct {
	ID           int                    `json:"id"`
	Action       string                 `json:"action"`
	Status       string                 `json:"status"`
	ErrorMessage *string                `json:"error_message,omitempty"`
	TraceID      *string                `json:"trace_id,omitempty"`
	OperatorID   *int                   `json:"operator_id,omitempty"`
	CreatedAt    time.Time              `json:"created_at"`
	Details      map[string]interface{} `json:"details,omitempty"`
}

type JobListQuery struct {
	JobType   string
	Status    string
	TenantID  string
	ProjectID string
	KBID      string
	Page      int
	PageSize  int
}

type JobListResult struct {
	Items []JobItem
	Total int
}

type JobLogListResult struct {
	Items []JobLogItem
	Total int
}

type JobCreateRequest struct {
	JobType                     string
	TenantID                    *string
	ProjectID                   *string
	KBID                        *string
	Payload                     map[string]interface{}
	MaxRetries                  int
	RejectIfResolvedEmptyDocIDs bool
	RequestedBy                 *int
	RequestedAuthVersion        *int64
	RequireAuthVersion          bool
	ExecutionPlane              string
	TraceID                     *string
	IPAddress                   *string
	UserAgent                   *string
}

type SystemMaintenanceJobRequest struct {
	JobType                 string
	TenantID                *string
	ProjectID               *string
	KBID                    *string
	Payload                 map[string]interface{}
	MaxRetries              int
	ActorOriginUID          *int
	SystemGovernanceEnabled bool
	TraceID                 *string
	IPAddress               *string
	UserAgent               *string
}

type JobRetryRequest struct {
	JobID               int
	OperatorID          *int
	OperatorAuthVersion *int64
	RequireAuthVersion  bool
	TargetDocIDs        []string
	TraceID             *string
	IPAddress           *string
	UserAgent           *string
}

type JobCancelRequest struct {
	JobID        int
	OperatorID   *int
	TargetDocIDs []string
	TraceID      *string
	IPAddress    *string
	UserAgent    *string
}

func sanitizePublicJobPayload(payload map[string]interface{}) map[string]interface{} {
	if len(payload) == 0 {
		return map[string]interface{}{}
	}
	clean := make(map[string]interface{}, len(payload))
	for k, v := range payload {
		switch k {
		case "plane", "execution_plane", "system_maintenance", "requested_auth_version":
			continue
		default:
			clean[k] = v
		}
	}
	return clean
}

func validateUserAttributionPair(userID *int, authVersion *int64, required bool) error {
	if userID == nil {
		if authVersion != nil || required {
			return fmt.Errorf("%w: requested_by and requested_auth_version must be paired", ErrJobValidation)
		}
		return nil
	}
	if *userID < 1 {
		return fmt.Errorf("%w: requested_by must be >= 1", ErrJobValidation)
	}
	if authVersion == nil {
		if required {
			return fmt.Errorf("%w: requested_auth_version is required when auth_version is enforced", ErrJobValidation)
		}
		return nil
	}
	if *authVersion < 1 {
		return fmt.Errorf("%w: requested_auth_version must be >= 1", ErrJobValidation)
	}
	return nil
}

func normalizeTargetDocIDSlice(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: EMPTY_DOC_IDS_NOT_ALLOWED", ErrJobValidation)
	}
	return out, nil
}

func extractBuildGraphDocIDs(payload map[string]interface{}) ([]string, bool, error) {
	if payload == nil {
		return nil, false, nil
	}
	raw, exists := payload["doc_ids"]
	if !exists {
		return nil, false, nil
	}
	if raw == nil {
		return nil, true, fmt.Errorf("%w: EMPTY_DOC_IDS_NOT_ALLOWED", ErrJobValidation)
	}
	var candidate []string
	switch typed := raw.(type) {
	case []string:
		candidate = typed
	case []interface{}:
		candidate = make([]string, 0, len(typed))
		for _, elem := range typed {
			s, ok := elem.(string)
			if !ok {
				return nil, true, fmt.Errorf("%w: EMPTY_DOC_IDS_NOT_ALLOWED", ErrJobValidation)
			}
			candidate = append(candidate, s)
		}
	default:
		return nil, true, fmt.Errorf("%w: EMPTY_DOC_IDS_NOT_ALLOWED", ErrJobValidation)
	}
	normalized, err := normalizeTargetDocIDSlice(candidate)
	if err != nil {
		return nil, true, err
	}
	if len(normalized) == 0 {
		return nil, true, fmt.Errorf("%w: EMPTY_DOC_IDS_NOT_ALLOWED", ErrJobValidation)
	}
	return normalized, true, nil
}

func (c *Client) CreateJob(ctx context.Context, req JobCreateRequest) (JobItem, error) {
	if c == nil || c.db == nil {
		return JobItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return JobItem{}, err
	}
	req.JobType = strings.TrimSpace(req.JobType)
	if err := validateJobCreateRequest(req); err != nil {
		return JobItem{}, err
	}
	if err := validateUserAttributionPair(req.RequestedBy, req.RequestedAuthVersion, req.RequireAuthVersion); err != nil {
		return JobItem{}, err
	}
	cleanPayload := sanitizePublicJobPayload(req.Payload)

	var targetDocIDs []string
	if req.JobType == "build_graph" {
		explicitDocIDs, hasDocIDs, err := extractBuildGraphDocIDs(cleanPayload)
		if err != nil {
			return JobItem{}, err
		}
		if hasDocIDs {
			if req.KBID == nil || strings.TrimSpace(*req.KBID) == "" {
				return JobItem{}, fmt.Errorf("%w: build_graph with doc_ids requires kb_id", ErrJobValidation)
			}
			cleanPayload["doc_ids"] = explicitDocIDs
			targetDocIDs = explicitDocIDs
		} else if req.RejectIfResolvedEmptyDocIDs {
			if req.KBID == nil || strings.TrimSpace(*req.KBID) == "" {
				return JobItem{}, fmt.Errorf("%w: EMPTY_DOC_IDS_NOT_ALLOWED", ErrJobValidation)
			}
			kbID := strings.TrimSpace(*req.KBID)
			rows, err := c.db.QueryContext(ctx, `
				SELECT doc_id
				FROM knowledge_base_documents
				WHERE kb_id = $1
				  AND COALESCE(delete_epoch, 0) = 0
				  AND deleted_at IS NULL
				ORDER BY id ASC
			`, kbID)
			if err != nil {
				return JobItem{}, fmt.Errorf("resolve active kb documents for build_graph failed: %w", err)
			}
			var resolved []string
			for rows.Next() {
				var docID string
				if scanErr := rows.Scan(&docID); scanErr != nil {
					_ = rows.Close()
					return JobItem{}, scanErr
				}
				resolved = append(resolved, docID)
			}
			if rowsErr := rows.Err(); rowsErr != nil {
				_ = rows.Close()
				return JobItem{}, rowsErr
			}
			_ = rows.Close()
			normalized, err := normalizeTargetDocIDSlice(resolved)
			if err != nil || len(normalized) == 0 {
				return JobItem{}, fmt.Errorf("%w: EMPTY_DOC_IDS_NOT_ALLOWED", ErrJobValidation)
			}
			cleanPayload["doc_ids"] = normalized
			targetDocIDs = normalized
		}
	}

	payloadText, err := encodeJobObject(cleanPayload)
	if err != nil {
		return JobItem{}, err
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return JobItem{}, fmt.Errorf("begin create admin job transaction failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	row := tx.QueryRowContext(ctx, `
		INSERT INTO admin_jobs (
			job_type,
			status,
			tenant_id,
			project_id,
			kb_id,
			payload,
			retry_count,
			max_retries,
			requested_by,
			requested_auth_version,
			execution_plane,
			trace_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8, $9, $10, $11)
		RETURNING
			`+jobColumns+`
	`, req.JobType, JobStatusPending, req.TenantID, req.ProjectID, req.KBID, payloadText, req.MaxRetries, req.RequestedBy, req.RequestedAuthVersion, JobPlaneUser, req.TraceID)
	item, err := scanJobItem(row)
	if err != nil {
		return JobItem{}, fmt.Errorf("insert admin job failed: %w", err)
	}

	if req.JobType == "build_graph" && len(targetDocIDs) > 0 {
		kbID := strings.TrimSpace(*req.KBID)
		for _, docID := range targetDocIDs {
			tRow := tx.QueryRowContext(ctx, `
				INSERT INTO admin_job_targets (
					job_id,
					kb_id,
					doc_id,
					state,
					claim_epoch,
					attempt
				)
				VALUES ($1, $2, $3, 'pending', 0, 0)
				RETURNING
					`+jobTargetColumns+`
			`, item.ID, kbID, docID)
			tItem, tErr := scanJobTargetItem(tRow)
			if tErr != nil {
				return JobItem{}, fmt.Errorf("insert admin job target failed: %w", tErr)
			}
			item.Targets = append(item.Targets, tItem)
		}
		summary := computeJobTargetSummary(item.Targets, item.Status)
		item.TargetSummary = &summary
	}

	if err := insertJobAuditLog(ctx, tx, "job_created", item, req.RequestedBy, req.TraceID, req.IPAddress, req.UserAgent, map[string]interface{}{
		"job_type":     item.JobType,
		"status":       item.Status,
		"max_retries":  item.MaxRetries,
		"target_count": len(item.Targets),
	}); err != nil {
		return JobItem{}, err
	}
	if err := c.recordJobAuditEventTx(ctx, tx, fmt.Sprintf("job_create:%d", item.ID), "job_created", item, req.RequestedBy, req.RequestedAuthVersion, req.TraceID, "go_control", "success", nil, map[string]interface{}{
		"job_type":        item.JobType,
		"status":          item.Status,
		"max_retries":     item.MaxRetries,
		"target_count":    len(item.Targets),
		"execution_plane": item.ExecutionPlane,
	}); err != nil {
		return JobItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return JobItem{}, fmt.Errorf("commit create admin job transaction failed: %w", err)
	}
	return item, nil
}

func (c *Client) AddJobTargets(ctx context.Context, jobID int, docIDs []string) error {
	return fmt.Errorf("%w: JOB_TARGETS_FROZEN", ErrJobValidation)
}

func (c *Client) CreateSystemMaintenanceJob(ctx context.Context, req SystemMaintenanceJobRequest) (JobItem, error) {
	if c == nil || c.db == nil {
		return JobItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return JobItem{}, err
	}
	if !req.SystemGovernanceEnabled {
		return JobItem{}, ErrSystemGovernanceDisabled
	}
	req.JobType = strings.TrimSpace(req.JobType)
	if _, ok := systemMaintenanceJobTypes[req.JobType]; !ok {
		return JobItem{}, fmt.Errorf("%w: system maintenance job_type must be clear_kb or reindex", ErrJobValidation)
	}
	if req.ActorOriginUID != nil && *req.ActorOriginUID < 1 {
		return JobItem{}, fmt.Errorf("%w: actor_origin_uid must be >= 1", ErrJobValidation)
	}
	if req.MaxRetries < 0 {
		req.MaxRetries = 0
	}
	if req.MaxRetries > 10 {
		req.MaxRetries = 10
	}
	cleanPayload := sanitizePublicJobPayload(req.Payload)
	payloadText, err := encodeJobObject(cleanPayload)
	if err != nil {
		return JobItem{}, err
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return JobItem{}, fmt.Errorf("begin create system maintenance job transaction failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	row := tx.QueryRowContext(ctx, `
		INSERT INTO admin_jobs (
			job_type,
			status,
			tenant_id,
			project_id,
			kb_id,
			payload,
			retry_count,
			max_retries,
			requested_by,
			requested_auth_version,
			execution_plane,
			trace_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8, NULL, $9, $10)
		RETURNING
			`+jobColumns+`
	`, req.JobType, JobStatusPending, req.TenantID, req.ProjectID, req.KBID, payloadText, req.MaxRetries, req.ActorOriginUID, JobPlaneSystem, req.TraceID)
	item, err := scanJobItem(row)
	if err != nil {
		return JobItem{}, fmt.Errorf("insert system maintenance job failed: %w", err)
	}
	if err := insertJobAuditLog(ctx, tx, "job_created", item, req.ActorOriginUID, req.TraceID, req.IPAddress, req.UserAgent, map[string]interface{}{
		"job_type":         item.JobType,
		"status":           item.Status,
		"max_retries":      item.MaxRetries,
		"execution_plane":  JobPlaneSystem,
		"actor_origin_uid": req.ActorOriginUID,
	}); err != nil {
		return JobItem{}, err
	}
	if err := c.recordJobAuditEventTx(ctx, tx, fmt.Sprintf("job_create:%d", item.ID), "job_created", item, req.ActorOriginUID, nil, req.TraceID, "go_control", "success", nil, map[string]interface{}{
		"job_type":         item.JobType,
		"status":           item.Status,
		"max_retries":      item.MaxRetries,
		"execution_plane":  JobPlaneSystem,
		"actor_origin_uid": req.ActorOriginUID,
	}); err != nil {
		return JobItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return JobItem{}, fmt.Errorf("commit create system maintenance job transaction failed: %w", err)
	}
	return item, nil
}

func (c *Client) AggregateJobTargets(ctx context.Context, jobID int) (JobItem, error) {
	if c == nil || c.db == nil {
		return JobItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return JobItem{}, err
	}
	if jobID <= 0 {
		return JobItem{}, ErrJobNotFound
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return JobItem{}, fmt.Errorf("begin aggregate admin job targets transaction failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	current, err := getJobForUpdate(ctx, tx, jobID)
	if errors.Is(err, sql.ErrNoRows) {
		return JobItem{}, ErrJobNotFound
	}
	if err != nil {
		return JobItem{}, err
	}
	item, err := aggregateJobTargetsTx(ctx, tx, current)
	if err != nil {
		return JobItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return JobItem{}, fmt.Errorf("commit aggregate admin job targets transaction failed: %w", err)
	}
	return item, nil
}

func (c *Client) RetryJob(ctx context.Context, req JobRetryRequest) (JobItem, error) {
	if c == nil || c.db == nil {
		return JobItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return JobItem{}, err
	}
	if req.JobID <= 0 {
		return JobItem{}, ErrJobNotFound
	}
	if err := validateUserAttributionPair(req.OperatorID, req.OperatorAuthVersion, req.RequireAuthVersion); err != nil {
		return JobItem{}, err
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return JobItem{}, fmt.Errorf("begin retry admin job transaction failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	// §P1a lock order: admin_jobs first, then admin_job_targets (ORDER BY kb_id ASC, doc_id ASC)
	current, err := getJobForUpdate(ctx, tx, req.JobID)
	if errors.Is(err, sql.ErrNoRows) {
		return JobItem{}, ErrJobNotFound
	}
	if err != nil {
		return JobItem{}, err
	}
	if current.ExecutionPlane == JobPlaneSystem {
		return JobItem{}, fmt.Errorf("%w: system maintenance job cannot be retried via user endpoint", ErrJobValidation)
	}
	if current.Status != JobStatusFailed && current.Status != JobStatusCancelled {
		return JobItem{}, ErrJobInvalidTransition
	}
	if current.RetryCount >= current.MaxRetries {
		return JobItem{}, ErrJobMaxRetriesReached
	}

	targets, err := loadJobTargetsForUpdate(ctx, tx, req.JobID)
	if err != nil {
		return JobItem{}, err
	}
	if len(targets) > 0 {
		var selectedIDs []int
		if len(req.TargetDocIDs) > 0 {
			wanted, nErr := normalizeTargetDocIDSlice(req.TargetDocIDs)
			if nErr != nil || len(wanted) == 0 {
				return JobItem{}, ErrJobValidation
			}
			byDoc := make(map[string]JobTargetItem, len(targets))
			for _, t := range targets {
				byDoc[t.DocID] = t
			}
			for _, docID := range wanted {
				t, ok := byDoc[docID]
				if !ok {
					return JobItem{}, fmt.Errorf("%w: unknown target doc_id %s", ErrJobValidation, docID)
				}
				if t.State != JobStatusFailed && t.State != JobStatusCancelled {
					return JobItem{}, fmt.Errorf("%w: target doc_id %s is in state %s", ErrJobValidation, docID, t.State)
				}
				selectedIDs = append(selectedIDs, t.ID)
			}
		} else {
			for _, t := range targets {
				if t.State == JobStatusFailed || t.State == JobStatusCancelled {
					selectedIDs = append(selectedIDs, t.ID)
				}
			}
			if len(selectedIDs) == 0 {
				return JobItem{}, fmt.Errorf("%w: no retryable targets found", ErrJobValidation)
			}
		}
		for _, tid := range selectedIDs {
			if _, err := tx.ExecContext(ctx, `
				UPDATE admin_job_targets
				SET state = 'pending',
					claimed_by = NULL,
					claim_expires_at = NULL,
					last_heartbeat_at = NULL,
					started_at = NULL,
					finished_at = NULL,
					error_message = NULL,
					result = NULL,
					updated_at = clock_timestamp()
				WHERE id = $1
			`, tid); err != nil {
				return JobItem{}, fmt.Errorf("reset admin job target for retry failed: %w", err)
			}
		}
	} else if len(req.TargetDocIDs) > 0 {
		return JobItem{}, fmt.Errorf("%w: job has no targets", ErrJobValidation)
	}

	var row *sql.Row
	if req.OperatorID != nil {
		row = tx.QueryRowContext(ctx, `
			UPDATE admin_jobs
			SET
				retry_count = COALESCE(retry_count, 0) + 1,
				run_round = COALESCE(run_round, 1) + 1,
				version = COALESCE(version, 1) + 1,
				cancel_requested = FALSE,
				status = $2,
				error_message = NULL,
				result = NULL,
				started_at = NULL,
				finished_at = NULL,
				claimed_by = NULL,
				claim_expires_at = NULL,
				last_heartbeat_at = NULL,
				requested_by = $3,
				requested_auth_version = $4,
				execution_plane = $5,
				trace_id = COALESCE($6, trace_id),
				updated_at = clock_timestamp()
			WHERE id = $1
			RETURNING
				`+jobColumns+`
		`, req.JobID, JobStatusPending, req.OperatorID, req.OperatorAuthVersion, JobPlaneUser, req.TraceID)
	} else {
		row = tx.QueryRowContext(ctx, `
			UPDATE admin_jobs
			SET
				retry_count = COALESCE(retry_count, 0) + 1,
				run_round = COALESCE(run_round, 1) + 1,
				version = COALESCE(version, 1) + 1,
				cancel_requested = FALSE,
				status = $2,
				error_message = NULL,
				result = NULL,
				started_at = NULL,
				finished_at = NULL,
				claimed_by = NULL,
				claim_expires_at = NULL,
				last_heartbeat_at = NULL,
				execution_plane = $3,
				trace_id = COALESCE($4, trace_id),
				updated_at = clock_timestamp()
			WHERE id = $1
			RETURNING
				`+jobColumns+`
		`, req.JobID, JobStatusPending, JobPlaneUser, req.TraceID)
	}
	item, err := scanJobItem(row)
	if err != nil {
		return JobItem{}, fmt.Errorf("update admin job retry failed: %w", err)
	}
	if len(targets) > 0 {
		reloaded, err := loadJobTargetsForUpdate(ctx, tx, req.JobID)
		if err != nil {
			return JobItem{}, err
		}
		item.Targets = reloaded
		summary := computeJobTargetSummary(reloaded, item.Status)
		item.TargetSummary = &summary
	}
	if err := insertJobAuditLog(ctx, tx, "job_retry_submitted", item, req.OperatorID, req.TraceID, req.IPAddress, req.UserAgent, map[string]interface{}{
		"job_type":       item.JobType,
		"retry_count":    item.RetryCount,
		"max_retries":    item.MaxRetries,
		"run_round":      item.RunRound,
		"version":        item.Version,
		"operator_id":    req.OperatorID,
		"target_doc_ids": req.TargetDocIDs,
	}); err != nil {
		return JobItem{}, err
	}
	if err := c.recordJobAuditEventTx(ctx, tx, fmt.Sprintf("job_retry:%d:r%d:v%d", item.ID, item.RunRound, item.Version), "job_retry_submitted", item, req.OperatorID, req.OperatorAuthVersion, req.TraceID, "go_control", "success", nil, map[string]interface{}{
		"job_type":       item.JobType,
		"retry_count":    item.RetryCount,
		"max_retries":    item.MaxRetries,
		"run_round":      item.RunRound,
		"version":        item.Version,
		"operator_id":    req.OperatorID,
		"target_doc_ids": req.TargetDocIDs,
	}); err != nil {
		return JobItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return JobItem{}, fmt.Errorf("commit retry admin job transaction failed: %w", err)
	}
	return item, nil
}

func (c *Client) CancelJob(ctx context.Context, req JobCancelRequest) (JobItem, error) {
	if c == nil || c.db == nil {
		return JobItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return JobItem{}, err
	}
	if req.JobID <= 0 {
		return JobItem{}, ErrJobNotFound
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return JobItem{}, fmt.Errorf("begin cancel admin job transaction failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	// §P1a lock order: admin_jobs first, then admin_job_targets (ORDER BY kb_id ASC, doc_id ASC)
	current, err := getJobForUpdate(ctx, tx, req.JobID)
	if errors.Is(err, sql.ErrNoRows) {
		return JobItem{}, ErrJobNotFound
	}
	if err != nil {
		return JobItem{}, err
	}
	targets, err := loadJobTargetsForUpdate(ctx, tx, req.JobID)
	if err != nil {
		return JobItem{}, err
	}

	var item JobItem
	if len(req.TargetDocIDs) == 0 {
		if current.Status == JobStatusCancelled {
			if len(targets) > 0 {
				current.Targets = targets
				summary := computeJobTargetSummary(targets, current.Status)
				current.TargetSummary = &summary
			}
			return current, nil
		}
		if current.Status != JobStatusPending && current.Status != JobStatusRunning {
			return JobItem{}, ErrJobInvalidTransition
		}

		if len(targets) > 0 {
			for _, t := range targets {
				if t.State == JobStatusPending || t.State == JobStatusRunning {
					if _, err := tx.ExecContext(ctx, `
						UPDATE admin_job_targets
						SET state = 'cancelled',
							claimed_by = NULL,
							claim_expires_at = NULL,
							last_heartbeat_at = clock_timestamp(),
							finished_at = COALESCE(finished_at, clock_timestamp()),
							updated_at = clock_timestamp()
						WHERE id = $1
					`, t.ID); err != nil {
						return JobItem{}, fmt.Errorf("cancel admin job target failed: %w", err)
					}
				}
			}
			row := tx.QueryRowContext(ctx, `
				UPDATE admin_jobs
				SET cancel_requested = TRUE,
					claimed_by = NULL,
					claim_expires_at = NULL,
					trace_id = COALESCE($2, trace_id),
					updated_at = clock_timestamp()
				WHERE id = $1
				RETURNING
					`+jobColumns+`
			`, req.JobID, req.TraceID)
			updatedParent, scanErr := scanJobItem(row)
			if scanErr != nil {
				return JobItem{}, fmt.Errorf("mark parent cancel_requested failed: %w", scanErr)
			}
			item, err = aggregateJobTargetsTx(ctx, tx, updatedParent)
			if err != nil {
				return JobItem{}, err
			}
		} else {
			row := tx.QueryRowContext(ctx, `
				UPDATE admin_jobs
				SET
					status = $2,
					cancel_requested = TRUE,
					claimed_by = NULL,
					claim_expires_at = NULL,
					last_heartbeat_at = clock_timestamp(),
					finished_at = clock_timestamp(),
					version = COALESCE(version, 1) + 1,
					trace_id = COALESCE($3, trace_id),
					updated_at = clock_timestamp()
				WHERE id = $1
				RETURNING
					`+jobColumns+`
			`, req.JobID, JobStatusCancelled, req.TraceID)
			item, err = scanJobItem(row)
			if err != nil {
				return JobItem{}, fmt.Errorf("update admin job cancel failed: %w", err)
			}
		}
	} else {
		if len(targets) == 0 {
			return JobItem{}, fmt.Errorf("%w: job has no targets", ErrJobValidation)
		}
		wanted, nErr := normalizeTargetDocIDSlice(req.TargetDocIDs)
		if nErr != nil || len(wanted) == 0 {
			return JobItem{}, ErrJobValidation
		}
		byDoc := make(map[string]JobTargetItem, len(targets))
		for _, t := range targets {
			byDoc[t.DocID] = t
		}
		requestedTargets := make([]JobTargetItem, 0, len(wanted))
		for _, docID := range wanted {
			t, ok := byDoc[docID]
			if !ok {
				return JobItem{}, fmt.Errorf("%w: unknown target doc_id %s", ErrJobValidation, docID)
			}
			requestedTargets = append(requestedTargets, t)
		}

		// ADV-7A-01: if all requested targets are already cancelled, return idempotently without mutating DB
		allCancelled := true
		var cancellableIDs []int
		for _, t := range requestedTargets {
			if t.State != JobStatusCancelled {
				allCancelled = false
			}
			if t.State == JobStatusPending || t.State == JobStatusRunning {
				cancellableIDs = append(cancellableIDs, t.ID)
			}
		}
		if allCancelled {
			current.Targets = targets
			summary := computeJobTargetSummary(targets, current.Status)
			current.TargetSummary = &summary
			return current, nil
		}
		if len(cancellableIDs) == 0 {
			return JobItem{}, ErrJobInvalidTransition
		}

		cancelledSet := make(map[int]struct{}, len(cancellableIDs))
		for _, tid := range cancellableIDs {
			cancelledSet[tid] = struct{}{}
			if _, err := tx.ExecContext(ctx, `
				UPDATE admin_job_targets
				SET state = 'cancelled',
					claimed_by = NULL,
					claim_expires_at = NULL,
					last_heartbeat_at = clock_timestamp(),
					finished_at = COALESCE(finished_at, clock_timestamp()),
					updated_at = clock_timestamp()
				WHERE id = $1
			`, tid); err != nil {
				return JobItem{}, fmt.Errorf("cancel selected admin job target failed: %w", err)
			}
		}

		remainingActive := false
		for _, t := range targets {
			if _, wasCancelled := cancelledSet[t.ID]; wasCancelled {
				continue
			}
			if t.State == JobStatusPending || t.State == JobStatusRunning {
				remainingActive = true
				break
			}
		}

		var updatedParent JobItem
		if !remainingActive {
			row := tx.QueryRowContext(ctx, `
				UPDATE admin_jobs
				SET cancel_requested = TRUE,
					claimed_by = NULL,
					claim_expires_at = NULL,
					trace_id = COALESCE($2, trace_id),
					updated_at = clock_timestamp()
				WHERE id = $1
				RETURNING
					`+jobColumns+`
			`, req.JobID, req.TraceID)
			updatedParent, err = scanJobItem(row)
			if err != nil {
				return JobItem{}, fmt.Errorf("update parent cancel_requested failed: %w", err)
			}
		} else if req.TraceID != nil {
			row := tx.QueryRowContext(ctx, `
				UPDATE admin_jobs
				SET trace_id = COALESCE($2, trace_id),
					updated_at = clock_timestamp()
				WHERE id = $1
				RETURNING
					`+jobColumns+`
			`, req.JobID, req.TraceID)
			updatedParent, err = scanJobItem(row)
			if err != nil {
				return JobItem{}, fmt.Errorf("update parent trace_id on target cancel failed: %w", err)
			}
		} else {
			updatedParent = current
		}
		item, err = aggregateJobTargetsTx(ctx, tx, updatedParent)
		if err != nil {
			return JobItem{}, err
		}
	}

	if err := insertJobAuditLog(ctx, tx, "job_cancelled", item, req.OperatorID, req.TraceID, req.IPAddress, req.UserAgent, map[string]interface{}{
		"job_type":         item.JobType,
		"status":           item.Status,
		"target_doc_ids":   req.TargetDocIDs,
		"cancel_requested": item.CancelRequested,
	}); err != nil {
		return JobItem{}, err
	}
	if err := c.recordJobAuditEventTx(ctx, tx, fmt.Sprintf("job_cancel:%d:v%d:%s", item.ID, item.Version, randomAuditHex16()), "job_cancelled", item, req.OperatorID, nil, req.TraceID, "go_control", "success", nil, map[string]interface{}{
		"job_type":         item.JobType,
		"status":           item.Status,
		"target_doc_ids":   req.TargetDocIDs,
		"cancel_requested": item.CancelRequested,
	}); err != nil {
		return JobItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return JobItem{}, fmt.Errorf("commit cancel admin job transaction failed: %w", err)
	}
	return item, nil
}

func (c *Client) ListJobs(ctx context.Context, query JobListQuery) (JobListResult, error) {
	if c == nil || c.db == nil {
		return JobListResult{}, errors.New("admin store is not initialized")
	}
	page, pageSize := normalizeJobPagination(query.Page, query.PageSize)
	query.Page = page
	query.PageSize = pageSize
	where, args := buildJobWhere(query)

	var total int
	if err := c.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM admin_jobs j"+where, args...).Scan(&total); err != nil {
		return JobListResult{}, fmt.Errorf("count admin jobs failed: %w", err)
	}

	listArgs := append([]interface{}{}, args...)
	limitIndex := len(listArgs) + 1
	offsetIndex := len(listArgs) + 2
	listArgs = append(listArgs, pageSize, (page-1)*pageSize)
	rows, err := c.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT
			`+jobColumns+`
		FROM admin_jobs j%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, limitIndex, offsetIndex), listArgs...)
	if err != nil {
		return JobListResult{}, fmt.Errorf("query admin jobs failed: %w", err)
	}
	defer rows.Close()

	items := []JobItem{}
	for rows.Next() {
		item, err := scanJobItem(rows)
		if err != nil {
			return JobListResult{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return JobListResult{}, fmt.Errorf("iterate admin jobs failed: %w", err)
	}
	return JobListResult{Items: items, Total: total}, nil
}

func (c *Client) GetJob(ctx context.Context, jobID int) (JobItem, error) {
	if c == nil || c.db == nil {
		return JobItem{}, errors.New("admin store is not initialized")
	}
	if jobID <= 0 {
		return JobItem{}, ErrJobNotFound
	}
	row := c.db.QueryRowContext(ctx, `
		SELECT
			`+jobColumns+`
		FROM admin_jobs
		WHERE id = $1
		LIMIT 1
	`, jobID)
	item, err := scanJobItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return JobItem{}, ErrJobNotFound
	}
	if err != nil {
		return JobItem{}, err
	}
	targets, err := loadJobTargets(ctx, c.db, jobID)
	if err != nil {
		return JobItem{}, err
	}
	if len(targets) > 0 {
		item.Targets = targets
		summary := computeJobTargetSummary(targets, item.Status)
		item.TargetSummary = &summary
	}
	return item, nil
}

func (c *Client) ListJobLogs(ctx context.Context, jobID int, page int, pageSize int) (JobLogListResult, error) {
	if c == nil || c.db == nil {
		return JobLogListResult{}, errors.New("admin store is not initialized")
	}
	if jobID <= 0 {
		return JobLogListResult{}, ErrJobNotFound
	}
	var exists int
	if err := c.db.QueryRowContext(ctx, "SELECT id FROM admin_jobs WHERE id = $1 LIMIT 1", jobID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return JobLogListResult{}, ErrJobNotFound
	} else if err != nil {
		return JobLogListResult{}, fmt.Errorf("check admin job exists failed: %w", err)
	}
	page, pageSize = normalizeJobLogPagination(page, pageSize)

	var total int
	if err := c.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM admin_logs
		WHERE resource = 'job' AND resource_id = $1
	`, fmt.Sprintf("%d", jobID)).Scan(&total); err != nil {
		return JobLogListResult{}, fmt.Errorf("count admin job logs failed: %w", err)
	}

	rows, err := c.db.QueryContext(ctx, `
		SELECT
			id,
			action,
			COALESCE(status, 'success'),
			error_message,
			trace_id,
			operator_id,
			created_at,
			details
		FROM admin_logs
		WHERE resource = 'job' AND resource_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, fmt.Sprintf("%d", jobID), pageSize, (page-1)*pageSize)
	if err != nil {
		return JobLogListResult{}, fmt.Errorf("query admin job logs failed: %w", err)
	}
	defer rows.Close()

	items := []JobLogItem{}
	for rows.Next() {
		item, err := scanJobLogItem(rows)
		if err != nil {
			return JobLogListResult{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return JobLogListResult{}, fmt.Errorf("iterate admin job logs failed: %w", err)
	}
	return JobLogListResult{Items: items, Total: total}, nil
}

type jobRowScanner interface {
	Scan(dest ...interface{}) error
}

func scanJobItem(scanner jobRowScanner) (JobItem, error) {
	var item JobItem
	var tenantID sql.NullString
	var projectID sql.NullString
	var kbID sql.NullString
	var payload sql.NullString
	var result sql.NullString
	var errorMessage sql.NullString
	var requestedBy sql.NullInt64
	var requestedAuthVersion sql.NullInt64
	var executionPlane sql.NullString
	var traceID sql.NullString
	var startedAt sql.NullTime
	var finishedAt sql.NullTime
	var updatedAt sql.NullTime
	var targetsHash sql.NullString
	if err := scanner.Scan(
		&item.ID,
		&item.JobType,
		&item.Status,
		&tenantID,
		&projectID,
		&kbID,
		&payload,
		&result,
		&errorMessage,
		&item.RetryCount,
		&item.MaxRetries,
		&requestedBy,
		&requestedAuthVersion,
		&executionPlane,
		&traceID,
		&startedAt,
		&finishedAt,
		&item.CreatedAt,
		&updatedAt,
		&item.ClaimEpoch,
		&item.RunRound,
		&item.Version,
		&item.CancelRequested,
		&targetsHash,
	); err != nil {
		return JobItem{}, err
	}
	item.TenantID = stringPtrFromNull(tenantID)
	item.ProjectID = stringPtrFromNull(projectID)
	item.KBID = stringPtrFromNull(kbID)
	item.Payload = parseObjectJSONOrEmpty(stringPtrFromNull(payload))
	item.Result = parseObjectJSONOrNil(stringPtrFromNull(result))
	item.ErrorMessage = stringPtrFromNull(errorMessage)
	item.RequestedBy = intPtrFromNull(requestedBy)
	if requestedAuthVersion.Valid {
		v := requestedAuthVersion.Int64
		item.RequestedAuthVersion = &v
	}
	if plane := strings.TrimSpace(executionPlane.String); executionPlane.Valid && plane != "" {
		item.ExecutionPlane = plane
	} else {
		item.ExecutionPlane = JobPlaneUser
	}
	item.TraceID = stringPtrFromNull(traceID)
	item.TargetsHash = stringPtrFromNull(targetsHash)
	if startedAt.Valid {
		value := startedAt.Time
		item.StartedAt = &value
	}
	if finishedAt.Valid {
		value := finishedAt.Time
		item.FinishedAt = &value
	}
	if updatedAt.Valid {
		value := updatedAt.Time
		item.UpdatedAt = &value
	}
	if item.Result != nil {
		if rawSum, ok := item.Result["target_summary"]; ok && rawSum != nil {
			if encoded, err := json.Marshal(rawSum); err == nil {
				var sum JobTargetSummary
				if json.Unmarshal(encoded, &sum) == nil {
					item.TargetSummary = &sum
				}
			}
		}
	}
	return item, nil
}

func scanJobTargetItem(scanner jobRowScanner) (JobTargetItem, error) {
	var item JobTargetItem
	var claimedBy sql.NullString
	var claimExpiresAt sql.NullTime
	var lastHeartbeatAt sql.NullTime
	var sourceVersion sql.NullInt64
	var deleteEpoch sql.NullInt64
	var expectedCurrentVersion sql.NullInt64
	var publicationRef sql.NullString
	var result sql.NullString
	var errorMessage sql.NullString
	var startedAt sql.NullTime
	var finishedAt sql.NullTime
	var updatedAt sql.NullTime
	if err := scanner.Scan(
		&item.ID,
		&item.JobID,
		&item.KBID,
		&item.DocID,
		&item.State,
		&item.ClaimEpoch,
		&item.Attempt,
		&claimedBy,
		&claimExpiresAt,
		&lastHeartbeatAt,
		&sourceVersion,
		&deleteEpoch,
		&expectedCurrentVersion,
		&publicationRef,
		&item.NoOp,
		&result,
		&errorMessage,
		&startedAt,
		&finishedAt,
		&item.CreatedAt,
		&updatedAt,
	); err != nil {
		return JobTargetItem{}, err
	}
	item.ClaimedBy = stringPtrFromNull(claimedBy)
	if claimExpiresAt.Valid {
		v := claimExpiresAt.Time
		item.ClaimExpiresAt = &v
	}
	if lastHeartbeatAt.Valid {
		v := lastHeartbeatAt.Time
		item.LastHeartbeatAt = &v
	}
	if sourceVersion.Valid {
		v := sourceVersion.Int64
		item.SourceVersion = &v
	}
	if deleteEpoch.Valid {
		v := deleteEpoch.Int64
		item.DeleteEpoch = &v
	}
	if expectedCurrentVersion.Valid {
		v := expectedCurrentVersion.Int64
		item.ExpectedCurrentVersion = &v
	}
	item.PublicationRef = stringPtrFromNull(publicationRef)
	item.Result = parseObjectJSONOrNil(stringPtrFromNull(result))
	item.ErrorMessage = stringPtrFromNull(errorMessage)
	if startedAt.Valid {
		v := startedAt.Time
		item.StartedAt = &v
	}
	if finishedAt.Valid {
		v := finishedAt.Time
		item.FinishedAt = &v
	}
	if updatedAt.Valid {
		v := updatedAt.Time
		item.UpdatedAt = &v
	}
	return item, nil
}

func scanJobLogItem(scanner jobRowScanner) (JobLogItem, error) {
	var item JobLogItem
	var errorMessage sql.NullString
	var traceID sql.NullString
	var operatorID sql.NullInt64
	var details sql.NullString
	if err := scanner.Scan(
		&item.ID,
		&item.Action,
		&item.Status,
		&errorMessage,
		&traceID,
		&operatorID,
		&item.CreatedAt,
		&details,
	); err != nil {
		return JobLogItem{}, err
	}
	item.ErrorMessage = stringPtrFromNull(errorMessage)
	item.TraceID = stringPtrFromNull(traceID)
	item.OperatorID = intPtrFromNull(operatorID)
	item.Details = parseObjectJSONOrNil(stringPtrFromNull(details))
	return item, nil
}

type targetQuerier interface {
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
}

func loadJobTargetsWithQuery(ctx context.Context, q targetQuerier, sqlQuery string, jobID int) ([]JobTargetItem, error) {
	rows, err := q.QueryContext(ctx, sqlQuery, jobID)
	if err != nil {
		return nil, fmt.Errorf("query admin job targets failed: %w", err)
	}
	defer rows.Close()
	targets := []JobTargetItem{}
	for rows.Next() {
		t, err := scanJobTargetItem(rows)
		if err != nil {
			return nil, fmt.Errorf("scan admin job target failed: %w", err)
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin job targets failed: %w", err)
	}
	return targets, nil
}

func loadJobTargets(ctx context.Context, db *sql.DB, jobID int) ([]JobTargetItem, error) {
	return loadJobTargetsWithQuery(ctx, db, `
		SELECT
			`+jobTargetColumns+`
		FROM admin_job_targets
		WHERE job_id = $1
		ORDER BY kb_id ASC, doc_id ASC
	`, jobID)
}

func loadJobTargetsForUpdate(ctx context.Context, tx *sql.Tx, jobID int) ([]JobTargetItem, error) {
	return loadJobTargetsWithQuery(ctx, tx, `
		SELECT
			`+jobTargetColumns+`
		FROM admin_job_targets
		WHERE job_id = $1
		ORDER BY kb_id ASC, doc_id ASC
		FOR UPDATE
	`, jobID)
}

func computeJobTargetSummary(targets []JobTargetItem, currentParentStatus string) JobTargetSummary {
	summary := JobTargetSummary{
		Total:          len(targets),
		PendingIDs:     []string{},
		RunningIDs:     []string{},
		SucceededIDs:   []string{},
		FailedIDs:      []string{},
		CancelledIDs:   []string{},
		SkippedNoopIDs: []string{},
	}
	for _, t := range targets {
		switch t.State {
		case JobStatusPending:
			summary.Pending++
			summary.PendingIDs = append(summary.PendingIDs, t.DocID)
		case JobStatusRunning:
			summary.Running++
			summary.RunningIDs = append(summary.RunningIDs, t.DocID)
		case JobStatusSucceeded:
			summary.Succeeded++
			summary.SucceededIDs = append(summary.SucceededIDs, t.DocID)
			if t.NoOp {
				summary.NoOp++
				summary.SkippedNoopIDs = append(summary.SkippedNoopIDs, t.DocID)
			}
		case JobStatusFailed:
			summary.Failed++
			summary.FailedIDs = append(summary.FailedIDs, t.DocID)
		case JobStatusCancelled:
			summary.Cancelled++
			summary.CancelledIDs = append(summary.CancelledIDs, t.DocID)
		}
	}
	switch {
	case summary.Pending > 0 || summary.Running > 0:
		summary.Outcome = "in_progress"
	case summary.Failed > 0:
		if summary.Succeeded > 0 {
			summary.Outcome = "partial_success"
		} else {
			summary.Outcome = "failed"
		}
	case summary.Cancelled > 0:
		if summary.Succeeded > 0 {
			summary.Outcome = "partial_success"
		} else {
			summary.Outcome = "cancelled"
		}
	default:
		if summary.Total > 0 && summary.NoOp == summary.Total {
			summary.Outcome = "no_op"
		} else {
			summary.Outcome = "succeeded"
		}
	}
	_ = currentParentStatus
	return summary
}

func derivedParentStatusFromSummary(summary JobTargetSummary, currentParentStatus string) (string, bool) {
	if summary.Pending > 0 || summary.Running > 0 {
		if summary.Running == 0 && summary.Succeeded == 0 && summary.Failed == 0 && currentParentStatus == JobStatusPending {
			return JobStatusPending, false
		}
		return JobStatusRunning, false
	}
	if summary.Failed > 0 {
		return JobStatusFailed, true
	}
	if summary.Cancelled > 0 {
		return JobStatusCancelled, true
	}
	return JobStatusSucceeded, true
}

func aggregateJobTargetsTx(ctx context.Context, tx *sql.Tx, current JobItem) (JobItem, error) {
	targets, err := loadJobTargetsForUpdate(ctx, tx, current.ID)
	if err != nil {
		return JobItem{}, err
	}
	if len(targets) == 0 {
		return current, nil
	}
	summary := computeJobTargetSummary(targets, current.Status)
	derivedStatus, terminal := derivedParentStatusFromSummary(summary, current.Status)

	existingResult := map[string]interface{}{}
	for k, v := range current.Result {
		existingResult[k] = v
	}
	existingResult["target_summary"] = summary
	existingResult["outcome"] = summary.Outcome
	resultText, err := encodeJobObject(existingResult)
	if err != nil {
		return JobItem{}, err
	}

	row := tx.QueryRowContext(ctx, `
		UPDATE admin_jobs
		SET
			status = $2,
			result = $3,
			claimed_by = CASE WHEN $4 THEN NULL ELSE claimed_by END,
			claim_expires_at = CASE WHEN $4 THEN NULL ELSE claim_expires_at END,
			finished_at = CASE WHEN $4 THEN COALESCE(finished_at, clock_timestamp()) ELSE NULL END,
			last_heartbeat_at = CASE WHEN $4 THEN clock_timestamp() ELSE last_heartbeat_at END,
			version = COALESCE(version, 1) + 1,
			updated_at = clock_timestamp()
		WHERE id = $1
		RETURNING
			`+jobColumns+`
	`, current.ID, derivedStatus, resultText, terminal)
	item, err := scanJobItem(row)
	if err != nil {
		return JobItem{}, fmt.Errorf("aggregate admin job targets update failed: %w", err)
	}
	item.Targets = targets
	item.TargetSummary = &summary
	return item, nil
}

func buildJobWhere(query JobListQuery) (string, []interface{}) {
	clauses := []string{}
	args := []interface{}{}
	if jobType := strings.TrimSpace(query.JobType); jobType != "" {
		args = append(args, jobType)
		clauses = append(clauses, fmt.Sprintf("j.job_type = $%d", len(args)))
	}
	if status := strings.TrimSpace(query.Status); status != "" {
		args = append(args, status)
		clauses = append(clauses, fmt.Sprintf("j.status = $%d", len(args)))
	}
	if tenantID := strings.TrimSpace(query.TenantID); tenantID != "" {
		args = append(args, tenantID)
		clauses = append(clauses, fmt.Sprintf("j.tenant_id = $%d", len(args)))
	}
	if projectID := strings.TrimSpace(query.ProjectID); projectID != "" {
		args = append(args, projectID)
		clauses = append(clauses, fmt.Sprintf("j.project_id = $%d", len(args)))
	}
	if kbID := strings.TrimSpace(query.KBID); kbID != "" {
		args = append(args, kbID)
		clauses = append(clauses, fmt.Sprintf("j.kb_id = $%d", len(args)))
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func normalizeJobPagination(page int, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func normalizeJobLogPagination(page int, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func parseObjectJSONOrEmpty(value *string) map[string]interface{} {
	parsed := parseObjectJSONOrNil(value)
	if parsed == nil {
		return map[string]interface{}{}
	}
	return parsed
}

func parseObjectJSONOrNil(value *string) map[string]interface{} {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	parsed := parseNullableJSON(value)
	if asMap, ok := parsed.(map[string]interface{}); ok {
		return asMap
	}
	if parsed != nil {
		return map[string]interface{}{"raw": parsed}
	}
	return map[string]interface{}{"raw": *value}
}

func validateJobCreateRequest(req JobCreateRequest) error {
	if plane := strings.TrimSpace(req.ExecutionPlane); plane != "" && plane != JobPlaneUser {
		return fmt.Errorf("%w: CreateJob only accepts user execution_plane", ErrJobValidation)
	}
	if _, ok := supportedJobTypes[req.JobType]; !ok {
		return ErrJobValidation
	}
	if req.MaxRetries < 0 || req.MaxRetries > 20 {
		return ErrJobValidation
	}
	for _, value := range []*string{req.TenantID, req.ProjectID, req.KBID} {
		if value != nil && len(strings.TrimSpace(*value)) > 100 {
			return ErrJobValidation
		}
	}
	return nil
}

func encodeJobObject(value map[string]interface{}) (string, error) {
	if value == nil {
		value = map[string]interface{}{}
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode admin job payload failed: %w", err)
	}
	return string(encoded), nil
}

func getJobForUpdate(ctx context.Context, tx *sql.Tx, jobID int) (JobItem, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT
			`+jobColumns+`
		FROM admin_jobs
		WHERE id = $1
		LIMIT 1
		FOR UPDATE
	`, jobID)
	item, err := scanJobItem(row)
	if err != nil {
		return JobItem{}, err
	}
	return item, nil
}

func insertJobAuditLog(ctx context.Context, tx *sql.Tx, action string, job JobItem, operatorID *int, traceID *string, ipAddress *string, userAgent *string, details map[string]interface{}) error {
	return insertJobAuditLogEntry(ctx, tx, action, job, operatorID, traceID, ipAddress, userAgent, details, "success", nil)
}

func insertJobAuditLogEntry(ctx context.Context, tx *sql.Tx, action string, job JobItem, operatorID *int, traceID *string, ipAddress *string, userAgent *string, details map[string]interface{}, status string, errorMessage *string) error {
	encodedDetails, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("encode job audit details failed: %w", err)
	}
	userID := operatorID
	if userID == nil {
		userID = job.RequestedBy
	}
	tenantID := job.TenantID
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_logs (
			user_id,
			operator_id,
			tenant_id,
			trace_id,
			action,
			resource,
			resource_id,
			details,
			ip_address,
			user_agent,
			status,
			error_message
		)
		VALUES ($1, $1, $2, $3, $4, 'job', $5, $6, $7, $8, $9, $10)
	`, userID, tenantID, traceIDOrJobTrace(traceID, job.TraceID), action, fmt.Sprintf("%d", job.ID), string(encodedDetails), ipAddress, userAgent, status, errorMessage); err != nil {
		return fmt.Errorf("insert job audit log failed: %w", err)
	}
	return nil
}

func (c *Client) recordJobAuditEventTx(ctx context.Context, tx *sql.Tx, eventID string, action string, job JobItem, actorID *int, actorAuthVersion *int64, traceID *string, sourcePlane string, outcome string, errorCode *string, details map[string]interface{}) error {
	rid := fmt.Sprintf("%d", job.ID)
	scopeType := ""
	if job.KBID == nil && job.ProjectID == nil && job.TenantID == nil {
		scopeType = "system"
	}
	_, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          eventID,
		TraceID:          traceIDOrJobTrace(traceID, job.TraceID),
		ActorID:          actorID,
		ActorAuthVersion: actorAuthVersion,
		ScopeType:        scopeType,
		TenantID:         job.TenantID,
		ProjectID:        job.ProjectID,
		KBID:             job.KBID,
		Action:           action,
		Resource:         "job",
		ResourceID:       &rid,
		Outcome:          outcome,
		ErrorCode:        errorCode,
		SourcePlane:      sourcePlane,
		DeliveryMode:     "same_tx",
		Details:          details,
	})
	return err
}

func traceIDOrJobTrace(primary *string, fallback *string) *string {
	if primary != nil && strings.TrimSpace(*primary) != "" {
		return primary
	}
	return fallback
}
