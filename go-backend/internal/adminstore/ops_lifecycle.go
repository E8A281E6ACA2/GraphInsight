package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrOpsWriteFrozen            = errors.New("ops write freeze is active")
	ErrOpsWriteFreezeUnavailable = errors.New("ops write freeze state is unavailable")
	ErrOpsControlValidation      = errors.New("ops control validation failed")
)

type DrainLeaseInvalidationReport struct {
	NodeID                      string
	TerminatedRunningGenerations int
	ResetAcceptedGenerations    int
}

func (c *Client) SetOpsWriteFreezeCheckEnabled(enabled bool) {
	if c == nil {
		return
	}
	c.opsWriteFreezeCheckEnabled = enabled
}

func (c *Client) OpsWriteFreezeCheckEnabled() bool {
	if c == nil {
		return false
	}
	return c.opsWriteFreezeCheckEnabled
}

// CheckOpsWriteAllowed verifies ops_protocol_state ('default') allows writes at Rank 0 BEFORE opening business TXs.
// Fails closed with ErrOpsWriteFreezeUnavailable whenever OpsWriteFreezeCheckEnabled=true and DB/table/row is unavailable.
func (c *Client) CheckOpsWriteAllowed(ctx context.Context) error {
	return c.checkOpsWriteAllowed(ctx)
}

func (c *Client) checkOpsWriteAllowed(ctx context.Context) error {
	if c == nil {
		return fmt.Errorf("%w: admin store client is nil", ErrOpsWriteFreezeUnavailable)
	}
	if !c.opsWriteFreezeCheckEnabled {
		return nil
	}
	if c.db == nil {
		return fmt.Errorf("%w: admin store database is nil", ErrOpsWriteFreezeUnavailable)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	qCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var switchoverState string
	var writeFreeze bool
	err := c.db.QueryRowContext(qCtx, `
		SELECT switchover_state, write_freeze
		FROM ops_protocol_state
		WHERE state_key = 'default'
		LIMIT 1
	`).Scan(&switchoverState, &writeFreeze)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: default protocol row missing", ErrOpsWriteFreezeUnavailable)
		}
		return fmt.Errorf("%w: %v", ErrOpsWriteFreezeUnavailable, err)
	}

	switchoverState = strings.TrimSpace(switchoverState)
	if writeFreeze || switchoverState == "migrating" || switchoverState == "write_frozen" || switchoverState == "reconciling" || switchoverState == "aborted" {
		return fmt.Errorf("%w: switchover_state=%s write_freeze=%t", ErrOpsWriteFrozen, switchoverState, writeFreeze)
	}
	return nil
}

// InvalidateActiveLeasesOnDrain terminates owned non-terminal running generations via GENERATION_LOST
// and resets owned accepted claim leases under strict Stage 10 lock order (admin_users -> docqa_generations).
// Explicitly exempt from checkOpsWriteAllowed so draining under write_freeze never wedges lease cleanup.
func (c *Client) InvalidateActiveLeasesOnDrain(ctx context.Context, nodeID string) (DrainLeaseInvalidationReport, error) {
	report := DrainLeaseInvalidationReport{NodeID: strings.TrimSpace(nodeID)}
	if c == nil || c.db == nil || report.NodeID == "" {
		return report, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return report, fmt.Errorf("begin drain lease invalidation tx failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	// Collect principal IDs for Stage 10 strict lock order: admin_users ORDER BY id ASC -> docqa_generations ORDER BY generation_id ASC.
	pRows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT principal_id
		FROM docqa_generations
		WHERE claimed_by = $1 AND state IN ('accepted', 'running')
		ORDER BY principal_id ASC
	`, report.NodeID)
	if err != nil {
		return report, fmt.Errorf("query owned generation principals failed: %w", err)
	}
	var principalIDs []int
	for pRows.Next() {
		var pid int
		if sErr := pRows.Scan(&pid); sErr != nil {
			pRows.Close()
			return report, sErr
		}
		principalIDs = append(principalIDs, pid)
	}
	if err := pRows.Err(); err != nil {
		pRows.Close()
		return report, err
	}
	pRows.Close()

	if len(principalIDs) == 0 {
		return report, tx.Commit()
	}

	uRows, err := tx.QueryContext(ctx, `
		SELECT id
		FROM admin_users
		WHERE id = ANY($1)
		ORDER BY id ASC
		FOR UPDATE
	`, principalIDs)
	if err != nil {
		return report, fmt.Errorf("lock admin_users during drain failed: %w", err)
	}
	for uRows.Next() {
		var uid int
		if sErr := uRows.Scan(&uid); sErr != nil {
			uRows.Close()
			return report, sErr
		}
	}
	if err := uRows.Err(); err != nil {
		uRows.Close()
		return report, err
	}
	uRows.Close()

	gRows, err := tx.QueryContext(ctx, `
		SELECT `+genSelectCols+`
		FROM docqa_generations
		WHERE claimed_by = $1 AND state IN ('accepted', 'running')
		ORDER BY generation_id ASC
		FOR UPDATE
	`, report.NodeID)
	if err != nil {
		return report, fmt.Errorf("lock docqa_generations during drain failed: %w", err)
	}
	var gens []DocQAGeneration
	for gRows.Next() {
		g, sErr := scanDocQAGeneration(gRows)
		if sErr != nil {
			gRows.Close()
			return report, sErr
		}
		gens = append(gens, g)
	}
	if err := gRows.Err(); err != nil {
		gRows.Close()
		return report, err
	}
	gRows.Close()

	for i := range gens {
		g := &gens[i]
		switch g.State {
		case "running":
			ok, tErr := c.terminateLockedGenWithFailureTx(
				ctx,
				tx,
				g,
				"GENERATION_LOST",
				"draining generation timed out before completion",
				time.Hour,
				nil,
			)
			if tErr != nil {
				return report, fmt.Errorf("terminate draining generation %s failed: %w", g.GenerationID, tErr)
			}
			if _, cErr := tx.ExecContext(ctx, `
				UPDATE docqa_generations
				SET claimed_by = NULL,
				    lease_expires_at = NULL
				WHERE generation_id = $1
			`, g.GenerationID); cErr != nil {
				return report, cErr
			}
			if ok {
				report.TerminatedRunningGenerations++
			}
		case "accepted":
			if _, rErr := tx.ExecContext(ctx, `
				UPDATE docqa_generations
				SET claimed_by = NULL,
				    lease_expires_at = NULL,
				    generation_epoch = generation_epoch + 1,
				    updated_at = clock_timestamp()
				WHERE generation_id = $1 AND state = 'accepted'
			`, g.GenerationID); rErr != nil {
				return report, rErr
			}
			report.ResetAcceptedGenerations++
		}
	}

	if err := tx.Commit(); err != nil {
		return report, err
	}
	return report, nil
}


type OpsProtocolStatus struct {
	StateKey         string    `json:"state_key"`
	ProtocolVersion  int       `json:"protocol_version"`
	SchemaVersion    string    `json:"schema_version"`
	SwitchoverState  string    `json:"switchover_state"`
	WriteFreeze      bool      `json:"write_freeze"`
	MinReaderVersion int       `json:"min_reader_version"`
	FrozenPreDigest  *string   `json:"frozen_pre_digest,omitempty"`
	FrozenPostDigest *string   `json:"frozen_post_digest,omitempty"`
	LastErrorCode    *string   `json:"last_error_code,omitempty"`
	UpdatedBy        *int      `json:"updated_by,omitempty"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type SetOpsWriteFreezeRequest struct {
	WriteFreeze      bool
	Reason           string
	ActorID          int
	ActorSubject     string
	ActorAuthVersion *int64
	TraceID          *string
}

const opsProtocolStatusCols = `
	state_key,
	protocol_version,
	schema_version,
	switchover_state,
	write_freeze,
	min_reader_version,
	frozen_pre_digest,
	frozen_post_digest,
	last_error_code,
	updated_by,
	updated_at
`

func scanOpsProtocolStatusRow(scanner interface {
	Scan(dest ...interface{}) error
}) (OpsProtocolStatus, error) {
	var st OpsProtocolStatus
	var preDigest, postDigest, lastErr sql.NullString
	var updatedBy sql.NullInt64
	if err := scanner.Scan(
		&st.StateKey,
		&st.ProtocolVersion,
		&st.SchemaVersion,
		&st.SwitchoverState,
		&st.WriteFreeze,
		&st.MinReaderVersion,
		&preDigest,
		&postDigest,
		&lastErr,
		&updatedBy,
		&st.UpdatedAt,
	); err != nil {
		return OpsProtocolStatus{}, err
	}
	if preDigest.Valid && strings.TrimSpace(preDigest.String) != "" {
		v := strings.TrimSpace(preDigest.String)
		st.FrozenPreDigest = &v
	}
	if postDigest.Valid && strings.TrimSpace(postDigest.String) != "" {
		v := strings.TrimSpace(postDigest.String)
		st.FrozenPostDigest = &v
	}
	if lastErr.Valid && strings.TrimSpace(lastErr.String) != "" {
		v := strings.TrimSpace(lastErr.String)
		st.LastErrorCode = &v
	}
	if updatedBy.Valid {
		v := int(updatedBy.Int64)
		st.UpdatedBy = &v
	}
	return st, nil
}

// GetOpsProtocolStatus loads the 'default' ops_protocol_state row fail-closed.
func (c *Client) GetOpsProtocolStatus(ctx context.Context) (OpsProtocolStatus, error) {
	if c == nil || c.db == nil {
		return OpsProtocolStatus{}, fmt.Errorf("%w: admin store database is nil", ErrOpsWriteFreezeUnavailable)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	qCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	row := c.db.QueryRowContext(qCtx, `
		SELECT `+opsProtocolStatusCols+`
		FROM ops_protocol_state
		WHERE state_key = 'default'
		LIMIT 1
	`)
	st, err := scanOpsProtocolStatusRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OpsProtocolStatus{}, fmt.Errorf("%w: default protocol row missing", ErrOpsWriteFreezeUnavailable)
		}
		return OpsProtocolStatus{}, fmt.Errorf("%w: %v", ErrOpsWriteFreezeUnavailable, err)
	}
	return st, nil
}

// SetOpsWriteFreezeWithAudit toggles ops_protocol_state.write_freeze and records a same_tx audit event.
// Explicitly omits checkOpsWriteAllowed so global administrators can lift write_freeze during an active freeze.
func (c *Client) SetOpsWriteFreezeWithAudit(ctx context.Context, req SetOpsWriteFreezeRequest) (OpsProtocolStatus, error) {
	if c == nil || c.db == nil {
		return OpsProtocolStatus{}, fmt.Errorf("%w: admin store database is nil", ErrOpsWriteFreezeUnavailable)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reason := strings.TrimSpace(req.Reason)
	if req.WriteFreeze && reason == "" {
		return OpsProtocolStatus{}, fmt.Errorf("%w: reason is required when enabling write_freeze", ErrOpsControlValidation)
	}
	if utf8.RuneCountInString(reason) > 256 {
		return OpsProtocolStatus{}, fmt.Errorf("%w: reason exceeds 256 characters", ErrOpsControlValidation)
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return OpsProtocolStatus{}, fmt.Errorf("begin ops write freeze tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	// ADV-15A-02: Lock admin_users when ActorID > 0; bypass gracefully for automated/test callers with ActorID <= 0.
	var actorPtr *int
	if req.ActorID > 0 {
		uid := req.ActorID
		actorPtr = &uid
		var isActive bool
		var dbAV int64
		uErr := tx.QueryRowContext(ctx, `
			SELECT is_active, COALESCE(auth_version, 1)
			FROM admin_users
			WHERE id = $1
			ORDER BY id ASC
			FOR UPDATE
		`, req.ActorID).Scan(&isActive, &dbAV)
		if errors.Is(uErr, sql.ErrNoRows) || (uErr == nil && !isActive) {
			return OpsProtocolStatus{}, ErrAuthVersionRevoked
		}
		if uErr != nil {
			return OpsProtocolStatus{}, fmt.Errorf("lock admin user for ops write freeze: %w", uErr)
		}
		if req.ActorAuthVersion != nil && dbAV != *req.ActorAuthVersion {
			return OpsProtocolStatus{}, ErrAuthVersionRevoked
		}
	}

	var prevFreeze bool
	var prevSwitchover string
	err = tx.QueryRowContext(ctx, `
		SELECT write_freeze, switchover_state
		FROM ops_protocol_state
		WHERE state_key = 'default'
		FOR UPDATE
	`).Scan(&prevFreeze, &prevSwitchover)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OpsProtocolStatus{}, fmt.Errorf("%w: default protocol row missing", ErrOpsWriteFreezeUnavailable)
		}
		return OpsProtocolStatus{}, fmt.Errorf("%w: %v", ErrOpsWriteFreezeUnavailable, err)
	}

	nextSwitchover := "active"
	if req.WriteFreeze {
		nextSwitchover = "write_frozen"
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE ops_protocol_state
		SET write_freeze = $1,
		    switchover_state = $2,
		    updated_by = $3,
		    updated_at = CURRENT_TIMESTAMP
		WHERE state_key = 'default'
		RETURNING `+opsProtocolStatusCols,
		req.WriteFreeze, nextSwitchover, actorPtr,
	)
	updated, err := scanOpsProtocolStatusRow(updRow)
	if err != nil {
		return OpsProtocolStatus{}, fmt.Errorf("update ops_protocol_state failed: %w", err)
	}

	details := c.NewRequestRedactor().RedactDetails(map[string]interface{}{
		"previous_write_freeze": prevFreeze,
		"previous_switchover":   strings.TrimSpace(prevSwitchover),
		"write_freeze":          updated.WriteFreeze,
		"switchover_state":      updated.SwitchoverState,
		"reason":                reason,
	})
	var subjPtr *string
	if s := strings.TrimSpace(req.ActorSubject); s != "" {
		subjPtr = &s
	}
	resID := "default"
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          "ops-wf-" + randomAuditHex16(),
		TraceID:          req.TraceID,
		ActorID:          actorPtr,
		ActorSubject:     subjPtr,
		ActorAuthVersion: req.ActorAuthVersion,
		ScopeType:        "global",
		Action:           "ops_write_freeze_toggled",
		Resource:         "ops_protocol_state",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return OpsProtocolStatus{}, err
	}

	if err := tx.Commit(); err != nil {
		return OpsProtocolStatus{}, fmt.Errorf("commit ops write freeze tx: %w", err)
	}
	return updated, nil
}
