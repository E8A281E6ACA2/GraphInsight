package adminstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrGenerationNotFound            = errors.New("generation not found")
	ErrGenerationForbidden           = errors.New("generation owned by another principal")
	ErrGenerationScopeInvalid        = errors.New("generation scope invalid")
	ErrGenerationCrossScope          = errors.New("generation kb_id cross-scope conflict")
	ErrGenerationIdempotencyConflict = errors.New("generation idempotency conflict")
	ErrGenerationLost                = errors.New("generation epoch, worker, or deadline lost")
	ErrStreamPersistFailed           = errors.New("stream persist failed")
	ErrStreamExpired                 = errors.New("stream expired or truncated")
	ErrInvalidLastSeq                = errors.New("invalid last_seq")
	ErrStreamIntegrityError          = errors.New("terminal generation missing persisted terminal event")
	ErrSenderPermitExpired           = errors.New("sender permit expired")
)

type DocQAGeneration struct {
	GenerationID         string     `json:"generation_id"`
	StreamID             string     `json:"stream_id"`
	ParentGenerationID   *string    `json:"parent_generation_id,omitempty"`
	Attempt              int        `json:"attempt"`
	IsRegenerate         bool       `json:"is_regenerate"`
	PrincipalID          int        `json:"principal_id"`
	AuthVersion          int64      `json:"auth_version"`
	TenantID             *string    `json:"tenant_id,omitempty"`
	ProjectID            *string    `json:"project_id,omitempty"`
	KBID                 string     `json:"kb_id"`
	IdempotencyKey       *string    `json:"idempotency_key,omitempty"`
	RequestFingerprint   string     `json:"request_fingerprint"`
	State                string     `json:"state"`
	ErrorCode            *string    `json:"error_code,omitempty"`
	ErrorMessage         *string    `json:"error_message,omitempty"`
	GenerationEpoch      int64      `json:"generation_epoch"`
	ClaimedBy            *string    `json:"claimed_by,omitempty"`
	LeaseExpiresAt       *time.Time `json:"lease_expires_at,omitempty"`
	LastProgressAt       time.Time  `json:"last_progress_at"`
	NoProgressDeadline   time.Time  `json:"no_progress_deadline"`
	AbsoluteDeadline     time.Time  `json:"absolute_deadline"`
	EvidenceManifestJSON *string    `json:"evidence_manifest_json,omitempty"`
	FinalAnswer          *string    `json:"final_answer,omitempty"`
	FinalCitationsJSON   *string    `json:"final_citations_json,omitempty"`
	RetentionUntil       *time.Time `json:"retention_until,omitempty"`
	MinAvailableSeq      int        `json:"min_available_seq"`
	TraceID              *string    `json:"trace_id,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	FinishedAt           *time.Time `json:"finished_at,omitempty"`
}

type DocQAStreamEvent struct {
	ID              int64     `json:"id"`
	GenerationID    string    `json:"generation_id"`
	StreamID        string    `json:"stream_id"`
	Seq             int       `json:"seq"`
	Kind            string    `json:"kind"`
	PayloadJSON     string    `json:"payload_json"`
	GenerationEpoch int64     `json:"generation_epoch"`
	Quarantined     bool      `json:"quarantined"`
	CreatedAt       time.Time `json:"created_at"`
}

type SenderPermit struct {
	PrincipalID            int
	AuthVersion            int64
	GenerationID           string
	GenerationEpoch        int64
	IssuedAt               time.Time
	Deadline               time.Time
	EvidenceManifestDigest string
}

func IssueSenderPermitAt(principalID int, authVersion int64, generationID string, generationEpoch int64, issuedAt time.Time, ttl time.Duration, evidenceDigest string) SenderPermit {
	if ttl <= 0 {
		ttl = time.Millisecond
	}
	if issuedAt.IsZero() {
		issuedAt = time.Now()
	}
	return SenderPermit{
		PrincipalID:            principalID,
		AuthVersion:            authVersion,
		GenerationID:           generationID,
		GenerationEpoch:        generationEpoch,
		IssuedAt:               issuedAt,
		Deadline:               issuedAt.Add(ttl),
		EvidenceManifestDigest: evidenceDigest,
	}
}

func IssueSenderPermit(principalID int, authVersion int64, generationID string, generationEpoch int64, ttl time.Duration, evidenceDigest string) SenderPermit {
	return IssueSenderPermitAt(principalID, authVersion, generationID, generationEpoch, time.Now(), ttl, evidenceDigest)
}

func (p SenderPermit) Check(now time.Time) error {
	if !now.Before(p.Deadline) {
		return ErrSenderPermitExpired
	}
	return nil
}

func (c *Client) CheckSenderPermitWithDB(ctx context.Context, p SenderPermit, now time.Time) error {
	if err := p.Check(now); err != nil {
		return err
	}
	if err := c.VerifyPrincipalLiveAuth(ctx, p.PrincipalID, &p.AuthVersion); err != nil {
		return err
	}
	var state string
	var errCode sql.NullString
	err := c.db.QueryRowContext(ctx, `SELECT state, error_code FROM docqa_generations WHERE generation_id = $1`, p.GenerationID).Scan(&state, &errCode)
	if err == nil && state == "failed" && errCode.Valid && errCode.String == "AUTHORIZATION_REVOKED" {
		return ErrAuthVersionRevoked
	}
	return nil
}

type CreateGenerationRequest struct {
	PrincipalID        int
	ExpectedAuthVer    *int64
	RequireAuthVersion bool
	KBID               string
	TenantID           string
	ProjectID          string
	Question           string
	TopK               int
	ReasoningProfile   string
	History            []map[string]interface{}
	IdempotencyKey     string
	Regenerate         bool
	ParentGenerationID string
	TraceID            string
	NoProgressTTL      time.Duration
	AbsoluteTTL        time.Duration
	RetentionTTL       time.Duration
}

type CreateGenerationResult struct {
	Generation DocQAGeneration `json:"generation"`
	Replayed   bool            `json:"replayed"`
}

type AppendStreamEventRequest struct {
	GenerationID         string
	ExpectedEpoch        int64
	WorkerID             string
	Kind                 string
	PayloadJSON          string
	LeaseTTL             time.Duration
	NoProgressTTL        time.Duration
	InjectPersistFailure func() error
}

type CompleteGenerationRequest struct {
	GenerationID       string
	ExpectedEpoch      int64
	WorkerID           string
	FinalAnswer        string
	FinalCitationsJSON string
	RetentionTTL       time.Duration
}

type CancelGenerationRequest struct {
	GenerationID         string
	CallerPrincipalID    int
	ExpectedAuthVer      *int64
	RequireAuthVersion   bool
	ExpectedKBID         string
	RetentionTTL         time.Duration
	TerminateRevokedOnly bool
}

type ReplayCheckRequest struct {
	GenerationID       string
	CallerPrincipalID  int
	ExpectedAuthVer    *int64
	RequireAuthVersion bool
	ExpectedKBID       string
	LastSeq            int
}

type ReplayCheckResult struct {
	Generation    DocQAGeneration    `json:"generation"`
	Events        []DocQAStreamEvent `json:"events"`
	HighWaterSeq  int                `json:"high_water_seq"`
	HasTerminalEv bool               `json:"has_terminal_event"`
}

type ReapedGenerationResult struct {
	GenerationID string `json:"generation_id"`
	ErrorCode    string `json:"error_code"`
}

func NormalizeGenerationIdempotencyKey(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func ComputeGenerationRequestFingerprint(kbID string, question string, topK int, reasoningProfile string, history []map[string]interface{}) string {
	if history == nil {
		history = []map[string]interface{}{}
	}
	payload := map[string]interface{}{
		"conversation_history": history,
		"kb_id":                strings.TrimSpace(kbID),
		"question":             strings.TrimSpace(question),
		"reasoning_profile":    strings.TrimSpace(reasoningProfile),
		"top_k":                topK,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
	raw := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func isNonTerminalGenState(state string) bool {
	return state == "accepted" || state == "running"
}

func isTerminalGenState(state string) bool {
	return state == "completed" || state == "failed" || state == "cancelled"
}

const genSelectCols = `
	generation_id, stream_id, parent_generation_id, attempt, is_regenerate,
	principal_id, auth_version, tenant_id, project_id, kb_id,
	idempotency_key, request_fingerprint, state, error_code, error_message,
	generation_epoch, claimed_by, lease_expires_at, last_progress_at, no_progress_deadline,
	absolute_deadline, evidence_manifest_json, final_answer, final_citations_json,
	retention_until, min_available_seq, trace_id, created_at, updated_at, finished_at
`

func scanDocQAGeneration(row interface {
	Scan(dest ...interface{}) error
}) (DocQAGeneration, error) {
	var g DocQAGeneration
	var parentID, tenantID, projectID, idemKey, errCode, errMsg, claimedBy, evMan, finalAns, finalCit, traceID sql.NullString
	var leaseExp, retUntil, finAt sql.NullTime
	err := row.Scan(
		&g.GenerationID, &g.StreamID, &parentID, &g.Attempt, &g.IsRegenerate,
		&g.PrincipalID, &g.AuthVersion, &tenantID, &projectID, &g.KBID,
		&idemKey, &g.RequestFingerprint, &g.State, &errCode, &errMsg,
		&g.GenerationEpoch, &claimedBy, &leaseExp, &g.LastProgressAt, &g.NoProgressDeadline,
		&g.AbsoluteDeadline, &evMan, &finalAns, &finalCit,
		&retUntil, &g.MinAvailableSeq, &traceID, &g.CreatedAt, &g.UpdatedAt, &finAt,
	)
	if err != nil {
		return DocQAGeneration{}, err
	}
	if parentID.Valid {
		v := parentID.String
		g.ParentGenerationID = &v
	}
	if tenantID.Valid {
		v := tenantID.String
		g.TenantID = &v
	}
	if projectID.Valid {
		v := projectID.String
		g.ProjectID = &v
	}
	if idemKey.Valid {
		v := idemKey.String
		g.IdempotencyKey = &v
	}
	if errCode.Valid {
		v := errCode.String
		g.ErrorCode = &v
	}
	if errMsg.Valid {
		v := errMsg.String
		g.ErrorMessage = &v
	}
	if claimedBy.Valid {
		v := claimedBy.String
		g.ClaimedBy = &v
	}
	if leaseExp.Valid {
		v := leaseExp.Time
		g.LeaseExpiresAt = &v
	}
	if evMan.Valid {
		v := evMan.String
		g.EvidenceManifestJSON = &v
	}
	if finalAns.Valid {
		v := finalAns.String
		g.FinalAnswer = &v
	}
	if finalCit.Valid {
		v := finalCit.String
		g.FinalCitationsJSON = &v
	}
	if retUntil.Valid {
		v := retUntil.Time
		g.RetentionUntil = &v
	}
	if traceID.Valid {
		v := traceID.String
		g.TraceID = &v
	}
	if finAt.Valid {
		v := finAt.Time
		g.FinishedAt = &v
	}
	return g, nil
}

func lockAdminUserForGeneration(ctx context.Context, tx *sql.Tx, principalID int) (bool, int64, error) {
	var isActive bool
	var dbAV int64
	err := tx.QueryRowContext(ctx, `
		SELECT is_active, auth_version FROM admin_users WHERE id = $1 ORDER BY id ASC FOR UPDATE
	`, principalID).Scan(&isActive, &dbAV)
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	return isActive, dbAV, nil
}

func hasTerminalStreamEventTx(ctx context.Context, tx *sql.Tx, streamID string) (bool, error) {
	var one int
	err := tx.QueryRowContext(ctx, `
		SELECT 1 FROM docqa_stream_events
		WHERE stream_id = $1 AND kind IN ('completed', 'failed', 'cancelled')
		LIMIT 1
	`, streamID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func nextStreamSeqTx(ctx context.Context, tx *sql.Tx, streamID string) (int, error) {
	var maxSeq int
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(seq), 0) FROM docqa_stream_events WHERE stream_id = $1
	`, streamID).Scan(&maxSeq); err != nil {
		return 0, err
	}
	return maxSeq + 1, nil
}

func (c *Client) terminateLockedGenWithFailureTx(
	ctx context.Context,
	tx *sql.Tx,
	g *DocQAGeneration,
	errorCode string,
	errorMessage string,
	retentionTTL time.Duration,
	quarantineAfterSeq *int,
) (bool, error) {
	if quarantineAfterSeq != nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE docqa_stream_events
			SET quarantined = TRUE
			WHERE stream_id = $1 AND seq > $2 AND kind NOT IN ('completed', 'failed', 'cancelled')
		`, g.StreamID, *quarantineAfterSeq); err != nil {
			return false, err
		}
	}
	if !isNonTerminalGenState(g.State) {
		return false, nil
	}
	if retentionTTL <= 0 {
		retentionTTL = time.Hour
	}
	retMicros := retentionTTL.Microseconds()
	newEpoch := g.GenerationEpoch + 1
	if _, err := tx.ExecContext(ctx, `
		UPDATE docqa_generations
		SET state = 'failed',
		    error_code = $2,
		    error_message = $3,
		    generation_epoch = $4,
		    finished_at = clock_timestamp(),
		    updated_at = clock_timestamp(),
		    retention_until = COALESCE(retention_until, clock_timestamp() + ($5 * interval '1 microsecond'))
		WHERE generation_id = $1 AND state IN ('accepted', 'running')
	`, g.GenerationID, errorCode, errorMessage, newEpoch, retMicros); err != nil {
		return false, err
	}
	g.State = "failed"
	g.ErrorCode = &errorCode
	g.ErrorMessage = &errorMessage
	g.GenerationEpoch = newEpoch

	hasTerm, err := hasTerminalStreamEventTx(ctx, tx, g.StreamID)
	if err != nil {
		return false, err
	}
	if !hasTerm {
		seq, err := nextStreamSeqTx(ctx, tx, g.StreamID)
		if err != nil {
			return false, err
		}
		payload, _ := json.Marshal(map[string]string{
			"error_code": errorCode,
			"message":    errorMessage,
		})
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO docqa_stream_events (
				generation_id, stream_id, seq, kind, payload_json, generation_epoch, quarantined, created_at
			) VALUES ($1, $2, $3, 'failed', $4, $5, FALSE, clock_timestamp())
		`, g.GenerationID, g.StreamID, seq, string(payload), newEpoch); err != nil {
			return false, err
		}
	}
	action := "generation_reaped_failed"
	if errorCode == "AUTHORIZATION_REVOKED" {
		action = "generation_revoked_terminated"
	}
	pid := g.PrincipalID
	av := g.AuthVersion
	kbID := g.KBID
	rid := g.GenerationID
	ec := errorCode
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          fmt.Sprintf("gen_term:%s:%d", g.GenerationID, newEpoch),
		TraceID:          g.TraceID,
		ActorID:          &pid,
		ActorAuthVersion: &av,
		ScopeType:        "kb",
		TenantID:         g.TenantID,
		ProjectID:        g.ProjectID,
		KBID:             &kbID,
		Action:           action,
		Resource:         "docqa_generation",
		ResourceID:       &rid,
		Outcome:          "failed",
		ErrorCode:        &ec,
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details: map[string]interface{}{
			"generation_id":    g.GenerationID,
			"stream_id":        g.StreamID,
			"state":            g.State,
			"generation_epoch": newEpoch,
			"error_code":       errorCode,
			"error_message":    errorMessage,
		},
	}); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Client) VerifyPrincipalLiveAuth(ctx context.Context, principalID int, expectedAuthVersion *int64) error {
	var isActive bool
	var dbAV int64
	err := c.db.QueryRowContext(ctx, `SELECT is_active, auth_version FROM admin_users WHERE id = $1`, principalID).Scan(&isActive, &dbAV)
	if errors.Is(err, sql.ErrNoRows) || !isActive {
		return ErrAuthVersionRevoked
	}
	if err != nil {
		return err
	}
	if expectedAuthVersion != nil && dbAV != *expectedAuthVersion {
		return ErrAuthVersionRevoked
	}
	return nil
}

func (c *Client) CreateOrGetGeneration(ctx context.Context, req CreateGenerationRequest) (CreateGenerationResult, error) {
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return CreateGenerationResult{}, err
	}
	kbID := strings.TrimSpace(req.KBID)
	if kbID == "" {
		return CreateGenerationResult{}, ErrGenerationScopeInvalid
	}
	if req.PrincipalID < 1 {
		return CreateGenerationResult{}, ErrAuthVersionRevoked
	}
	if req.NoProgressTTL <= 0 {
		req.NoProgressTTL = 30 * time.Second
	}
	if req.AbsoluteTTL <= 0 {
		req.AbsoluteTTL = 5 * time.Minute
	}
	if req.RetentionTTL <= 0 {
		req.RetentionTTL = time.Hour
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return CreateGenerationResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	isActive, dbAV, err := lockAdminUserForGeneration(ctx, tx, req.PrincipalID)
	if err != nil {
		return CreateGenerationResult{}, err
	}
	if !isActive {
		return CreateGenerationResult{}, ErrAuthVersionRevoked
	}
	if req.ExpectedAuthVer != nil && dbAV != *req.ExpectedAuthVer {
		return CreateGenerationResult{}, ErrAuthVersionRevoked
	}
	if req.RequireAuthVersion && (req.ExpectedAuthVer == nil || *req.ExpectedAuthVer < 1) {
		return CreateGenerationResult{}, ErrAuthVersionRevoked
	}

	idem := NormalizeGenerationIdempotencyKey(req.IdempotencyKey)
	fp := ComputeGenerationRequestFingerprint(kbID, req.Question, req.TopK, req.ReasoningProfile, req.History)

	attempt := 1
	var parentID *string
	if trimmedParent := strings.TrimSpace(req.ParentGenerationID); trimmedParent != "" {
		parent, pErr := scanDocQAGeneration(tx.QueryRowContext(ctx, `
			SELECT `+genSelectCols+` FROM docqa_generations WHERE generation_id = $1 ORDER BY generation_id ASC FOR UPDATE
		`, trimmedParent))
		if errors.Is(pErr, sql.ErrNoRows) {
			return CreateGenerationResult{}, ErrGenerationNotFound
		}
		if pErr != nil {
			return CreateGenerationResult{}, pErr
		}
		if parent.PrincipalID != req.PrincipalID {
			return CreateGenerationResult{}, ErrGenerationForbidden
		}
		if parent.KBID != kbID {
			return CreateGenerationResult{}, ErrGenerationCrossScope
		}
		parentID = &parent.GenerationID
		attempt = parent.Attempt + 1
	}

	if idem != nil {
		existing, eErr := scanDocQAGeneration(tx.QueryRowContext(ctx, `
			SELECT `+genSelectCols+`
			FROM docqa_generations
			WHERE principal_id = $1 AND kb_id = $2 AND idempotency_key = $3
			ORDER BY generation_id ASC
			FOR UPDATE
		`, req.PrincipalID, kbID, *idem))
		if eErr != nil && !errors.Is(eErr, sql.ErrNoRows) {
			return CreateGenerationResult{}, eErr
		}
		if eErr == nil {
			if !req.Regenerate {
				if existing.RequestFingerprint != fp {
					return CreateGenerationResult{}, ErrGenerationIdempotencyConflict
				}
				if err := tx.Commit(); err != nil {
					return CreateGenerationResult{}, err
				}
				return CreateGenerationResult{Generation: existing, Replayed: true}, nil
			}
			if existing.IsRegenerate {
				if existing.RequestFingerprint != fp {
					return CreateGenerationResult{}, ErrGenerationIdempotencyConflict
				}
				if err := tx.Commit(); err != nil {
					return CreateGenerationResult{}, err
				}
				return CreateGenerationResult{Generation: existing, Replayed: true}, nil
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE docqa_generations
				SET idempotency_key = NULL, updated_at = clock_timestamp()
				WHERE generation_id = $1
			`, existing.GenerationID); err != nil {
				return CreateGenerationResult{}, err
			}
			parentID = &existing.GenerationID
			attempt = existing.Attempt + 1
		}
	}

	genID := "gen-" + randomHex16()
	streamID := "str-" + randomHex16()
	var tenantPtr, projPtr, tracePtr *string
	if strings.TrimSpace(req.TenantID) != "" {
		v := strings.TrimSpace(req.TenantID)
		tenantPtr = &v
	}
	if strings.TrimSpace(req.ProjectID) != "" {
		v := strings.TrimSpace(req.ProjectID)
		projPtr = &v
	}
	if strings.TrimSpace(req.TraceID) != "" {
		v := strings.TrimSpace(req.TraceID)
		tracePtr = &v
	}

	row := tx.QueryRowContext(ctx, `
		INSERT INTO docqa_generations (
			generation_id, stream_id, parent_generation_id, attempt, is_regenerate,
			principal_id, auth_version, tenant_id, project_id, kb_id,
			idempotency_key, request_fingerprint, state, generation_epoch,
			last_progress_at, no_progress_deadline, absolute_deadline, retention_until,
			min_available_seq, trace_id, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, 'accepted', 0,
			clock_timestamp(),
			clock_timestamp() + ($13 * interval '1 microsecond'),
			clock_timestamp() + ($14 * interval '1 microsecond'),
			clock_timestamp() + ($15 * interval '1 microsecond'),
			1, $16, clock_timestamp(), clock_timestamp()
		)
		RETURNING `+genSelectCols,
		genID, streamID, parentID, attempt, req.Regenerate,
		req.PrincipalID, dbAV, tenantPtr, projPtr, kbID,
		idem, fp, req.NoProgressTTL.Microseconds(), req.AbsoluteTTL.Microseconds(), req.RetentionTTL.Microseconds(), tracePtr,
	)
	created, err := scanDocQAGeneration(row)
	if err != nil {
		return CreateGenerationResult{}, err
	}
	createdPID := created.PrincipalID
	createdAV := created.AuthVersion
	createdKB := created.KBID
	createdID := created.GenerationID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          fmt.Sprintf("gen_create:%s", created.GenerationID),
		TraceID:          created.TraceID,
		ActorID:          &createdPID,
		ActorAuthVersion: &createdAV,
		ScopeType:        "kb",
		TenantID:         created.TenantID,
		ProjectID:        created.ProjectID,
		KBID:             &createdKB,
		Action:           "generation_created",
		Resource:         "docqa_generation",
		ResourceID:       &createdID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details: map[string]interface{}{
			"generation_id":    created.GenerationID,
			"stream_id":        created.StreamID,
			"attempt":          created.Attempt,
			"is_regenerate":    created.IsRegenerate,
			"state":            created.State,
			"generation_epoch": created.GenerationEpoch,
		},
	}); err != nil {
		return CreateGenerationResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return CreateGenerationResult{}, err
	}
	return CreateGenerationResult{Generation: created, Replayed: false}, nil
}

func (c *Client) lockUserThenGenerationTx(ctx context.Context, tx *sql.Tx, generationID string) (bool, int64, DocQAGeneration, error) {
	var pid int
	err := tx.QueryRowContext(ctx, `SELECT principal_id FROM docqa_generations WHERE generation_id = $1`, generationID).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, DocQAGeneration{}, ErrGenerationNotFound
	}
	if err != nil {
		return false, 0, DocQAGeneration{}, err
	}
	isActive, dbAV, err := lockAdminUserForGeneration(ctx, tx, pid)
	if err != nil {
		return false, 0, DocQAGeneration{}, err
	}
	gen, err := scanDocQAGeneration(tx.QueryRowContext(ctx, `
		SELECT `+genSelectCols+` FROM docqa_generations WHERE generation_id = $1 ORDER BY generation_id ASC FOR UPDATE
	`, generationID))
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, DocQAGeneration{}, ErrGenerationNotFound
	}
	if err != nil {
		return false, 0, DocQAGeneration{}, err
	}
	return isActive, dbAV, gen, nil
}

func dbClockNowTx(ctx context.Context, tx *sql.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return time.Time{}, err
	}
	return now, nil
}

func (c *Client) ClaimGeneration(ctx context.Context, generationID string, workerID string, leaseTTL time.Duration, noProgressTTL time.Duration) (DocQAGeneration, error) {
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocQAGeneration{}, err
	}
	worker := strings.TrimSpace(workerID)
	if worker == "" {
		return DocQAGeneration{}, ErrGenerationLost
	}
	if leaseTTL <= 0 {
		leaseTTL = 30 * time.Second
	}
	if noProgressTTL <= 0 {
		noProgressTTL = 30 * time.Second
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return DocQAGeneration{}, err
	}
	defer func() { _ = tx.Rollback() }()

	isActive, dbAV, gen, err := c.lockUserThenGenerationTx(ctx, tx, generationID)
	if err != nil {
		return DocQAGeneration{}, err
	}
	if !isActive || dbAV != gen.AuthVersion {
		if _, tErr := c.terminateLockedGenWithFailureTx(ctx, tx, &gen, "AUTHORIZATION_REVOKED", "principal inactive or auth_version revoked", time.Hour, nil); tErr == nil {
			_ = tx.Commit()
		}
		return DocQAGeneration{}, ErrAuthVersionRevoked
	}
	if gen.State != "accepted" {
		return DocQAGeneration{}, ErrGenerationLost
	}
	dbNow, err := dbClockNowTx(ctx, tx)
	if err != nil {
		return DocQAGeneration{}, err
	}
	if !dbNow.Before(gen.AbsoluteDeadline) {
		if _, tErr := c.terminateLockedGenWithFailureTx(ctx, tx, &gen, "DEADLINE_EXCEEDED", "absolute deadline reached before claim", time.Hour, nil); tErr == nil {
			_ = tx.Commit()
		}
		return DocQAGeneration{}, ErrGenerationLost
	}

	updated, err := scanDocQAGeneration(tx.QueryRowContext(ctx, `
		UPDATE docqa_generations
		SET state = 'running',
		    generation_epoch = generation_epoch + 1,
		    claimed_by = $2,
		    lease_expires_at = LEAST(absolute_deadline, clock_timestamp() + ($3 * interval '1 microsecond')),
		    last_progress_at = clock_timestamp(),
		    no_progress_deadline = LEAST(absolute_deadline, clock_timestamp() + ($4 * interval '1 microsecond')),
		    updated_at = clock_timestamp()
		WHERE generation_id = $1
		RETURNING `+genSelectCols,
		generationID, worker, leaseTTL.Microseconds(), noProgressTTL.Microseconds(),
	))
	if err != nil {
		return DocQAGeneration{}, err
	}
	if err := tx.Commit(); err != nil {
		return DocQAGeneration{}, err
	}
	return updated, nil
}

func deadlinesValidAt(gen DocQAGeneration, dbNow time.Time) bool {
	if gen.LeaseExpiresAt == nil || !dbNow.Before(*gen.LeaseExpiresAt) {
		return false
	}
	if !dbNow.Before(gen.NoProgressDeadline) || !dbNow.Before(gen.AbsoluteDeadline) {
		return false
	}
	return true
}

func (c *Client) RenewGenerationLeaseFenced(ctx context.Context, generationID string, expectedEpoch int64, workerID string, leaseTTL time.Duration) (DocQAGeneration, error) {
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocQAGeneration{}, err
	}
	if leaseTTL <= 0 {
		leaseTTL = 30 * time.Second
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return DocQAGeneration{}, err
	}
	defer func() { _ = tx.Rollback() }()

	isActive, dbAV, gen, err := c.lockUserThenGenerationTx(ctx, tx, generationID)
	if err != nil {
		return DocQAGeneration{}, err
	}
	if !isActive || dbAV != gen.AuthVersion {
		if _, tErr := c.terminateLockedGenWithFailureTx(ctx, tx, &gen, "AUTHORIZATION_REVOKED", "principal revoked during heartbeat", time.Hour, nil); tErr == nil {
			_ = tx.Commit()
		}
		return DocQAGeneration{}, ErrAuthVersionRevoked
	}
	dbNow, err := dbClockNowTx(ctx, tx)
	if err != nil {
		return DocQAGeneration{}, err
	}
	if gen.State != "running" || gen.GenerationEpoch != expectedEpoch || gen.ClaimedBy == nil || *gen.ClaimedBy != workerID || !deadlinesValidAt(gen, dbNow) {
		return DocQAGeneration{}, ErrGenerationLost
	}

	updated, err := scanDocQAGeneration(tx.QueryRowContext(ctx, `
		UPDATE docqa_generations
		SET lease_expires_at = LEAST(absolute_deadline, clock_timestamp() + ($2 * interval '1 microsecond')),
		    updated_at = clock_timestamp()
		WHERE generation_id = $1
		RETURNING `+genSelectCols, generationID, leaseTTL.Microseconds()))
	if err != nil {
		return DocQAGeneration{}, err
	}
	if err := tx.Commit(); err != nil {
		return DocQAGeneration{}, err
	}
	return updated, nil
}

func (c *Client) AppendStreamEventFenced(ctx context.Context, req AppendStreamEventRequest) (DocQAStreamEvent, error) {
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocQAStreamEvent{}, err
	}
	if req.Kind != "started" && req.Kind != "text_delta" && req.Kind != "citation" {
		return DocQAStreamEvent{}, fmt.Errorf("invalid non-terminal stream event kind: %s", req.Kind)
	}
	if req.LeaseTTL <= 0 {
		req.LeaseTTL = 30 * time.Second
	}
	if req.NoProgressTTL <= 0 {
		req.NoProgressTTL = 30 * time.Second
	}
	if strings.TrimSpace(req.PayloadJSON) == "" {
		req.PayloadJSON = "{}"
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return DocQAStreamEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()

	isActive, dbAV, gen, err := c.lockUserThenGenerationTx(ctx, tx, req.GenerationID)
	if err != nil {
		return DocQAStreamEvent{}, err
	}
	if !isActive || dbAV != gen.AuthVersion {
		if _, tErr := c.terminateLockedGenWithFailureTx(ctx, tx, &gen, "AUTHORIZATION_REVOKED", "principal revoked before stream append", time.Hour, nil); tErr == nil {
			_ = tx.Commit()
		}
		return DocQAStreamEvent{}, ErrAuthVersionRevoked
	}
	dbNow, err := dbClockNowTx(ctx, tx)
	if err != nil {
		return DocQAStreamEvent{}, err
	}
	if gen.State != "running" || gen.GenerationEpoch != req.ExpectedEpoch || gen.ClaimedBy == nil || *gen.ClaimedBy != req.WorkerID || !deadlinesValidAt(gen, dbNow) {
		return DocQAStreamEvent{}, ErrGenerationLost
	}

	persist := func() (DocQAStreamEvent, error) {
		seq, sErr := nextStreamSeqTx(ctx, tx, gen.StreamID)
		if sErr != nil {
			return DocQAStreamEvent{}, sErr
		}
		var ev DocQAStreamEvent
		qErr := tx.QueryRowContext(ctx, `
			INSERT INTO docqa_stream_events (
				generation_id, stream_id, seq, kind, payload_json, generation_epoch, quarantined, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, FALSE, clock_timestamp())
			RETURNING id, generation_id, stream_id, seq, kind, payload_json, generation_epoch, quarantined, created_at
		`, gen.GenerationID, gen.StreamID, seq, req.Kind, req.PayloadJSON, gen.GenerationEpoch).Scan(
			&ev.ID, &ev.GenerationID, &ev.StreamID, &ev.Seq, &ev.Kind, &ev.PayloadJSON, &ev.GenerationEpoch, &ev.Quarantined, &ev.CreatedAt,
		)
		if qErr != nil {
			return DocQAStreamEvent{}, qErr
		}
		if req.InjectPersistFailure != nil {
			if fErr := req.InjectPersistFailure(); fErr != nil {
				return DocQAStreamEvent{}, fErr
			}
		}
		if _, uErr := tx.ExecContext(ctx, `
			UPDATE docqa_generations
			SET last_progress_at = clock_timestamp(),
			    no_progress_deadline = LEAST(absolute_deadline, clock_timestamp() + ($2 * interval '1 microsecond')),
			    lease_expires_at = LEAST(absolute_deadline, clock_timestamp() + ($3 * interval '1 microsecond')),
			    updated_at = clock_timestamp()
			WHERE generation_id = $1
		`, gen.GenerationID, req.NoProgressTTL.Microseconds(), req.LeaseTTL.Microseconds()); uErr != nil {
			return DocQAStreamEvent{}, uErr
		}
		if cErr := tx.Commit(); cErr != nil {
			return DocQAStreamEvent{}, cErr
		}
		return ev, nil
	}

	ev, pErr := persist()
	if pErr != nil {
		_ = tx.Rollback()
		failTx, fErr := c.db.BeginTx(ctx, nil)
		if fErr == nil {
			defer func() { _ = failTx.Rollback() }()
			_, _, lockedGen, lErr := c.lockUserThenGenerationTx(ctx, failTx, req.GenerationID)
			if lErr == nil && isNonTerminalGenState(lockedGen.State) {
				if changed, tErr := c.terminateLockedGenWithFailureTx(ctx, failTx, &lockedGen, "STREAM_PERSIST_FAILED", pErr.Error(), time.Hour, nil); tErr == nil && changed {
					_ = failTx.Commit()
				}
			}
		}
		return DocQAStreamEvent{}, fmt.Errorf("%w: %v", ErrStreamPersistFailed, pErr)
	}
	return ev, nil
}

func (c *Client) CompleteGenerationFenced(ctx context.Context, req CompleteGenerationRequest) (DocQAGeneration, error) {
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocQAGeneration{}, err
	}
	if req.RetentionTTL <= 0 {
		req.RetentionTTL = time.Hour
	}
	if strings.TrimSpace(req.FinalCitationsJSON) == "" {
		req.FinalCitationsJSON = "[]"
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return DocQAGeneration{}, err
	}
	defer func() { _ = tx.Rollback() }()

	isActive, dbAV, gen, err := c.lockUserThenGenerationTx(ctx, tx, req.GenerationID)
	if err != nil {
		return DocQAGeneration{}, err
	}
	if !isActive || dbAV != gen.AuthVersion {
		if _, tErr := c.terminateLockedGenWithFailureTx(ctx, tx, &gen, "AUTHORIZATION_REVOKED", "principal revoked before completion", req.RetentionTTL, nil); tErr == nil {
			_ = tx.Commit()
		}
		return DocQAGeneration{}, ErrAuthVersionRevoked
	}
	dbNow, err := dbClockNowTx(ctx, tx)
	if err != nil {
		return DocQAGeneration{}, err
	}
	if gen.State != "running" || gen.GenerationEpoch != req.ExpectedEpoch || gen.ClaimedBy == nil || *gen.ClaimedBy != req.WorkerID || !deadlinesValidAt(gen, dbNow) {
		return DocQAGeneration{}, ErrGenerationLost
	}

	updated, err := scanDocQAGeneration(tx.QueryRowContext(ctx, `
		UPDATE docqa_generations
		SET state = 'completed',
		    final_answer = $2,
		    final_citations_json = $3,
		    finished_at = clock_timestamp(),
		    last_progress_at = clock_timestamp(),
		    retention_until = clock_timestamp() + ($4 * interval '1 microsecond'),
		    generation_epoch = generation_epoch + 1,
		    updated_at = clock_timestamp()
		WHERE generation_id = $1
		RETURNING `+genSelectCols,
		req.GenerationID, req.FinalAnswer, req.FinalCitationsJSON, req.RetentionTTL.Microseconds(),
	))
	if err != nil {
		return DocQAGeneration{}, err
	}
	seq, err := nextStreamSeqTx(ctx, tx, updated.StreamID)
	if err != nil {
		return DocQAGeneration{}, err
	}
	var cits interface{}
	if err := json.Unmarshal([]byte(req.FinalCitationsJSON), &cits); err != nil {
		cits = []interface{}{}
	}
	termPayload, _ := json.Marshal(map[string]interface{}{
		"answer":    req.FinalAnswer,
		"citations": cits,
	})
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO docqa_stream_events (
			generation_id, stream_id, seq, kind, payload_json, generation_epoch, quarantined, created_at
		) VALUES ($1, $2, $3, 'completed', $4, $5, FALSE, clock_timestamp())
	`, updated.GenerationID, updated.StreamID, seq, string(termPayload), updated.GenerationEpoch); err != nil {
		return DocQAGeneration{}, err
	}
	if err := tx.Commit(); err != nil {
		return DocQAGeneration{}, err
	}
	return updated, nil
}

func (c *Client) CancelGeneration(ctx context.Context, req CancelGenerationRequest) (DocQAGeneration, error) {
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocQAGeneration{}, err
	}
	if req.RetentionTTL <= 0 {
		req.RetentionTTL = time.Hour
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return DocQAGeneration{}, err
	}
	defer func() { _ = tx.Rollback() }()

	callerActive, callerAV, err := lockAdminUserForGeneration(ctx, tx, req.CallerPrincipalID)
	if err != nil {
		return DocQAGeneration{}, err
	}

	gen, err := scanDocQAGeneration(tx.QueryRowContext(ctx, `
		SELECT `+genSelectCols+` FROM docqa_generations WHERE generation_id = $1 ORDER BY generation_id ASC FOR UPDATE
	`, req.GenerationID))
	if errors.Is(err, sql.ErrNoRows) {
		return DocQAGeneration{}, ErrGenerationNotFound
	}
	if err != nil {
		return DocQAGeneration{}, err
	}
	if gen.PrincipalID != req.CallerPrincipalID {
		return DocQAGeneration{}, ErrGenerationForbidden
	}
	if trimmedKB := strings.TrimSpace(req.ExpectedKBID); trimmedKB != "" && trimmedKB != gen.KBID {
		return DocQAGeneration{}, ErrGenerationCrossScope
	}

	revoked := !callerActive ||
		callerAV != gen.AuthVersion ||
		(req.ExpectedAuthVer != nil && callerAV != *req.ExpectedAuthVer) ||
		(req.RequireAuthVersion && (req.ExpectedAuthVer == nil || *req.ExpectedAuthVer < 1))
	if revoked {
		if isNonTerminalGenState(gen.State) {
			changed, tErr := c.terminateLockedGenWithFailureTx(ctx, tx, &gen, "AUTHORIZATION_REVOKED", "principal authorization revoked before cancel", req.RetentionTTL, nil)
			if tErr != nil {
				return DocQAGeneration{}, tErr
			}
			if changed {
				if err := tx.Commit(); err != nil {
					return DocQAGeneration{}, err
				}
				return gen, ErrAuthVersionRevoked
			}
		}
		return DocQAGeneration{}, ErrAuthVersionRevoked
	}
	if req.TerminateRevokedOnly {
		return gen, nil
	}
	if isTerminalGenState(gen.State) {
		if err := tx.Commit(); err != nil {
			return DocQAGeneration{}, err
		}
		return gen, nil
	}

	updated, err := scanDocQAGeneration(tx.QueryRowContext(ctx, `
		UPDATE docqa_generations
		SET state = 'cancelled',
		    finished_at = clock_timestamp(),
		    generation_epoch = generation_epoch + 1,
		    updated_at = clock_timestamp(),
		    retention_until = COALESCE(retention_until, clock_timestamp() + ($2 * interval '1 microsecond'))
		WHERE generation_id = $1
		RETURNING `+genSelectCols, req.GenerationID, req.RetentionTTL.Microseconds()))
	if err != nil {
		return DocQAGeneration{}, err
	}
	hasTerm, err := hasTerminalStreamEventTx(ctx, tx, updated.StreamID)
	if err != nil {
		return DocQAGeneration{}, err
	}
	if !hasTerm {
		seq, err := nextStreamSeqTx(ctx, tx, updated.StreamID)
		if err != nil {
			return DocQAGeneration{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO docqa_stream_events (
				generation_id, stream_id, seq, kind, payload_json, generation_epoch, quarantined, created_at
			) VALUES ($1, $2, $3, 'cancelled', '{"reason":"cancelled_by_user"}', $4, FALSE, clock_timestamp())
		`, updated.GenerationID, updated.StreamID, seq, updated.GenerationEpoch); err != nil {
			return DocQAGeneration{}, err
		}
	}
	cancelPID := updated.PrincipalID
	cancelAV := updated.AuthVersion
	cancelKB := updated.KBID
	cancelID := updated.GenerationID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          fmt.Sprintf("gen_cancel:%s:%d", updated.GenerationID, updated.GenerationEpoch),
		TraceID:          updated.TraceID,
		ActorID:          &cancelPID,
		ActorAuthVersion: &cancelAV,
		ScopeType:        "kb",
		TenantID:         updated.TenantID,
		ProjectID:        updated.ProjectID,
		KBID:             &cancelKB,
		Action:           "generation_cancelled",
		Resource:         "docqa_generation",
		ResourceID:       &cancelID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details: map[string]interface{}{
			"generation_id":    updated.GenerationID,
			"stream_id":        updated.StreamID,
			"state":            updated.State,
			"generation_epoch": updated.GenerationEpoch,
		},
	}); err != nil {
		return DocQAGeneration{}, err
	}
	if err := tx.Commit(); err != nil {
		return DocQAGeneration{}, err
	}
	return updated, nil
}

func (c *Client) TerminateRevokedGeneration(ctx context.Context, principalID int, generationID string, quarantineAfterSeq *int) ([]string, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, _, err := lockAdminUserForGeneration(ctx, tx, principalID); err != nil {
		return nil, err
	}
	query := `SELECT ` + genSelectCols + ` FROM docqa_generations WHERE principal_id = $1`
	args := []interface{}{principalID}
	if strings.TrimSpace(generationID) != "" {
		query += ` AND generation_id = $2`
		args = append(args, strings.TrimSpace(generationID))
	}
	query += ` ORDER BY generation_id ASC FOR UPDATE`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var gens []DocQAGeneration
	for rows.Next() {
		g, sErr := scanDocQAGeneration(rows)
		if sErr != nil {
			_ = rows.Close()
			return nil, sErr
		}
		gens = append(gens, g)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var terminated []string
	for i := range gens {
		changed, tErr := c.terminateLockedGenWithFailureTx(
			ctx, tx, &gens[i], "AUTHORIZATION_REVOKED", "authorization revoked mid-generation", time.Hour, quarantineAfterSeq,
		)
		if tErr != nil {
			return nil, tErr
		}
		if changed {
			terminated = append(terminated, gens[i].GenerationID)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return terminated, nil
}

func (c *Client) ReapExpiredGenerationsOnce(ctx context.Context, limit int, retentionTTL time.Duration) ([]ReapedGenerationResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if retentionTTL <= 0 {
		retentionTTL = time.Hour
	}

	// Step 1: unlocked scan to avoid AB-BA lock inversion
	rows, err := c.db.QueryContext(ctx, `
		SELECT generation_id, principal_id
		FROM docqa_generations
		WHERE state IN ('accepted', 'running')
		  AND (lease_expires_at <= clock_timestamp() OR no_progress_deadline <= clock_timestamp() OR absolute_deadline <= clock_timestamp())
		ORDER BY generation_id ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	type cand struct {
		gid string
		pid int
	}
	var cands []cand
	for rows.Next() {
		var item cand
		if err := rows.Scan(&item.gid, &item.pid); err != nil {
			_ = rows.Close()
			return nil, err
		}
		cands = append(cands, item)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var reaped []ReapedGenerationResult
	for _, item := range cands {
		tx, err := c.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		isActive, dbAV, err := lockAdminUserForGeneration(ctx, tx, item.pid)
		if err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		gen, err := scanDocQAGeneration(tx.QueryRowContext(ctx, `
			SELECT `+genSelectCols+` FROM docqa_generations WHERE generation_id = $1 ORDER BY generation_id ASC FOR UPDATE
		`, item.gid))
		if errors.Is(err, sql.ErrNoRows) {
			_ = tx.Rollback()
			continue
		}
		if err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		if !isNonTerminalGenState(gen.State) {
			_ = tx.Rollback()
			continue
		}
		dbNow, err := dbClockNowTx(ctx, tx)
		if err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		absExpired := !dbNow.Before(gen.AbsoluteDeadline)
		noProgExpired := !dbNow.Before(gen.NoProgressDeadline)
		leaseExpired := gen.LeaseExpiresAt != nil && !dbNow.Before(*gen.LeaseExpiresAt)
		if !absExpired && !noProgExpired && !leaseExpired {
			_ = tx.Rollback()
			continue
		}

		errCode := "GENERATION_LOST"
		errMsg := "worker lease expired"
		if !isActive || dbAV != gen.AuthVersion {
			errCode = "AUTHORIZATION_REVOKED"
			errMsg = "principal revoked before reaper completion"
		} else if absExpired {
			errCode = "DEADLINE_EXCEEDED"
			errMsg = "generation exceeded absolute_deadline"
		} else if noProgExpired {
			errCode = "NO_PROGRESS_TIMEOUT"
			errMsg = "generation exceeded no_progress_deadline without persisted stream progress"
		}
		changed, tErr := c.terminateLockedGenWithFailureTx(ctx, tx, &gen, errCode, errMsg, retentionTTL, nil)
		if tErr != nil {
			_ = tx.Rollback()
			return nil, tErr
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		if changed {
			reaped = append(reaped, ReapedGenerationResult{GenerationID: item.gid, ErrorCode: errCode})
		}
	}
	return reaped, nil
}

func (c *Client) GetGeneration(ctx context.Context, generationID string) (DocQAGeneration, error) {
	g, err := scanDocQAGeneration(c.db.QueryRowContext(ctx, `
		SELECT `+genSelectCols+` FROM docqa_generations WHERE generation_id = $1
	`, strings.TrimSpace(generationID)))
	if errors.Is(err, sql.ErrNoRows) {
		return DocQAGeneration{}, ErrGenerationNotFound
	}
	return g, err
}

func scanStreamEventsRows(rows *sql.Rows) ([]DocQAStreamEvent, error) {
	defer func() { _ = rows.Close() }()
	events := make([]DocQAStreamEvent, 0)
	for rows.Next() {
		var ev DocQAStreamEvent
		if err := rows.Scan(
			&ev.ID, &ev.GenerationID, &ev.StreamID, &ev.Seq, &ev.Kind,
			&ev.PayloadJSON, &ev.GenerationEpoch, &ev.Quarantined, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

func (c *Client) CheckStreamReplayAfterCursor(ctx context.Context, req ReplayCheckRequest) (ReplayCheckResult, error) {
	if err := c.VerifyPrincipalLiveAuth(ctx, req.CallerPrincipalID, req.ExpectedAuthVer); err != nil {
		return ReplayCheckResult{}, err
	}
	if req.LastSeq < 0 {
		return ReplayCheckResult{}, ErrInvalidLastSeq
	}
	gen, err := c.GetGeneration(ctx, req.GenerationID)
	if err != nil {
		return ReplayCheckResult{}, err
	}
	if gen.PrincipalID != req.CallerPrincipalID {
		return ReplayCheckResult{}, ErrGenerationForbidden
	}
	if trimmedKB := strings.TrimSpace(req.ExpectedKBID); trimmedKB != "" && trimmedKB != gen.KBID {
		return ReplayCheckResult{}, ErrGenerationCrossScope
	}
	var dbNow time.Time
	if err := c.db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&dbNow); err != nil {
		return ReplayCheckResult{}, err
	}
	if (gen.RetentionUntil != nil && !dbNow.Before(*gen.RetentionUntil)) || req.LastSeq < gen.MinAvailableSeq-1 {
		return ReplayCheckResult{}, ErrStreamExpired
	}
	var highWater int
	if err := c.db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(seq), 0)
		FROM docqa_stream_events
		WHERE stream_id = $1 AND quarantined = FALSE
	`, gen.StreamID).Scan(&highWater); err != nil {
		return ReplayCheckResult{}, err
	}
	if req.LastSeq > highWater {
		return ReplayCheckResult{}, ErrInvalidLastSeq
	}

	rows, err := c.db.QueryContext(ctx, `
		SELECT id, generation_id, stream_id, seq, kind, payload_json, generation_epoch, quarantined, created_at
		FROM docqa_stream_events
		WHERE stream_id = $1 AND quarantined = FALSE AND seq > $2
		ORDER BY seq ASC
	`, gen.StreamID, req.LastSeq)
	if err != nil {
		return ReplayCheckResult{}, err
	}
	events, err := scanStreamEventsRows(rows)
	if err != nil {
		return ReplayCheckResult{}, err
	}
	var termFlag int
	termErr := c.db.QueryRowContext(ctx, `
		SELECT 1 FROM docqa_stream_events
		WHERE stream_id = $1 AND quarantined = FALSE AND kind IN ('completed', 'failed', 'cancelled')
		LIMIT 1
	`, gen.StreamID).Scan(&termFlag)
	hasTerm := termErr == nil
	return ReplayCheckResult{
		Generation:    gen,
		Events:        events,
		HighWaterSeq:  highWater,
		HasTerminalEv: hasTerm,
	}, nil
}

func (c *Client) FetchGenerationStreamSlice(ctx context.Context, streamID string, afterSeq int) (DocQAGeneration, []DocQAStreamEvent, bool, error) {
	gen, err := scanDocQAGeneration(c.db.QueryRowContext(ctx, `
		SELECT `+genSelectCols+` FROM docqa_generations WHERE stream_id = $1
	`, streamID))
	if errors.Is(err, sql.ErrNoRows) {
		return DocQAGeneration{}, nil, false, ErrGenerationNotFound
	}
	if err != nil {
		return DocQAGeneration{}, nil, false, err
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT id, generation_id, stream_id, seq, kind, payload_json, generation_epoch, quarantined, created_at
		FROM docqa_stream_events
		WHERE stream_id = $1 AND quarantined = FALSE AND seq > $2
		ORDER BY seq ASC
	`, streamID, afterSeq)
	if err != nil {
		return DocQAGeneration{}, nil, false, err
	}
	events, err := scanStreamEventsRows(rows)
	if err != nil {
		return DocQAGeneration{}, nil, false, err
	}
	var termFlag int
	termErr := c.db.QueryRowContext(ctx, `
		SELECT 1 FROM docqa_stream_events
		WHERE stream_id = $1 AND quarantined = FALSE AND kind IN ('completed', 'failed', 'cancelled')
		LIMIT 1
	`, streamID).Scan(&termFlag)
	return gen, events, termErr == nil, nil
}
