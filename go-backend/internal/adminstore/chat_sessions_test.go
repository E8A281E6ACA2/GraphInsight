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

type stage14SQLStep struct {
	matchSQL string
	cols     []string
	rows     [][]driver.Value
	err      error
}

type stage14SQLScript struct {
	mu       sync.Mutex
	steps    []stage14SQLStep
	idx      int
	executed []string
}

func (s *stage14SQLScript) next(query string) (stage14SQLStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := strings.Join(strings.Fields(query), " ")
	s.executed = append(s.executed, norm)
	if s.idx >= len(s.steps) {
		return stage14SQLStep{}, errors.New("unexpected SQL call: " + norm)
	}
	step := s.steps[s.idx]
	s.idx++
	if step.matchSQL != "" && !strings.Contains(strings.ToLower(norm), strings.ToLower(step.matchSQL)) {
		return stage14SQLStep{}, errors.New("SQL mismatch: got=" + norm + " want contains=" + step.matchSQL)
	}
	return step, step.err
}

type s14Connector struct{ s *stage14SQLScript }

func (c s14Connector) Connect(_ context.Context) (driver.Conn, error) { return &s14Conn{s: c.s}, nil }
func (c s14Connector) Driver() driver.Driver                        { return nil }

type s14Conn struct{ s *stage14SQLScript }

func (c *s14Conn) Prepare(_ string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *s14Conn) Close() error                          { return nil }
func (c *s14Conn) CheckNamedValue(_ *driver.NamedValue) error { return nil }
func (c *s14Conn) Begin() (driver.Tx, error)             { return c.BeginTx(context.Background(), driver.TxOptions{}) }
func (c *s14Conn) BeginTx(_ context.Context, _ driver.TxOptions) (driver.Tx, error) {
	return &s14Tx{}, nil
}
func (c *s14Conn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	step, err := c.s.next(query)
	if err != nil {
		return nil, err
	}
	return &s14Rows{cols: step.cols, rows: step.rows}, nil
}
func (c *s14Conn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	_, err := c.s.next(query)
	if err != nil {
		return nil, err
	}
	return driver.RowsAffected(1), nil
}

type s14Tx struct{}

func (t *s14Tx) Commit() error   { return nil }
func (t *s14Tx) Rollback() error { return nil }

type s14Rows struct {
	cols []string
	rows [][]driver.Value
	pos  int
}

func (r *s14Rows) Columns() []string { return r.cols }
func (r *s14Rows) Close() error      { return nil }
func (r *s14Rows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.pos])
	r.pos++
	return nil
}

func newStage14MockClient(steps []stage14SQLStep) (*Client, *stage14SQLScript) {
	script := &stage14SQLScript{steps: steps}
	db := sql.OpenDB(s14Connector{s: script})
	return &Client{db: db, opsWriteFreezeCheckEnabled: true}, script
}

func TestChatSessionAppendLockOrderAndGenerationOwnership(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	actorID := 10
	av := int64(2)

	sessionCols := []string{
		"id", "session_uid", "owner_user_id", "title", "kb_id", "kb_ids_json",
		"model_uid", "pinned", "archived", "message_count", "last_generation_id",
		"created_at", "updated_at",
	}
	msgCols := []string{
		"id", "message_uid", "session_id", "owner_user_id", "seq", "role", "content",
		"generation_id", "citations_json", "graph_entities_json", "mention_doc_ids_json", "created_at",
	}

	// 1. Happy path: ops_protocol_state -> admin_users FOR UPDATE -> chat_sessions FOR UPDATE -> docqa_generations -> max(seq) -> chat_messages -> update chat_sessions -> admin_logs -> audit_event_ledger
	client, script := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM ops_protocol_state",
			cols:     []string{"switchover_state", "write_freeze"},
			rows:     [][]driver.Value{{"active", false}},
		},
		{
			matchSQL: "FROM admin_users",
			cols:     []string{"is_active", "auth_version"},
			rows:     [][]driver.Value{{true, int64(2)}},
		},
		{
			matchSQL: "FROM chat_sessions WHERE session_uid = $1 FOR UPDATE",
			cols:     sessionCols,
			rows: [][]driver.Value{{
				int64(7), "cs-1", int64(10), "Test Chat", "kb-1", `["kb-1"]`, "mdl-1",
				false, false, int64(0), nil, now, now,
			}},
		},
		{
			matchSQL: "SELECT principal_id FROM docqa_generations",
			cols:     []string{"principal_id"},
			rows:     [][]driver.Value{{int64(10)}},
		},
		{
			matchSQL: "COALESCE(MAX(seq), 0) + 1",
			cols:     []string{"next_seq"},
			rows:     [][]driver.Value{{int64(1)}},
		},
		{
			matchSQL: "INSERT INTO chat_messages",
			cols:     msgCols,
			rows: [][]driver.Value{{
				int64(99), "cm-1", int64(7), int64(10), int64(1), "assistant", "Answer",
				"gen-1", `[{"id":"c1"}]`, `["EntityA"]`, `["doc-1"]`, now,
			}},
		},
		{
			matchSQL: "UPDATE chat_sessions SET message_count",
			cols:     sessionCols,
			rows: [][]driver.Value{{
				int64(7), "cs-1", int64(10), "Test Chat", "kb-1", `["kb-1"]`, "mdl-1",
				false, false, int64(1), "gen-1", now, now,
			}},
		},
		{matchSQL: "INSERT INTO admin_logs"},
		{matchSQL: "INSERT INTO audit_event_ledger"},
	})
	defer client.Close()

	genID := "gen-1"
	msg, sess, err := client.AppendChatMessageWithAudit(
		context.Background(),
		"cs-1",
		10,
		AppendChatMessageRequest{
			Role:          "assistant",
			Content:       "Answer",
			GenerationID:  &genID,
			Citations:     []interface{}{map[string]interface{}{"id": "c1"}},
			GraphEntities: []interface{}{"EntityA"},
			MentionDocIDs: []string{"doc-1"},
		},
		ChatAuditContext{
			ActorID:          &actorID,
			AuthVersion:      &av,
			AuthVersionCheck: AuthVersionCheck{HasAuthVersion: true, AuthVersion: 2},
		},
	)
	if err != nil {
		t.Fatalf("AppendChatMessageWithAudit failed: %v", err)
	}
	if msg.Seq != 1 || sess.MessageCount != 1 {
		t.Fatalf("unexpected seq/count: seq=%d count=%d", msg.Seq, sess.MessageCount)
	}
	if len(script.executed) != 9 {
		t.Fatalf("expected 9 SQL calls, got %d", len(script.executed))
	}

	// 2. ADV-14A-04: Cross-owner generation_id must return ErrGenerationForbidden
	clientForbiddenGen, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM ops_protocol_state",
			cols:     []string{"switchover_state", "write_freeze"},
			rows:     [][]driver.Value{{"active", false}},
		},
		{
			matchSQL: "FROM admin_users",
			cols:     []string{"is_active", "auth_version"},
			rows:     [][]driver.Value{{true, int64(2)}},
		},
		{
			matchSQL: "FROM chat_sessions WHERE session_uid = $1 FOR UPDATE",
			cols:     sessionCols,
			rows: [][]driver.Value{{
				int64(7), "cs-1", int64(10), "Test Chat", "kb-1", `["kb-1"]`, "mdl-1",
				false, false, int64(0), nil, now, now,
			}},
		},
		{
			matchSQL: "SELECT principal_id FROM docqa_generations",
			cols:     []string{"principal_id"},
			rows:     [][]driver.Value{{int64(999)}},
		},
	})
	defer clientForbiddenGen.Close()

	otherGen := "gen-other"
	_, _, err = clientForbiddenGen.AppendChatMessageWithAudit(
		context.Background(),
		"cs-1",
		10,
		AppendChatMessageRequest{Role: "assistant", Content: "x", GenerationID: &otherGen},
		ChatAuditContext{ActorID: &actorID, AuthVersionCheck: AuthVersionCheck{HasAuthVersion: true, AuthVersion: 2}},
	)
	if !errors.Is(err, ErrGenerationForbidden) {
		t.Fatalf("expected ErrGenerationForbidden, got %v", err)
	}

	// 3. ADV-14A-04: Missing generation_id must return ErrGenerationNotFound
	clientMissingGen, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM ops_protocol_state",
			cols:     []string{"switchover_state", "write_freeze"},
			rows:     [][]driver.Value{{"active", false}},
		},
		{
			matchSQL: "FROM admin_users",
			cols:     []string{"is_active", "auth_version"},
			rows:     [][]driver.Value{{true, int64(2)}},
		},
		{
			matchSQL: "FROM chat_sessions WHERE session_uid = $1 FOR UPDATE",
			cols:     sessionCols,
			rows: [][]driver.Value{{
				int64(7), "cs-1", int64(10), "Test Chat", "kb-1", `["kb-1"]`, "mdl-1",
				false, false, int64(0), nil, now, now,
			}},
		},
		{
			matchSQL: "SELECT principal_id FROM docqa_generations",
			cols:     []string{"principal_id"},
			err:      sql.ErrNoRows,
		},
	})
	defer clientMissingGen.Close()

	_, _, err = clientMissingGen.AppendChatMessageWithAudit(
		context.Background(),
		"cs-1",
		10,
		AppendChatMessageRequest{Role: "assistant", Content: "x", GenerationID: &otherGen},
		ChatAuditContext{ActorID: &actorID, AuthVersionCheck: AuthVersionCheck{HasAuthVersion: true, AuthVersion: 2}},
	)
	if !errors.Is(err, ErrGenerationNotFound) {
		t.Fatalf("expected ErrGenerationNotFound, got %v", err)
	}

	// 4. Write-freeze blocks mutations fail-closed
	clientFrozen, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM ops_protocol_state",
			cols:     []string{"switchover_state", "write_freeze"},
			rows:     [][]driver.Value{{"write_frozen", true}},
		},
	})
	defer clientFrozen.Close()

	_, err = clientFrozen.CreateChatSessionWithAudit(
		context.Background(),
		CreateChatSessionRequest{OwnerUserID: 10, Title: "Blocked"},
		ChatAuditContext{ActorID: &actorID},
	)
	if !errors.Is(err, ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen, got %v", err)
	}
}
