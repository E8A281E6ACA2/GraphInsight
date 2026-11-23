package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type opsMockStep struct {
	matchSQL string
	cols     []string
	rows     [][]driver.Value
	err      error
}

type opsMockScript struct {
	mu       sync.Mutex
	steps    []opsMockStep
	idx      int
	executed []string
}

func (s *opsMockScript) next(query string) (opsMockStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := strings.Join(strings.Fields(query), " ")
	s.executed = append(s.executed, norm)
	if s.idx >= len(s.steps) {
		return opsMockStep{}, errors.New("unexpected SQL call: " + norm)
	}
	step := s.steps[s.idx]
	s.idx++
	if step.matchSQL != "" && !strings.Contains(strings.ToLower(norm), strings.ToLower(step.matchSQL)) {
		return opsMockStep{}, errors.New("SQL mismatch: got=" + norm + " want contains=" + step.matchSQL)
	}
	return step, step.err
}

type opsConnector struct{ s *opsMockScript }

func (c opsConnector) Connect(_ context.Context) (driver.Conn, error) { return &opsConn{s: c.s}, nil }
func (c opsConnector) Driver() driver.Driver                        { return nil }

type opsConn struct{ s *opsMockScript }

func (c *opsConn) Prepare(_ string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *opsConn) Close() error                          { return nil }
func (c *opsConn) CheckNamedValue(_ *driver.NamedValue) error { return nil }
func (c *opsConn) Begin() (driver.Tx, error)             { return c.BeginTx(context.Background(), driver.TxOptions{}) }
func (c *opsConn) BeginTx(_ context.Context, _ driver.TxOptions) (driver.Tx, error) {
	return &opsTx{}, nil
}
func (c *opsConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	step, err := c.s.next(query)
	if err != nil {
		return nil, err
	}
	return &opsRows{cols: step.cols, rows: step.rows}, nil
}
func (c *opsConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	_, err := c.s.next(query)
	if err != nil {
		return nil, err
	}
	return driver.RowsAffected(1), nil
}

type opsTx struct{}

func (t *opsTx) Commit() error   { return nil }
func (t *opsTx) Rollback() error { return nil }

type opsRows struct {
	cols []string
	rows [][]driver.Value
	pos  int
}

func (r *opsRows) Columns() []string { return r.cols }
func (r *opsRows) Close() error      { return nil }
func (r *opsRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.pos])
	r.pos++
	return nil
}

func newOpsMockClient(steps []opsMockStep) (*Client, *opsMockScript) {
	script := &opsMockScript{steps: steps}
	db := sql.OpenDB(opsConnector{s: script})
	return &Client{db: db, opsWriteFreezeCheckEnabled: true}, script
}

func TestCheckOpsWriteAllowedFailClosedUnit(t *testing.T) {
	var nilClient *Client
	if err := nilClient.CheckOpsWriteAllowed(context.Background()); !errors.Is(err, ErrOpsWriteFreezeUnavailable) {
		t.Fatalf("expected ErrOpsWriteFreezeUnavailable for nil client, got %v", err)
	}

	disabledClient := &Client{opsWriteFreezeCheckEnabled: false}
	if err := disabledClient.CheckOpsWriteAllowed(context.Background()); err != nil {
		t.Fatalf("expected nil when check disabled, got %v", err)
	}

	enabledNoDB := &Client{opsWriteFreezeCheckEnabled: true}
	if err := enabledNoDB.CheckOpsWriteAllowed(context.Background()); !errors.Is(err, ErrOpsWriteFreezeUnavailable) {
		t.Fatalf("expected ErrOpsWriteFreezeUnavailable when db=nil, got %v", err)
	}

	rep, err := enabledNoDB.InvalidateActiveLeasesOnDrain(context.Background(), "")
	if err != nil || rep.TerminatedRunningGenerations != 0 || rep.ResetAcceptedGenerations != 0 {
		t.Fatalf("expected safe empty drain report for empty nodeID, got rep=%+v err=%v", rep, err)
	}
}

func TestGetOpsProtocolStatusAndSetWriteFreezeLockOrder(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	statusCols := []string{
		"state_key", "protocol_version", "schema_version", "switchover_state",
		"write_freeze", "min_reader_version", "frozen_pre_digest", "frozen_post_digest",
		"last_error_code", "updated_by", "updated_at",
	}

	// 1. GetOpsProtocolStatus fail-closed on missing row
	cMissing, _ := newOpsMockClient([]opsMockStep{
		{matchSQL: "FROM ops_protocol_state", cols: statusCols, err: sql.ErrNoRows},
	})
	defer cMissing.Close()
	if _, err := cMissing.GetOpsProtocolStatus(context.Background()); !errors.Is(err, ErrOpsWriteFreezeUnavailable) {
		t.Fatalf("expected ErrOpsWriteFreezeUnavailable, got %v", err)
	}

	// 2. Validation rejects empty reason when write_freeze=true and overlong reason
	cVal, _ := newOpsMockClient(nil)
	defer cVal.Close()
	if _, err := cVal.SetOpsWriteFreezeWithAudit(context.Background(), SetOpsWriteFreezeRequest{WriteFreeze: true, Reason: "   "}); !errors.Is(err, ErrOpsControlValidation) {
		t.Fatalf("expected ErrOpsControlValidation for empty freeze reason, got %v", err)
	}
	if _, err := cVal.SetOpsWriteFreezeWithAudit(context.Background(), SetOpsWriteFreezeRequest{WriteFreeze: false, Reason: strings.Repeat("r", 257)}); !errors.Is(err, ErrOpsControlValidation) {
		t.Fatalf("expected ErrOpsControlValidation for >256 reason, got %v", err)
	}

	// 3. ActorID > 0 locks admin_users -> ops_protocol_state FOR UPDATE -> UPDATE -> audit_event_ledger (unfreeze while frozen!)
	av := int64(2)
	cActor, scriptActor := newOpsMockClient([]opsMockStep{
		{
			matchSQL: "FROM admin_users",
			cols:     []string{"is_active", "auth_version"},
			rows:     [][]driver.Value{{true, int64(2)}},
		},
		{
			matchSQL: "FROM ops_protocol_state WHERE state_key = 'default' FOR UPDATE",
			cols:     []string{"write_freeze", "switchover_state"},
			rows:     [][]driver.Value{{true, "write_frozen"}},
		},
		{
			matchSQL: "UPDATE ops_protocol_state",
			cols:     statusCols,
			rows: [][]driver.Value{{
				"default", int64(1), "stage12_ops_v1", "active",
				false, int64(1), nil, nil, nil, int64(5), now,
			}},
		},
		{matchSQL: "INSERT INTO audit_event_ledger"},
	})
	defer cActor.Close()

	st, err := cActor.SetOpsWriteFreezeWithAudit(context.Background(), SetOpsWriteFreezeRequest{
		WriteFreeze:      false,
		Reason:           "maintenance finished",
		ActorID:          5,
		ActorSubject:     "admin@example.invalid",
		ActorAuthVersion: &av,
	})
	if err != nil {
		t.Fatalf("SetOpsWriteFreezeWithAudit unfreeze failed: %v", err)
	}
	if st.WriteFreeze || st.SwitchoverState != "active" {
		t.Fatalf("unexpected status after unfreeze: %+v", st)
	}
	if len(scriptActor.executed) != 4 {
		t.Fatalf("expected 4 SQL statements, got %d", len(scriptActor.executed))
	}

	// 4. ADV-15A-02: ActorID <= 0 bypasses admin_users lock cleanly
	cNoActor, scriptNoActor := newOpsMockClient([]opsMockStep{
		{
			matchSQL: "FROM ops_protocol_state WHERE state_key = 'default' FOR UPDATE",
			cols:     []string{"write_freeze", "switchover_state"},
			rows:     [][]driver.Value{{false, "active"}},
		},
		{
			matchSQL: "UPDATE ops_protocol_state",
			cols:     statusCols,
			rows: [][]driver.Value{{
				"default", int64(1), "stage12_ops_v1", "write_frozen",
				true, int64(1), nil, nil, nil, nil, now,
			}},
		},
		{matchSQL: "INSERT INTO audit_event_ledger"},
	})
	defer cNoActor.Close()

	stFrozen, err := cNoActor.SetOpsWriteFreezeWithAudit(context.Background(), SetOpsWriteFreezeRequest{
		WriteFreeze: true,
		Reason:      "automated switchover",
		ActorID:     0,
	})
	if err != nil {
		t.Fatalf("ADV-15A-02 ActorID<=0 failed: %v", err)
	}
	if !stFrozen.WriteFreeze || stFrozen.SwitchoverState != "write_frozen" || len(scriptNoActor.executed) != 3 {
		t.Fatalf("unexpected ActorID<=0 result: st=%+v steps=%d", stFrozen, len(scriptNoActor.executed))
	}
}
