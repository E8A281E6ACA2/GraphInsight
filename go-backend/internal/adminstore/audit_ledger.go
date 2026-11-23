package adminstore

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
)

const (
	defaultAuditSpillMaxBytes     int64 = 4 * 1024 * 1024 // 4 MiB (ADV-11A-V2-01)
	defaultAuditSpillMaxLineBytes int   = 65536           // 64 KiB (ADV-11A-V2-01)
	defaultSpillReplayBatchSize   int   = 100
)

type AuditEventRequest struct {
	EventID          string
	TraceID          *string
	ActorID          *int
	ActorSubject     *string
	ActorAuthVersion *int64
	ScopeType        string
	TenantID         *string
	ProjectID        *string
	KBID             *string
	Action           string
	Resource         string
	ResourceID       *string
	Outcome          string
	ErrorCode        *string
	SourcePlane      string
	DeliveryMode     string
	Details          map[string]interface{}
	OccurredAt       *time.Time
}

type AuditEventItem struct {
	ID               int64                  `json:"id"`
	EventID          string                 `json:"event_id"`
	TraceID          *string                `json:"trace_id,omitempty"`
	ActorID          *int                   `json:"actor_id,omitempty"`
	ActorSubject     *string                `json:"actor_subject,omitempty"`
	ActorAuthVersion *int64                 `json:"actor_auth_version,omitempty"`
	ScopeType        string                 `json:"scope_type"`
	TenantID         *string                `json:"tenant_id,omitempty"`
	ProjectID        *string                `json:"project_id,omitempty"`
	KBID             *string                `json:"kb_id,omitempty"`
	Action           string                 `json:"action"`
	Resource         string                 `json:"resource"`
	ResourceID       *string                `json:"resource_id,omitempty"`
	Outcome          string                 `json:"outcome"`
	ErrorCode        *string                `json:"error_code,omitempty"`
	SourcePlane      string                 `json:"source_plane"`
	DeliveryMode     string                 `json:"delivery_mode"`
	Details          map[string]interface{} `json:"details"`
	OccurredAt       time.Time              `json:"occurred_at"`
	PersistedAt      time.Time              `json:"persisted_at"`
}

type AuditEventListQuery struct {
	TraceID   string
	EventID   string
	Action    string
	Outcome   string
	Resource  string
	TenantID  string
	ProjectID string
	KBID      string
	ActorID   *int
	Page      int
	PageSize  int
}

type AuditEventListResult struct {
	Items []AuditEventItem `json:"items"`
	Total int              `json:"total"`
}

type RejectionAuditOutcome struct {
	State           string `json:"state"`
	EventID         string `json:"event_id"`
	TraceID         string `json:"trace_id,omitempty"`
	GapAlertEmitted bool   `json:"gap_alert_emitted"`
	Err             error  `json:"-"`
}

type AuditDurabilityAlert struct {
	AlertCode string    `json:"alert_code"`
	EventID   string    `json:"event_id"`
	TraceID   string    `json:"trace_id,omitempty"`
	Action    string    `json:"action"`
	ErrorCode string    `json:"error_code,omitempty"`
	Reason    string    `json:"reason"`
	GapCount  int64     `json:"gap_count"`
	At        time.Time `json:"at"`
}

type AuditObservabilitySnapshot struct {
	SpillBufferedCount         int64      `json:"spill_buffered_count"`
	SpillReplayedCount         int64      `json:"spill_replayed_count"`
	QuarantinedSpillLinesCount int64      `json:"quarantined_spill_lines_count"`
	DurabilityGapCount         int64      `json:"durability_gap_count"`
	SpillPendingLines          int        `json:"spill_pending_lines"`
	LastGapEventID             string     `json:"last_gap_event_id,omitempty"`
	LastGapTraceID             string     `json:"last_gap_trace_id,omitempty"`
	LastGapReason              string     `json:"last_gap_reason,omitempty"`
	LastGapAt                  *time.Time `json:"last_gap_at,omitempty"`
}

type ReplayResult struct {
	ReplayedCount    int `json:"replayed_count"`
	DuplicateSkipped int `json:"duplicate_skipped"`
	TornSkipped      int `json:"torn_skipped"`
	RemainingLines   int `json:"remaining_lines"`
}

type SpillAuditRecord struct {
	SchemaVersion    int                    `json:"schema_version"`
	EventID          string                 `json:"event_id"`
	TraceID          *string                `json:"trace_id,omitempty"`
	ActorID          *int                   `json:"actor_id,omitempty"`
	ActorSubject     *string                `json:"actor_subject,omitempty"`
	ActorAuthVersion *int64                 `json:"actor_auth_version,omitempty"`
	ScopeType        string                 `json:"scope_type"`
	TenantID         *string                `json:"tenant_id,omitempty"`
	ProjectID        *string                `json:"project_id,omitempty"`
	KBID             *string                `json:"kb_id,omitempty"`
	Action           string                 `json:"action"`
	Resource         string                 `json:"resource"`
	ResourceID       *string                `json:"resource_id,omitempty"`
	Outcome          string                 `json:"outcome"`
	ErrorCode        *string                `json:"error_code,omitempty"`
	SourcePlane      string                 `json:"source_plane"`
	Details          map[string]interface{} `json:"details"`
	OccurredAt       time.Time              `json:"occurred_at"`
}

type GlobalAuditAuthzResult struct {
	Allowed     bool
	UserID      int
	Subject     string
	AuthVersion int64
	ErrorCode   string
}

type TenantProjectPair struct {
	TenantID  string
	ProjectID string
}

type ScopeKBTuple struct {
	TenantID  string
	ProjectID string
	KBID      string
}

type AuditReadScopes struct {
	UserID      int
	Subject     string
	AuthVersion int64
	HasGlobal   bool
	Tenants     map[string]struct{}
	Projects    []TenantProjectPair
	KBs         []ScopeKBTuple
	ErrorCode   string
}

type auditRuntimeState struct {
	redactor     *AuditRedactor
	spillMu      sync.Mutex
	spillPath    string
	spillMaxB    int64
	spillMaxLine int

	spillBufferedCount atomic.Int64
	spillReplayedCount atomic.Int64
	quarantinedCount   atomic.Int64
	durabilityGapCount atomic.Int64

	metaMu        sync.RWMutex
	lastGapEvent  string
	lastGapTrace  string
	lastGapReason string
	lastGapAt     *time.Time
	alertHook     func(AuditDurabilityAlert)
	faultHook     func(ctx context.Context, stage string) error
	logger        *slog.Logger
}

func newAuditRuntimeState(cfg config.Config, logger *slog.Logger) *auditRuntimeState {
	st := &auditRuntimeState{
		redactor:     NewAuditRedactor(),
		spillPath:    strings.TrimSpace(cfg.AuditRejectionSpillPath),
		spillMaxB:    normalizeSpillMaxBytes(cfg.AuditRejectionSpillMaxBytes),
		spillMaxLine: normalizeSpillMaxLineBytes(cfg.AuditRejectionSpillMaxLineBytes),
		logger:       logger,
	}
	st.redactor.RegisterSecret(cfg.AdminSecretKey)
	st.redactor.RegisterSecret(cfg.AIAPIKey)
	st.redactor.RegisterSecret(cfg.InternalServiceSecret)
	return st
}

func normalizeSpillMaxBytes(v int64) int64 {
	if v <= 0 {
		return defaultAuditSpillMaxBytes
	}
	return v
}

func normalizeSpillMaxLineBytes(v int) int {
	if v <= 0 {
		return defaultAuditSpillMaxLineBytes
	}
	return v
}

func (c *Client) auditRuntime() *auditRuntimeState {
	if c == nil {
		return nil
	}
	c.auditMu.Lock()
	defer c.auditMu.Unlock()
	if c.auditRuntimePtr == nil {
		c.auditRuntimePtr = newAuditRuntimeState(config.Config{}, slog.Default())
	}
	return c.auditRuntimePtr
}

func (c *Client) initAuditFromConfig(cfg config.Config) {
	if c == nil {
		return
	}
	c.auditMu.Lock()
	defer c.auditMu.Unlock()
	c.auditRuntimePtr = newAuditRuntimeState(cfg, slog.Default())
}

func (c *Client) ConfigureAuditSpill(path string, maxBytes int64, maxLineBytes int) {
	st := c.auditRuntime()
	if st == nil {
		return
	}
	st.spillMu.Lock()
	defer st.spillMu.Unlock()
	st.spillPath = strings.TrimSpace(path)
	st.spillMaxB = normalizeSpillMaxBytes(maxBytes)
	st.spillMaxLine = normalizeSpillMaxLineBytes(maxLineBytes)
}

func (c *Client) SetAuditLogger(logger *slog.Logger) {
	st := c.auditRuntime()
	if st == nil || logger == nil {
		return
	}
	st.metaMu.Lock()
	defer st.metaMu.Unlock()
	st.logger = logger
}

func (c *Client) SetAuditAlertHook(hook func(AuditDurabilityAlert)) {
	st := c.auditRuntime()
	if st == nil {
		return
	}
	st.metaMu.Lock()
	defer st.metaMu.Unlock()
	st.alertHook = hook
}

func (c *Client) SetAuditFaultHook(hook func(ctx context.Context, stage string) error) {
	st := c.auditRuntime()
	if st == nil {
		return
	}
	st.metaMu.Lock()
	defer st.metaMu.Unlock()
	st.faultHook = hook
}

func (c *Client) RegisterRedactionSecret(secret string) {
	st := c.auditRuntime()
	if st == nil {
		return
	}
	st.redactor.RegisterSecret(secret)
}

func (c *Client) UnregisterRedactionSecret(secret string) {
	st := c.auditRuntime()
	if st == nil {
		return
	}
	st.redactor.UnregisterSecret(secret)
}

func (c *Client) Redactor() *AuditRedactor {
	st := c.auditRuntime()
	if st == nil {
		return NewAuditRedactor()
	}
	return st.redactor
}

type auditFaultStageKey struct{}

func WithAuditFaultStageHook(ctx context.Context, fn func(stage string) error) context.Context {
	return context.WithValue(ctx, auditFaultStageKey{}, fn)
}

func (st *auditRuntimeState) runFaultHook(ctx context.Context, stage string) error {
	if ctx != nil {
		if fn, ok := ctx.Value(auditFaultStageKey{}).(func(string) error); ok && fn != nil {
			if err := fn(stage); err != nil {
				return err
			}
		}
	}
	if st == nil {
		return nil
	}
	st.metaMu.RLock()
	hook := st.faultHook
	st.metaMu.RUnlock()
	if hook != nil {
		return hook(ctx, stage)
	}
	return nil
}

func randomAuditHex16() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%016x", time.Now().UTC().UnixNano())
}

func resolveAuditScopeType(req AuditEventRequest) string {
	s := strings.ToLower(strings.TrimSpace(req.ScopeType))
	switch s {
	case "global", "tenant", "project", "kb", "system":
		return s
	}
	if req.KBID != nil && strings.TrimSpace(*req.KBID) != "" {
		return "kb"
	}
	if req.ProjectID != nil && strings.TrimSpace(*req.ProjectID) != "" {
		return "project"
	}
	if req.TenantID != nil && strings.TrimSpace(*req.TenantID) != "" {
		return "tenant"
	}
	return "global"
}

func normalizeAuditEventRequest(st *auditRuntimeState, req *AuditEventRequest, defaultDelivery string, fallbackPrefix string) {
	if req.EventID == "" {
		req.EventID = fallbackPrefix + randomAuditHex16()
	}
	if strings.TrimSpace(req.SourcePlane) == "" {
		req.SourcePlane = "go_control"
	}
	if strings.TrimSpace(req.DeliveryMode) == "" {
		req.DeliveryMode = defaultDelivery
	}
	if strings.TrimSpace(req.Outcome) == "" {
		req.Outcome = "success"
	}
	if strings.TrimSpace(req.Action) == "" {
		req.Action = "unknown_action"
	}
	if strings.TrimSpace(req.Resource) == "" {
		req.Resource = "unknown_resource"
	}
	req.ScopeType = resolveAuditScopeType(*req)
	if st != nil && st.redactor != nil {
		st.redactor.RedactAuditRequest(req)
	} else {
		NewAuditRedactor().RedactAuditRequest(req)
	}
	if len(req.EventID) > 128 {
		req.EventID = req.EventID[:128]
	}
	if len(req.Action) > 100 {
		req.Action = req.Action[:100]
	}
	if len(req.Resource) > 100 {
		req.Resource = req.Resource[:100]
	}
}

func recordAuditEventInTxWithState(ctx context.Context, tx *sql.Tx, st *auditRuntimeState, req AuditEventRequest) (bool, error) {
	if tx == nil {
		return false, errors.New("audit transaction is nil")
	}
	normalizeAuditEventRequest(st, &req, "same_tx", "evt-")
	detailsBytes, err := json.Marshal(req.Details)
	if err != nil {
		return false, fmt.Errorf("encode audit event ledger details failed: %w", err)
	}
	if err := st.runFaultHook(ctx, req.DeliveryMode); err != nil {
		return false, err
	}
	occurredAt := time.Now().UTC()
	if req.OccurredAt != nil && !req.OccurredAt.IsZero() {
		occurredAt = req.OccurredAt.UTC()
	}

	var insertedID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO audit_event_ledger (
			event_id, trace_id, actor_id, actor_subject, actor_auth_version,
			scope_type, tenant_id, project_id, kb_id, action, resource, resource_id,
			outcome, error_code, source_plane, delivery_mode, details_json, occurred_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		ON CONFLICT (event_id) DO NOTHING
		RETURNING id
	`,
		req.EventID, req.TraceID, req.ActorID, req.ActorSubject, req.ActorAuthVersion,
		req.ScopeType, req.TenantID, req.ProjectID, req.KBID, req.Action, req.Resource, req.ResourceID,
		req.Outcome, req.ErrorCode, req.SourcePlane, req.DeliveryMode, string(detailsBytes), occurredAt,
	).Scan(&insertedID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("insert audit_event_ledger failed: %w", err)
	}
	return true, nil
}

func (c *Client) RecordAuditEventTx(ctx context.Context, tx *sql.Tx, req AuditEventRequest) (bool, error) {
	return recordAuditEventInTxWithState(ctx, tx, c.auditRuntime(), req)
}

func (c *Client) ClaimAuditEventConsumptionTx(ctx context.Context, tx *sql.Tx, consumerID string, eventID string, outcome string, effectHash *string) (bool, error) {
	if tx == nil {
		return false, errors.New("audit consumption transaction is nil")
	}
	cid := strings.TrimSpace(consumerID)
	eid := strings.TrimSpace(eventID)
	if cid == "" || eid == "" {
		return false, errors.New("consumer_id and event_id are required")
	}
	cleanOutcome := strings.TrimSpace(outcome)
	if cleanOutcome == "" {
		cleanOutcome = "applied"
	}
	var claimedID int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO audit_event_consumptions (consumer_id, event_id, outcome, effect_hash)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (consumer_id, event_id) DO NOTHING
		RETURNING id
	`, cid, eid, cleanOutcome, effectHash).Scan(&claimedID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("insert audit_event_consumptions failed: %w", err)
	}
	return true, nil
}

func (c *Client) ConsumeAuditEventOnce(ctx context.Context, consumerID string, eventID string, effectHash *string, applyFn func(ctx context.Context, tx *sql.Tx) error) (bool, error) {
	if c == nil || c.db == nil {
		return false, errors.New("admin store is not initialized")
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin audit consumption tx failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	claimed, err := c.ClaimAuditEventConsumptionTx(ctx, tx, consumerID, eventID, "applied", effectHash)
	if err != nil {
		return false, err
	}
	if !claimed {
		if err := tx.Commit(); err != nil {
			return false, fmt.Errorf("commit duplicate consumption skip failed: %w", err)
		}
		return false, nil
	}
	if applyFn != nil {
		if err := applyFn(ctx, tx); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit audit consumption tx failed: %w", err)
	}
	return true, nil
}

type StandaloneRejectionSink struct {
	st *auditRuntimeState
}

func NewStandaloneRejectionSink(cfg config.Config, logger *slog.Logger) *StandaloneRejectionSink {
	return &StandaloneRejectionSink{
		st: newAuditRuntimeState(cfg, logger),
	}
}

func (s *StandaloneRejectionSink) SetFaultHook(hook func(ctx context.Context, stage string) error) {
	if s == nil || s.st == nil {
		return
	}
	s.st.metaMu.Lock()
	defer s.st.metaMu.Unlock()
	s.st.faultHook = hook
}

func (s *StandaloneRejectionSink) SetAlertHook(hook func(AuditDurabilityAlert)) {
	if s == nil || s.st == nil {
		return
	}
	s.st.metaMu.Lock()
	defer s.st.metaMu.Unlock()
	s.st.alertHook = hook
}

func (s *StandaloneRejectionSink) Snapshot() AuditObservabilitySnapshot {
	if s == nil || s.st == nil {
		return AuditObservabilitySnapshot{}
	}
	return snapshotFromState(s.st)
}

func (s *StandaloneRejectionSink) RecordRejectionAudit(ctx context.Context, req AuditEventRequest) RejectionAuditOutcome {
	if s == nil || s.st == nil {
		st := newAuditRuntimeState(config.Config{}, slog.Default())
		return recordRejectionWithRuntime(ctx, nil, st, req)
	}
	return recordRejectionWithRuntime(ctx, nil, s.st, req)
}

func acquireSpillSidecarLock(spillPath string) (*os.File, error) {
	lockPath := spillPath + ".lock"
	parent := filepath.Dir(lockPath)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return nil, err
	}
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX); err != nil {
		_ = lf.Close()
		return nil, err
	}
	return lf, nil
}

func releaseSpillSidecarLock(lf *os.File) {
	if lf == nil {
		return
	}
	_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
	_ = lf.Close()
}

func syncDirPath(dirPath string) {
	d, err := os.Open(dirPath)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

func countPendingSpillLinesLocked(spillPath string) int {
	if spillPath == "" {
		return 0
	}
	data, err := os.ReadFile(spillPath)
	if err != nil || len(data) == 0 {
		return 0
	}
	count := 0
	for _, b := range data {
		if b == '\n' {
			count++
		}
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		count++
	}
	return count
}

func snapshotFromState(st *auditRuntimeState) AuditObservabilitySnapshot {
	if st == nil {
		return AuditObservabilitySnapshot{}
	}
	st.spillMu.Lock()
	spillPath := st.spillPath
	pending := 0
	if spillPath != "" {
		if lf, err := acquireSpillSidecarLock(spillPath); err == nil {
			pending = countPendingSpillLinesLocked(spillPath)
			releaseSpillSidecarLock(lf)
		}
	}
	st.spillMu.Unlock()

	st.metaMu.RLock()
	defer st.metaMu.RUnlock()
	var atCopy *time.Time
	if st.lastGapAt != nil {
		t := *st.lastGapAt
		atCopy = &t
	}
	return AuditObservabilitySnapshot{
		SpillBufferedCount:         st.spillBufferedCount.Load(),
		SpillReplayedCount:         st.spillReplayedCount.Load(),
		QuarantinedSpillLinesCount: st.quarantinedCount.Load(),
		DurabilityGapCount:         st.durabilityGapCount.Load(),
		SpillPendingLines:          pending,
		LastGapEventID:             st.lastGapEvent,
		LastGapTraceID:             st.lastGapTrace,
		LastGapReason:              st.lastGapReason,
		LastGapAt:                  atCopy,
	}
}

func (c *Client) AuditObservabilitySnapshot() AuditObservabilitySnapshot {
	return snapshotFromState(c.auditRuntime())
}

func appendSpillRecordLocked(ctx context.Context, st *auditRuntimeState, req AuditEventRequest) error {
	if st == nil {
		return errors.New("audit runtime state unavailable")
	}
	if err := st.runFaultHook(ctx, "spill"); err != nil {
		return err
	}
	spillPath := strings.TrimSpace(st.spillPath)
	if spillPath == "" {
		return errors.New("audit rejection spill path is empty")
	}
	maxBytes := normalizeSpillMaxBytes(st.spillMaxB)
	maxLine := normalizeSpillMaxLineBytes(st.spillMaxLine)

	occ := time.Now().UTC()
	if req.OccurredAt != nil && !req.OccurredAt.IsZero() {
		occ = req.OccurredAt.UTC()
	}
	rec := SpillAuditRecord{
		SchemaVersion:    1,
		EventID:          req.EventID,
		TraceID:          req.TraceID,
		ActorID:          req.ActorID,
		ActorSubject:     req.ActorSubject,
		ActorAuthVersion: req.ActorAuthVersion,
		ScopeType:        req.ScopeType,
		TenantID:         req.TenantID,
		ProjectID:        req.ProjectID,
		KBID:             req.KBID,
		Action:           req.Action,
		Resource:         req.Resource,
		ResourceID:       req.ResourceID,
		Outcome:          req.Outcome,
		ErrorCode:        req.ErrorCode,
		SourcePlane:      req.SourcePlane,
		Details:          req.Details,
		OccurredAt:       occ,
	}
	lineBytes, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("marshal spill audit record failed: %w", err)
	}
	lineBytes = append(lineBytes, '\n')
	if len(lineBytes) > maxLine {
		return fmt.Errorf("spill line size %d exceeds max_line_bytes %d", len(lineBytes), maxLine)
	}

	st.spillMu.Lock()
	defer st.spillMu.Unlock()
	lf, err := acquireSpillSidecarLock(spillPath)
	if err != nil {
		return fmt.Errorf("acquire spill sidecar lock failed: %w", err)
	}
	defer releaseSpillSidecarLock(lf)

	if info, statErr := os.Stat(spillPath); statErr == nil {
		if info.Size()+int64(len(lineBytes)) > maxBytes {
			return fmt.Errorf("spill buffer capacity exceeded: current=%d add=%d max=%d", info.Size(), len(lineBytes), maxBytes)
		}
	} else if !os.IsNotExist(statErr) {
		return fmt.Errorf("stat spill file failed: %w", statErr)
	} else if int64(len(lineBytes)) > maxBytes {
		return fmt.Errorf("spill buffer capacity exceeded: add=%d max=%d", len(lineBytes), maxBytes)
	}

	f, err := os.OpenFile(spillPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open spill file failed: %w", err)
	}
	if _, err := f.Write(lineBytes); err != nil {
		_ = f.Close()
		return fmt.Errorf("write spill line failed: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("fsync spill file failed: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close spill file failed: %w", err)
	}
	syncDirPath(filepath.Dir(spillPath))
	st.spillBufferedCount.Add(1)
	return nil
}

func emitDurabilityGapAlert(st *auditRuntimeState, req AuditEventRequest, reason string) {
	if st == nil {
		return
	}
	now := time.Now().UTC()
	gapCount := st.durabilityGapCount.Add(1)
	traceStr := ""
	if req.TraceID != nil {
		traceStr = *req.TraceID
	}
	errCodeStr := ""
	if req.ErrorCode != nil {
		errCodeStr = *req.ErrorCode
	}
	safeReason := reason
	if st.redactor != nil {
		safeReason = st.redactor.RedactText(reason, false)
	}
	alert := AuditDurabilityAlert{
		AlertCode: "AUDIT_DURABILITY_GAP",
		EventID:   req.EventID,
		TraceID:   traceStr,
		Action:    req.Action,
		ErrorCode: errCodeStr,
		Reason:    safeReason,
		GapCount:  gapCount,
		At:        now,
	}

	st.metaMu.Lock()
	st.lastGapEvent = req.EventID
	st.lastGapTrace = traceStr
	st.lastGapReason = safeReason
	st.lastGapAt = &now
	hook := st.alertHook
	logger := st.logger
	st.metaMu.Unlock()

	if logger == nil {
		logger = slog.Default()
	}
	logger.Error("AUDIT_DURABILITY_GAP",
		"alert_code", "AUDIT_DURABILITY_GAP",
		"event_id", req.EventID,
		"trace_id", traceStr,
		"action", req.Action,
		"error_code", errCodeStr,
		"gap_count", gapCount,
		"reason", safeReason,
	)
	if hook != nil {
		hook(alert)
	}
}

func recordRejectionWithRuntime(ctx context.Context, db *sql.DB, st *auditRuntimeState, req AuditEventRequest) RejectionAuditOutcome {
	if ctx == nil {
		ctx = context.Background()
	}
	if st == nil {
		st = newAuditRuntimeState(config.Config{}, slog.Default())
	}
	req.DeliveryMode = "independent_tx"
	normalizeAuditEventRequest(st, &req, "independent_tx", "rej-")
	traceStr := ""
	if req.TraceID != nil {
		traceStr = *req.TraceID
	}

	var dbErr error
	if db != nil {
		if tx, err := db.BeginTx(ctx, nil); err != nil {
			dbErr = err
		} else {
			if _, insErr := recordAuditEventInTxWithState(ctx, tx, st, req); insErr != nil {
				_ = tx.Rollback()
				dbErr = insErr
			} else if commitErr := tx.Commit(); commitErr != nil {
				dbErr = commitErr
			} else {
				return RejectionAuditOutcome{
					State:   "persisted_db",
					EventID: req.EventID,
					TraceID: traceStr,
				}
			}
		}
	} else {
		dbErr = errors.New("audit primary db store unavailable")
	}

	if spillErr := appendSpillRecordLocked(ctx, st, req); spillErr == nil {
		st.metaMu.RLock()
		logger := st.logger
		st.metaMu.RUnlock()
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("audit rejection buffered to durable spill",
			"event_id", req.EventID,
			"trace_id", traceStr,
			"action", req.Action,
		)
		return RejectionAuditOutcome{
			State:   "buffered_spill",
			EventID: req.EventID,
			TraceID: traceStr,
		}
	} else {
		combinedReason := fmt.Sprintf("db_err=%v; spill_err=%v", dbErr, spillErr)
		emitDurabilityGapAlert(st, req, combinedReason)
		return RejectionAuditOutcome{
			State:           "AUDIT_DURABILITY_GAP",
			EventID:         req.EventID,
			TraceID:         traceStr,
			GapAlertEmitted: true,
			Err:             errors.New(combinedReason),
		}
	}
}

func (c *Client) RecordRejectionAudit(ctx context.Context, req AuditEventRequest) RejectionAuditOutcome {
	var db *sql.DB
	if c != nil {
		db = c.db
	}
	return recordRejectionWithRuntime(ctx, db, c.auditRuntime(), req)
}

type parsedSpillEntry struct {
	rawLine []byte
	record  SpillAuditRecord
}

func quarantineCorruptSpillLinesLocked(st *auditRuntimeState, spillPath string, lines [][]byte) error {
	if len(lines) == 0 {
		return nil
	}
	qPath := spillPath + ".quarantine"
	qf, err := os.OpenFile(qPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open quarantine file failed: %w", err)
	}
	for _, line := range lines {
		clean := bytes.TrimRight(line, "\r\n")
		if _, wErr := qf.Write(append(clean, '\n')); wErr != nil {
			_ = qf.Close()
			return fmt.Errorf("write quarantine line failed: %w", wErr)
		}
	}
	if err := qf.Sync(); err != nil {
		_ = qf.Close()
		return fmt.Errorf("fsync quarantine file failed: %w", err)
	}
	if err := qf.Close(); err != nil {
		return fmt.Errorf("close quarantine file failed: %w", err)
	}
	syncDirPath(filepath.Dir(qPath))
	st.quarantinedCount.Add(int64(len(lines)))

	st.metaMu.RLock()
	logger := st.logger
	st.metaMu.RUnlock()
	if logger == nil {
		logger = slog.Default()
	}
	logger.Warn("TORN_SPILL_RECORD_SKIPPED",
		"quarantined_count", len(lines),
		"quarantine_path", qPath,
	)
	return nil
}

func compactSpillFileLocked(spillPath string, remaining []parsedSpillEntry) error {
	tmpPath := spillPath + ".tmp"
	tf, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("open spill tmp file failed: %w", err)
	}
	for _, entry := range remaining {
		clean := bytes.TrimRight(entry.rawLine, "\r\n")
		if _, wErr := tf.Write(append(clean, '\n')); wErr != nil {
			_ = tf.Close()
			return fmt.Errorf("write spill tmp line failed: %w", wErr)
		}
	}
	if err := tf.Sync(); err != nil {
		_ = tf.Close()
		return fmt.Errorf("fsync spill tmp file failed: %w", err)
	}
	if err := tf.Close(); err != nil {
		return fmt.Errorf("close spill tmp file failed: %w", err)
	}
	if err := os.Rename(tmpPath, spillPath); err != nil {
		return fmt.Errorf("rename compacted spill file failed: %w", err)
	}
	syncDirPath(filepath.Dir(spillPath))
	return nil
}

func (c *Client) ReplayDurableSpill(ctx context.Context) (ReplayResult, error) {
	if c == nil || c.db == nil {
		return ReplayResult{}, errors.New("admin store is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	st := c.auditRuntime()
	st.spillMu.Lock()
	defer st.spillMu.Unlock()

	spillPath := strings.TrimSpace(st.spillPath)
	if spillPath == "" {
		return ReplayResult{}, nil
	}
	lf, err := acquireSpillSidecarLock(spillPath)
	if err != nil {
		return ReplayResult{}, fmt.Errorf("acquire spill lock for replay failed: %w", err)
	}
	defer releaseSpillSidecarLock(lf)

	raw, err := os.ReadFile(spillPath)
	if os.IsNotExist(err) || len(raw) == 0 {
		return ReplayResult{}, nil
	}
	if err != nil {
		return ReplayResult{}, fmt.Errorf("read spill file failed: %w", err)
	}

	maxLine := normalizeSpillMaxLineBytes(st.spillMaxLine)
	var valid []parsedSpillEntry
	var corrupt [][]byte

	pos := 0
	for pos < len(raw) {
		nl := bytes.IndexByte(raw[pos:], '\n')
		if nl < 0 {
			// Crash-torn trailing fragment without newline
			tail := bytes.TrimSpace(raw[pos:])
			if len(tail) > 0 {
				corrupt = append(corrupt, raw[pos:])
			}
			break
		}
		lineWithNL := raw[pos : pos+nl+1]
		trimmed := bytes.TrimSpace(raw[pos : pos+nl])
		pos += nl + 1
		if len(trimmed) == 0 {
			continue
		}
		if len(lineWithNL) > maxLine {
			corrupt = append(corrupt, trimmed)
			continue
		}
		var rec SpillAuditRecord
		if uErr := json.Unmarshal(trimmed, &rec); uErr != nil ||
			strings.TrimSpace(rec.EventID) == "" ||
			strings.TrimSpace(rec.Action) == "" ||
			strings.TrimSpace(rec.Resource) == "" ||
			strings.TrimSpace(rec.Outcome) == "" {
			corrupt = append(corrupt, trimmed)
			continue
		}
		valid = append(valid, parsedSpillEntry{rawLine: trimmed, record: rec})
	}

	result := ReplayResult{TornSkipped: len(corrupt), RemainingLines: len(valid)}
	if len(corrupt) > 0 {
		if qErr := quarantineCorruptSpillLinesLocked(st, spillPath, corrupt); qErr != nil {
			return result, qErr
		}
		if len(valid) == 0 {
			if cErr := compactSpillFileLocked(spillPath, nil); cErr != nil {
				return result, cErr
			}
			return result, nil
		}
	}

	for start := 0; start < len(valid); start += defaultSpillReplayBatchSize {
		end := start + defaultSpillReplayBatchSize
		if end > len(valid) {
			end = len(valid)
		}
		tx, txErr := c.db.BeginTx(ctx, nil)
		if txErr != nil {
			return result, fmt.Errorf("begin spill replay tx failed: %w", txErr)
		}
		batchInserted := 0
		batchDup := 0
		failed := false
		var batchErr error
		for _, entry := range valid[start:end] {
			rec := entry.record
			occ := rec.OccurredAt
			ins, insErr := recordAuditEventInTxWithState(ctx, tx, st, AuditEventRequest{
				EventID:          rec.EventID,
				TraceID:          rec.TraceID,
				ActorID:          rec.ActorID,
				ActorSubject:     rec.ActorSubject,
				ActorAuthVersion: rec.ActorAuthVersion,
				ScopeType:        rec.ScopeType,
				TenantID:         rec.TenantID,
				ProjectID:        rec.ProjectID,
				KBID:             rec.KBID,
				Action:           rec.Action,
				Resource:         rec.Resource,
				ResourceID:       rec.ResourceID,
				Outcome:          rec.Outcome,
				ErrorCode:        rec.ErrorCode,
				SourcePlane:      rec.SourcePlane,
				DeliveryMode:     "spill_replay",
				Details:          rec.Details,
				OccurredAt:       &occ,
			})
			if insErr != nil {
				_ = tx.Rollback()
				failed = true
				batchErr = insErr
				break
			}
			if ins {
				batchInserted++
			} else {
				batchDup++
			}
		}
		if failed {
			result.RemainingLines = len(valid) - start
			return result, batchErr
		}
		if commitErr := tx.Commit(); commitErr != nil {
			result.RemainingLines = len(valid) - start
			return result, fmt.Errorf("commit spill replay batch failed: %w", commitErr)
		}
		if compErr := compactSpillFileLocked(spillPath, valid[end:]); compErr != nil {
			result.ReplayedCount += batchInserted
			result.DuplicateSkipped += batchDup
			result.RemainingLines = len(valid) - end
			return result, compErr
		}
		if batchInserted > 0 {
			st.spillReplayedCount.Add(int64(batchInserted))
		}
		result.ReplayedCount += batchInserted
		result.DuplicateSkipped += batchDup
		result.RemainingLines = len(valid) - end
	}
	return result, nil
}

func (c *Client) AuthorizeGlobalAuditWithAuthVersion(ctx context.Context, subject string, perm string, check AuthVersionCheck) (GlobalAuditAuthzResult, error) {
	if c == nil || c.db == nil || !c.rbacEnabled {
		return GlobalAuditAuthzResult{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, nil
	}
	cleanPerm := strings.TrimSpace(perm)
	if cleanPerm != "logs:read" && cleanPerm != "logs:clean" {
		return GlobalAuditAuthzResult{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, nil
	}
	cleanSub := strings.TrimSpace(subject)
	if cleanSub == "" {
		return GlobalAuditAuthzResult{ErrorCode: "INVALID_TOKEN"}, nil
	}

	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return GlobalAuditAuthzResult{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, err
	}
	defer rollbackUnlessCommitted(tx)

	user, err := c.findActiveUserTx(ctx, tx, cleanSub, check)
	if err != nil {
		if errors.Is(err, authz.ErrTokenRevoked) {
			return GlobalAuditAuthzResult{ErrorCode: "TOKEN_REVOKED"}, nil
		}
		if errors.Is(err, authz.ErrUnauthorized) {
			return GlobalAuditAuthzResult{ErrorCode: "INVALID_TOKEN"}, nil
		}
		return GlobalAuditAuthzResult{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, err
	}

	bindings, err := c.userPermissionBindingsTx(ctx, tx, user.ID)
	if err != nil {
		return GlobalAuditAuthzResult{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, err
	}
	if err := tx.Commit(); err != nil {
		return GlobalAuditAuthzResult{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, err
	}

	subOut := strings.TrimSpace(user.Email)
	if subOut == "" {
		subOut = strings.TrimSpace(user.Username)
	}
	for _, b := range bindings {
		if b.PermissionCode == cleanPerm &&
			strings.EqualFold(strings.TrimSpace(b.ScopeType), "global") &&
			strings.TrimSpace(b.TenantID) == "" &&
			strings.TrimSpace(b.ProjectID) == "" &&
			strings.TrimSpace(b.KBID) == "" {
			return GlobalAuditAuthzResult{
				Allowed:     true,
				UserID:      user.ID,
				Subject:     subOut,
				AuthVersion: user.AuthVersion,
			}, nil
		}
	}
	return GlobalAuditAuthzResult{
		Allowed:     false,
		UserID:      user.ID,
		Subject:     subOut,
		AuthVersion: user.AuthVersion,
		ErrorCode:   "PERMISSION_DENIED",
	}, nil
}

func (c *Client) ResolveAuditReadScopesWithAuthVersion(ctx context.Context, subject string, perm string, check AuthVersionCheck) (AuditReadScopes, error) {
	if c == nil || c.db == nil || !c.rbacEnabled {
		return AuditReadScopes{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, nil
	}
	cleanSub := strings.TrimSpace(subject)
	if cleanSub == "" {
		return AuditReadScopes{ErrorCode: "INVALID_TOKEN"}, nil
	}
	cleanPerm := strings.TrimSpace(perm)
	if cleanPerm == "" {
		cleanPerm = "logs:read"
	}

	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return AuditReadScopes{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, err
	}
	defer rollbackUnlessCommitted(tx)

	user, err := c.findActiveUserTx(ctx, tx, cleanSub, check)
	if err != nil {
		if errors.Is(err, authz.ErrTokenRevoked) {
			return AuditReadScopes{ErrorCode: "TOKEN_REVOKED"}, nil
		}
		if errors.Is(err, authz.ErrUnauthorized) {
			return AuditReadScopes{ErrorCode: "INVALID_TOKEN"}, nil
		}
		return AuditReadScopes{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, err
	}

	bindings, err := c.userPermissionBindingsTx(ctx, tx, user.ID)
	if err != nil {
		return AuditReadScopes{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, err
	}
	if err := tx.Commit(); err != nil {
		return AuditReadScopes{ErrorCode: "AUTHZ_POLICY_UNAVAILABLE"}, err
	}

	subOut := strings.TrimSpace(user.Email)
	if subOut == "" {
		subOut = strings.TrimSpace(user.Username)
	}
	out := AuditReadScopes{
		UserID:      user.ID,
		Subject:     subOut,
		AuthVersion: user.AuthVersion,
		Tenants:     make(map[string]struct{}),
	}
	projSeen := make(map[TenantProjectPair]struct{})
	kbSeen := make(map[ScopeKBTuple]struct{})

	for _, b := range bindings {
		if b.PermissionCode != cleanPerm {
			continue
		}
		st := strings.ToLower(strings.TrimSpace(b.ScopeType))
		tID := strings.TrimSpace(b.TenantID)
		pID := strings.TrimSpace(b.ProjectID)
		kID := strings.TrimSpace(b.KBID)

		switch st {
		case "", "global":
			if tID == "" && pID == "" && kID == "" {
				out.HasGlobal = true
			}
		case "tenant":
			if tID != "" && pID == "" && kID == "" {
				out.Tenants[tID] = struct{}{}
			}
		case "project":
			if tID != "" && pID != "" && kID == "" {
				pair := TenantProjectPair{TenantID: tID, ProjectID: pID}
				if _, ok := projSeen[pair]; !ok {
					projSeen[pair] = struct{}{}
					out.Projects = append(out.Projects, pair)
				}
			}
		case "kb":
			if tID != "" && pID != "" && kID != "" {
				tup := ScopeKBTuple{TenantID: tID, ProjectID: pID, KBID: kID}
				if _, ok := kbSeen[tup]; !ok {
					kbSeen[tup] = struct{}{}
					out.KBs = append(out.KBs, tup)
				}
			}
		}
	}

	sort.Slice(out.Projects, func(i, j int) bool {
		if out.Projects[i].TenantID != out.Projects[j].TenantID {
			return out.Projects[i].TenantID < out.Projects[j].TenantID
		}
		return out.Projects[i].ProjectID < out.Projects[j].ProjectID
	})
	sort.Slice(out.KBs, func(i, j int) bool {
		if out.KBs[i].TenantID != out.KBs[j].TenantID {
			return out.KBs[i].TenantID < out.KBs[j].TenantID
		}
		if out.KBs[i].ProjectID != out.KBs[j].ProjectID {
			return out.KBs[i].ProjectID < out.KBs[j].ProjectID
		}
		return out.KBs[i].KBID < out.KBs[j].KBID
	})
	return out, nil
}

func (s AuditReadScopes) HasAnyAuthorizedScope() bool {
	return s.HasGlobal || len(s.Tenants) > 0 || len(s.Projects) > 0 || len(s.KBs) > 0
}

func (s AuditReadScopes) AllowsExplicitFilter(effTenant string, effProject string) bool {
	if s.HasGlobal {
		return true
	}
	if !s.HasAnyAuthorizedScope() {
		return false
	}
	t := strings.TrimSpace(effTenant)
	p := strings.TrimSpace(effProject)
	if t == "" && p == "" {
		return true
	}
	if p == "" {
		_, ok := s.Tenants[t]
		return ok
	}
	if t != "" {
		if _, ok := s.Tenants[t]; ok {
			return true
		}
	}
	for _, pair := range s.Projects {
		if pair.ProjectID == p && (t == "" || pair.TenantID == t) {
			return true
		}
	}
	return false
}

func buildAuditEventsWhere(query AuditEventListQuery, scopes *AuditReadScopes) (string, []interface{}) {
	clauses := make([]string, 0, 12)
	args := make([]interface{}, 0, 16)
	addArg := func(v interface{}) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if v := strings.TrimSpace(query.TraceID); v != "" {
		clauses = append(clauses, "trace_id = "+addArg(v))
	}
	if v := strings.TrimSpace(query.EventID); v != "" {
		clauses = append(clauses, "event_id = "+addArg(v))
	}
	if v := strings.TrimSpace(query.Action); v != "" {
		clauses = append(clauses, "action = "+addArg(v))
	}
	if v := strings.TrimSpace(query.Outcome); v != "" {
		clauses = append(clauses, "outcome = "+addArg(v))
	}
	if v := strings.TrimSpace(query.Resource); v != "" {
		clauses = append(clauses, "resource = "+addArg(v))
	}
	if v := strings.TrimSpace(query.TenantID); v != "" {
		clauses = append(clauses, "tenant_id = "+addArg(v))
	}
	if v := strings.TrimSpace(query.ProjectID); v != "" {
		clauses = append(clauses, "project_id = "+addArg(v))
	}
	if v := strings.TrimSpace(query.KBID); v != "" {
		clauses = append(clauses, "kb_id = "+addArg(v))
	}
	if query.ActorID != nil {
		clauses = append(clauses, "actor_id = "+addArg(*query.ActorID))
	}

	if scopes != nil && !scopes.HasGlobal {
		orParts := make([]string, 0, len(scopes.Tenants)+len(scopes.Projects)+len(scopes.KBs))
		if len(scopes.Tenants) > 0 {
			tenants := make([]string, 0, len(scopes.Tenants))
			for t := range scopes.Tenants {
				tenants = append(tenants, t)
			}
			sort.Strings(tenants)
			placeholders := make([]string, 0, len(tenants))
			for _, t := range tenants {
				placeholders = append(placeholders, addArg(t))
			}
			orParts = append(orParts, "(scope_type IN ('tenant', 'project', 'kb') AND tenant_id IN ("+strings.Join(placeholders, ", ")+"))")
		}
		for _, p := range scopes.Projects {
			p1 := addArg(p.TenantID)
			p2 := addArg(p.ProjectID)
			orParts = append(orParts, fmt.Sprintf("(scope_type IN ('project', 'kb') AND tenant_id = %s AND project_id = %s)", p1, p2))
		}
		for _, k := range scopes.KBs {
			p1 := addArg(k.TenantID)
			p2 := addArg(k.ProjectID)
			p3 := addArg(k.KBID)
			orParts = append(orParts, fmt.Sprintf("(scope_type = 'kb' AND tenant_id = %s AND project_id = %s AND kb_id = %s)", p1, p2, p3))
		}
		if len(orParts) == 0 {
			clauses = append(clauses, "FALSE")
		} else {
			clauses = append(clauses, "("+strings.Join(orParts, " OR ")+")")
		}
	}

	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (c *Client) ListAuditEvents(ctx context.Context, query AuditEventListQuery, scopes *AuditReadScopes) (AuditEventListResult, error) {
	if c == nil || c.db == nil {
		return AuditEventListResult{}, errors.New("admin store is not initialized")
	}
	page := query.Page
	if page < 1 {
		page = 1
	}
	pageSize := query.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	where, args := buildAuditEventsWhere(query, scopes)
	var total int
	if err := c.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit_event_ledger"+where, args...).Scan(&total); err != nil {
		return AuditEventListResult{}, fmt.Errorf("count audit_event_ledger failed: %w", err)
	}

	listArgs := append([]interface{}{}, args...)
	limitIdx := len(listArgs) + 1
	offsetIdx := len(listArgs) + 2
	listArgs = append(listArgs, pageSize, (page-1)*pageSize)

	rows, err := c.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT
			id, event_id, trace_id, actor_id, actor_subject, actor_auth_version,
			scope_type, tenant_id, project_id, kb_id, action, resource, resource_id,
			outcome, error_code, source_plane, delivery_mode, details_json, occurred_at, persisted_at
		FROM audit_event_ledger
		%s
		ORDER BY id DESC
		LIMIT $%d OFFSET $%d
	`, where, limitIdx, offsetIdx), listArgs...)
	if err != nil {
		return AuditEventListResult{}, fmt.Errorf("query audit_event_ledger failed: %w", err)
	}
	defer rows.Close()

	items := make([]AuditEventItem, 0)
	for rows.Next() {
		var it AuditEventItem
		var traceID, actorSub, tenantID, projectID, kbID, resourceID, errCode sql.NullString
		var actorID, actorAV sql.NullInt64
		var detailsText string
		if scanErr := rows.Scan(
			&it.ID, &it.EventID, &traceID, &actorID, &actorSub, &actorAV,
			&it.ScopeType, &tenantID, &projectID, &kbID, &it.Action, &it.Resource, &resourceID,
			&it.Outcome, &errCode, &it.SourcePlane, &it.DeliveryMode, &detailsText, &it.OccurredAt, &it.PersistedAt,
		); scanErr != nil {
			return AuditEventListResult{}, fmt.Errorf("scan audit_event_ledger row failed: %w", scanErr)
		}
		if traceID.Valid {
			v := traceID.String
			it.TraceID = &v
		}
		if actorID.Valid {
			v := int(actorID.Int64)
			it.ActorID = &v
		}
		if actorSub.Valid {
			v := actorSub.String
			it.ActorSubject = &v
		}
		if actorAV.Valid {
			v := actorAV.Int64
			it.ActorAuthVersion = &v
		}
		if tenantID.Valid {
			v := tenantID.String
			it.TenantID = &v
		}
		if projectID.Valid {
			v := projectID.String
			it.ProjectID = &v
		}
		if kbID.Valid {
			v := kbID.String
			it.KBID = &v
		}
		if resourceID.Valid {
			v := resourceID.String
			it.ResourceID = &v
		}
		if errCode.Valid {
			v := errCode.String
			it.ErrorCode = &v
		}
		it.Details = map[string]interface{}{}
		if strings.TrimSpace(detailsText) != "" {
			var decoded map[string]interface{}
			if jErr := json.Unmarshal([]byte(detailsText), &decoded); jErr == nil && decoded != nil {
				it.Details = decoded
			}
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return AuditEventListResult{}, fmt.Errorf("iterate audit_event_ledger rows failed: %w", err)
	}
	return AuditEventListResult{Items: items, Total: total}, nil
}
