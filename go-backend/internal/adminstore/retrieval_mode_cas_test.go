package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func retrievalRaw() RetrievalModeRawRow {
	return RetrievalModeRawRow{ID: int64(101), Category: "retrieval", Key: "mode", Value: "keyword", IsSensitive: false, IsEncrypted: false, Version: int64(7)}
}
func TestRetrievalModeClassifier(t *testing.T) {
	base := retrievalRaw()
	d, err := ClassifyRetrievalModeRows([]RetrievalModeRawRow{base}, true)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(d)
	if strings.Contains(string(encoded), "description") || strings.Contains(string(encoded), "updated_by") || !strings.Contains(string(encoded), `"updated_at":null`) {
		t.Fatal("unsafe DTO")
	}
	bad := []RetrievalModeRawRow{}
	for _, v := range []any{nil, "7", float64(7), int64(0), int64(-1), int64(2147483648)} {
		r := base
		r.Version = v
		bad = append(bad, r)
	}
	for _, v := range []any{nil, true, "false", int64(0)} {
		r := base
		r.IsSensitive = v
		bad = append(bad, r)
		r = base
		r.IsEncrypted = v
		bad = append(bad, r)
	}
	for _, v := range []any{nil, "HYBRID", "synthetic private value"} {
		r := base
		r.Value = v
		bad = append(bad, r)
	}
	for _, v := range []any{int64(0), int64(-1), "7"} {
		r := base
		r.UpdatedBy = v
		bad = append(bad, r)
	}
	for _, r := range bad {
		_, err := ClassifyRetrievalModeRows([]RetrievalModeRawRow{r}, true)
		retrievalError(t, err, "ADMIN_STORE_UNAVAILABLE")
	}
	_, err = ClassifyRetrievalModeRows(nil, true)
	retrievalError(t, err, "NOT_FOUND")
	_, err = ClassifyRetrievalModeRows([]RetrievalModeRawRow{base, base}, true)
	retrievalError(t, err, "ADMIN_STORE_UNAVAILABLE")
	_, err = ClassifyRetrievalModeRows([]RetrievalModeRawRow{base}, false)
	retrievalError(t, err, "ADMIN_STORE_UNAVAILABLE")
}
func retrievalError(t *testing.T, err error, code string) {
	t.Helper()
	var e *RetrievalModeError
	if !errors.As(err, &e) || e.Code != code || err.Error() != code {
		t.Fatalf("expected safe %s error", code)
	}
}

// This driver is test-only: sql.OpenDB takes an in-memory Connector, no DSN,
// registration, listener, network, or production Client.New is involved.
type retrievalScript struct {
	t                                                                       *testing.T
	events                                                                  []string
	lock, update                                                            [][]driver.Value
	beginErr, lockErr, updateErr, auditErr, rowsErr, commitErr, rollbackErr bool
	nilResult                                                               bool
	affected                                                                int64
}

func (s *retrievalScript) event(e string) { s.events = append(s.events, e) }

type retrievalConnector struct{ s *retrievalScript }

func (c retrievalConnector) Connect(context.Context) (driver.Conn, error) {
	return &retrievalConn{c.s}, nil
}
func (c retrievalConnector) Driver() driver.Driver { return retrievalDriver{} }

type retrievalDriver struct{}

func (retrievalDriver) Open(string) (driver.Conn, error) { return nil, errors.New("DSN prohibited") }

type retrievalConn struct{ s *retrievalScript }

func (c *retrievalConn) Prepare(string) (driver.Stmt, error) {
	c.s.t.Fatal("unexpected prepare")
	return nil, errors.New("prepare")
}
func (c *retrievalConn) Close() error { return nil }
func (c *retrievalConn) Begin() (driver.Tx, error) {
	c.s.t.Fatal("unexpected Begin")
	return nil, errors.New("Begin")
}
func (c *retrievalConn) BeginTx(_ context.Context, o driver.TxOptions) (driver.Tx, error) {
	c.s.event("begin")
	if o.Isolation != driver.IsolationLevel(sql.LevelReadCommitted) || o.ReadOnly {
		c.s.t.Fatal("wrong transaction options")
	}
	if c.s.beginErr {
		return nil, errors.New("synthetic private begin error")
	}
	return c, nil
}
func (c *retrievalConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(q, "COALESCE") || strings.Contains(q, "LIMIT") || strings.Contains(q, "description") {
		c.s.t.Fatal("unsafe query")
	}
	if len(args) < 2 || args[0].Value != "retrieval" || args[1].Value != "mode" {
		c.s.t.Fatal("unbound target")
	}
	if strings.HasPrefix(q, "SELECT ") && strings.HasSuffix(q, "FOR UPDATE") {
		c.s.event("lock")
		if c.s.lockErr {
			return nil, errors.New("synthetic private lock error")
		}
		return &retrievalRows{data: c.s.lock}, nil
	}
	if strings.HasPrefix(q, "UPDATE ") {
		c.s.event("update")
		if !strings.Contains(q, "AND version = $5 RETURNING") || !strings.Contains(q, "version = version +1") || len(args) != 5 || args[2].Value != "hybrid" || args[3].Value != int64(7) || args[4].Value != int64(7) {
			c.s.t.Fatal("unsafe update predicates or values")
		}
		if c.s.updateErr {
			return nil, errors.New("synthetic private update error")
		}
		return &retrievalRows{data: c.s.update}, nil
	}
	c.s.t.Fatal("unexpected query")
	return nil, errors.New("unexpected query")
}
func (c *retrievalConn) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	c.s.event("audit")
	if !strings.Contains(q, "INSERT INTO admin_logs") || !strings.Contains(q, "NULL, NULL, 'success'") || len(args) != 4 || args[0].Value != int64(7) || args[1].Value != "0123456789abcdef0123456789abcdef" || args[2].Value != "101" {
		c.s.t.Fatal("unsafe audit")
	}
	var details map[string]any
	if json.Unmarshal([]byte(args[3].Value.(string)), &details) != nil || !reflect.DeepEqual(details, map[string]any{"category": "retrieval", "key": "mode", "version_before": float64(7), "version_after": float64(8)}) {
		c.s.t.Fatal("wrong audit details")
	}
	if c.s.auditErr {
		return nil, errors.New("synthetic private audit error")
	}
	if c.s.nilResult {
		return nil, nil
	}
	return retrievalResult{c.s}, nil
}
func (c *retrievalConn) Commit() error {
	c.s.event("commit")
	if c.s.commitErr {
		return errors.New("synthetic private commit error")
	}
	return nil
}
func (c *retrievalConn) Rollback() error {
	c.s.event("rollback")
	if c.s.rollbackErr {
		return errors.New("synthetic private rollback error")
	}
	return nil
}

type retrievalResult struct{ s *retrievalScript }

func (r retrievalResult) LastInsertId() (int64, error) {
	r.s.t.Fatal("unexpected LastInsertId")
	return (0), errors.New("unexpected")
}
func (r retrievalResult) RowsAffected() (int64, error) {
	r.s.event("affected")
	if r.s.rowsErr {
		return (0), errors.New("synthetic private rows error")
	}
	return r.s.affected, nil
}

type retrievalRows struct {
	data [][]driver.Value
	i    int
}

func (r *retrievalRows) Columns() []string {
	return []string{"id", "category", "key", "value", "is_sensitive", "is_encrypted", "updated_by", "updated_at", "version"}
}
func (r *retrievalRows) Close() error { return nil }
func (r *retrievalRows) Next(v []driver.Value) error {
	if r.i == len(r.data) {
		return io.EOF
	}
	copy(v, r.data[r.i])
	r.i++
	return nil
}
func retrievalDriverRow(value string, version int64) []driver.Value {
	return []driver.Value{int64(101), "retrieval", "mode", value, false, false, int64(7), time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), version}
}
func TestRetrievalModeCAS(t *testing.T) {
	tests := []struct {
		name, code string
		change     func(*retrievalScript)
		events     string
	}{
		{"success", "", func(*retrievalScript) {}, "begin lock update audit affected commit"},
		{"missing", "NOT_FOUND", func(s *retrievalScript) { s.lock = nil }, "begin lock rollback"},
		{"duplicate", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.lock = append(s.lock, s.lock[0]) }, "begin lock rollback"},
		{"stale", "VERSION_CONFLICT", func(s *retrievalScript) { s.lock[0][8] = int64(8) }, "begin lock rollback"},
		{"max-stale", "VERSION_CONFLICT", func(s *retrievalScript) { s.lock[0][8] = RetrievalModeMaxVersion }, "begin lock rollback"},
		{"begin", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.beginErr = true }, "begin"},
		{"lock", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.lockErr = true }, "begin lock rollback"},
		{"update-error", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.updateErr = true }, "begin lock update rollback"},
		{"update-zero", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.update = nil }, "begin lock update rollback"},
		{"update-two", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.update = append(s.update, s.update[0]) }, "begin lock update rollback"},
		{"update-version", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.update[0][8] = int64(9) }, "begin lock update rollback"},
		{"update-id", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.update[0][0] = int64(102) }, "begin lock update rollback"},
		{"update-value", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.update[0][3] = "vector" }, "begin lock update rollback"},
		{"audit-error", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.auditErr = true }, "begin lock update audit rollback"},
		{"audit-nil", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.nilResult = true }, "begin lock update audit rollback"},
		{"audit-zero", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.affected = 0 }, "begin lock update audit affected rollback"},
		{"audit-two", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.affected = 2 }, "begin lock update audit affected rollback"},
		{"audit-rows-error", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.rowsErr = true }, "begin lock update audit affected rollback"},
		{"commit-unknown", "UNKNOWN_COMMIT", func(s *retrievalScript) { s.commitErr = true }, "begin lock update audit affected commit"},
		{"cleanup-error", "ADMIN_STORE_UNAVAILABLE", func(s *retrievalScript) { s.auditErr = true; s.rollbackErr = true }, "begin lock update audit rollback"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &retrievalScript{t: t, lock: [][]driver.Value{retrievalDriverRow("keyword", 7)}, update: [][]driver.Value{retrievalDriverRow("hybrid", 8)}, affected: 1}
			tt.change(s)
			db := sql.OpenDB(retrievalConnector{s})
			defer db.Close()
			d, err := NewRetrievalModeCASAdapter(db).CompareAndSwap(context.Background(), RetrievalModeInput{"hybrid", 7}, RetrievalModeActor{7, "0123456789abcdef0123456789abcdef"})
			if tt.code == "" {
				if err != nil || d.Version != 8 || d.Value != "hybrid" {
					t.Fatal("success missing")
				}
			} else {
				retrievalError(t, err, tt.code)
				if d.ID != 0 {
					t.Fatal("data on failure")
				}
			}
			if strings.Join(s.events, " ") != tt.events {
				t.Fatalf("events got %v want %s", s.events, tt.events)
			}
		})
	}
}

func TestRetrievalModeCachedPGXCodecs(t *testing.T) {
	m := pgtype.NewMap()
	var r RetrievalModeRawRow
	for _, entry := range []struct {
		oid  uint32
		text string
		dst  *any
	}{{pgtype.Int4OID, "101", &r.ID}, {pgtype.TextOID, "retrieval", &r.Category}, {pgtype.TextOID, "mode", &r.Key}, {pgtype.TextOID, "keyword", &r.Value}, {pgtype.BoolOID, "f", &r.IsSensitive}, {pgtype.BoolOID, "f", &r.IsEncrypted}, {pgtype.Int4OID, "7", &r.Version}} {
		typ, ok := m.TypeForOID(entry.oid)
		if !ok {
			t.Fatal("missing cached codec")
		}
		v, err := typ.Codec.DecodeDatabaseSQLValue(m, entry.oid, pgtype.TextFormatCode, []byte(entry.text))
		if err != nil {
			t.Fatal("codec failure")
		}
		*entry.dst = v
	}
	if _, err := ClassifyRetrievalModeRows([]RetrievalModeRawRow{r}, true); err != nil {
		t.Fatal("actual cached pgx types rejected")
	}
}

func TestRetrievalModeSameAndMax(t *testing.T) {
	for _, same := range []bool{true, false} {
		s := &retrievalScript{t: t, lock: [][]driver.Value{retrievalDriverRow("hybrid", 7)}, update: [][]driver.Value{retrievalDriverRow("hybrid", 8)}, affected: 1}
		in := RetrievalModeInput{"hybrid", 7}
		if !same {
			s.lock[0][8] = RetrievalModeMaxVersion
			in.ExpectedVersion = RetrievalModeMaxVersion
		}
		db := sql.OpenDB(retrievalConnector{s})
		d, err := NewRetrievalModeCASAdapter(db).CompareAndSwap(context.Background(), in, RetrievalModeActor{7, "0123456789abcdef0123456789abcdef"})
		db.Close()
		if same {
			if err != nil || d.Version != 8 {
				t.Fatal("same value must increment")
			}
		} else {
			retrievalError(t, err, "ADMIN_STORE_UNAVAILABLE")
			if strings.Join(s.events, " ") != "begin lock rollback" {
				t.Fatal("max version performed mutation")
			}
		}
	}
	a := NewRetrievalModeCASAdapter(nil)
	_, err := a.Get(nil)
	retrievalError(t, err, "ADMIN_STORE_UNAVAILABLE")
	_, err = a.CompareAndSwap(nil, RetrievalModeInput{"hybrid", 7}, RetrievalModeActor{})
	retrievalError(t, err, "ADMIN_STORE_UNAVAILABLE")
}
