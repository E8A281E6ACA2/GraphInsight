package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrOpsWriteFrozen            = errors.New("ops write freeze is active")
	ErrOpsWriteFreezeUnavailable = errors.New("ops write freeze state is unavailable")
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
