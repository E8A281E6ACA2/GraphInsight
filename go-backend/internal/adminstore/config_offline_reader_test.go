package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// A unique connector/driver pair never parses a DSN, opens a socket, or uses a
// package-global registry. All full-flow cases below pass through database/sql.
type gi070OfflineDriverAA7 struct{ script *gi070Script }
type gi070Script struct {
	mu                               sync.Mutex
	steps                            []*gi070Rows
	queries                          []string
	args                             [][]driver.NamedValue
	contexts                         []context.Context
	options                          driver.TxOptions
	begins, commits, rollbacks       int
	beginErr, commitErr, rollbackErr error
	onCommit                         func()
}
type gi070Rows struct {
	columns, types                         []string
	values                                 [][]driver.Value
	at                                     int
	queryErr, nextErr, closeErr, switchErr error
	extra                                  bool
	closes, switches, reads                int
	onNext                                 func(int)
	onClose                                func()
	extraValues                            [][]driver.Value
}

func (d gi070OfflineDriverAA7) Open(string) (driver.Conn, error) {
	return &gi070Conn{script: d.script}, nil
}
func (d gi070OfflineDriverAA7) Connect(context.Context) (driver.Conn, error) { return d.Open("") }
func (d gi070OfflineDriverAA7) Driver() driver.Driver                        { return d }

type gi070Conn struct {
	script *gi070Script
	active bool
}

func (c *gi070Conn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c *gi070Conn) Close() error              { return nil }
func (c *gi070Conn) Begin() (driver.Tx, error) { return nil, errors.New("unexpected legacy begin") }
func (c *gi070Conn) BeginTx(_ context.Context, o driver.TxOptions) (driver.Tx, error) {
	c.script.begins++
	c.script.options = o
	if c.script.beginErr != nil {
		return nil, c.script.beginErr
	}
	c.active = true
	return c, nil
}
func (c *gi070Conn) QueryContext(ctx context.Context, q string, a []driver.NamedValue) (driver.Rows, error) {
	s := c.script
	if !c.active {
		return nil, errors.New("query outside transaction")
	}
	i := len(s.queries)
	s.queries = append(s.queries, q)
	s.args = append(s.args, append([]driver.NamedValue(nil), a...))
	s.contexts = append(s.contexts, ctx)
	if i >= len(s.steps) {
		return nil, errors.New("unexpected query")
	}
	r := s.steps[i]
	if r.queryErr != nil {
		return nil, r.queryErr
	}
	return r, nil
}
func (c *gi070Conn) Commit() error {
	c.script.commits++
	c.active = false
	if c.script.onCommit != nil {
		c.script.onCommit()
	}
	return c.script.commitErr
}
func (c *gi070Conn) Rollback() error {
	c.script.mu.Lock()
	defer c.script.mu.Unlock()
	c.script.rollbacks++
	c.active = false
	return c.script.rollbackErr
}
func (r *gi070Rows) Columns() []string                       { return r.columns }
func (r *gi070Rows) ColumnTypeDatabaseTypeName(i int) string { return r.types[i] }
func (r *gi070Rows) Close() error {
	r.closes++
	if r.onClose != nil {
		r.onClose()
	}
	return r.closeErr
}
func (r *gi070Rows) Next(out []driver.Value) error {
	r.reads++
	if r.onNext != nil {
		r.onNext(r.at)
	}
	if r.at < len(r.values) {
		copy(out, r.values[r.at])
		r.at++
		return nil
	}
	if r.nextErr != nil {
		return r.nextErr
	}
	return io.EOF
}
func (r *gi070Rows) HasNextResultSet() bool { return r.extra || r.switchErr != nil }
func (r *gi070Rows) NextResultSet() error {
	r.switches++
	if r.closes != 0 {
		return errors.New("switch after close")
	}
	if r.switchErr != nil {
		return r.switchErr
	}
	if r.extra {
		r.extra = false
		r.values = r.extraValues
		r.at = 0
		return nil
	}
	return io.EOF
}

func gi070Fixture() *gi070Script {
	t0 := time.Date(2030, 1, 1, 0, 0, 0, 123456789, time.UTC)
	return &gi070Script{steps: []*gi070Rows{
		{columns: []string{"id", "is_active", "t0"}, types: []string{"INT8", "BOOL", "TIMESTAMPTZ"}, values: [][]driver.Value{{int64(7), true, t0}}},
		{columns: []string{"id", "user_id", "role_id", "scope_type", "tenant_id", "project_id", "kb_id", "expires_at"}, types: []string{"INT8", "INT8", "INT8", "TEXT", "TEXT", "TEXT", "TEXT", "TIMESTAMPTZ"}, values: [][]driver.Value{{int64(11), int64(7), int64(2), "global", nil, nil, nil, nil}}},
		{columns: []string{"id"}, types: []string{"INT8"}, values: [][]driver.Value{{int64(2)}}},
		{columns: []string{"id", "role_id", "permission_id"}, types: []string{"INT8", "INT8", "INT8"}, values: [][]driver.Value{{int64(21), int64(2), int64(3)}}},
		{columns: []string{"id", "code"}, types: []string{"INT8", "TEXT"}, values: [][]driver.Value{{int64(3), "config:read"}}},
		{columns: []string{"id", "code"}, types: []string{"INT8", "TEXT"}, values: [][]driver.Value{{int64(3), "config:read"}}},
	}}
}
func gi070DB(t *testing.T, s *gi070Script) *sql.DB {
	t.Helper()
	db := sql.OpenDB(gi070OfflineDriverAA7{s})
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}
func gi070Start(t *testing.T, s *gi070Script) (*configReaderSession, configReaderResult) {
	t.Helper()
	return beginConfigOfflineIdentity(context.Background(), gi070DB(t, s), "user';--", configRead)
}
func gi070Run(t *testing.T, s *gi070Script) (*configReaderSession, configReaderResult, *configReadObservation) {
	t.Helper()
	session, result := gi070Start(t, s)
	if session.state != configReaderPaused {
		return session, result, nil
	}
	result, o := session.readRelations()
	return session, result, o
}
func gi070Failed(t *testing.T, s *gi070Script, maxQueries int) {
	t.Helper()
	session, result, o := gi070Run(t, s)
	if result != configReaderUnavailable || o != nil || session.state != configReaderFailed || s.commits != 0 || len(s.queries) > maxQueries {
		t.Fatalf("failure boundary: result=%v state=%v queries=%d commits=%d", result, session.state, len(s.queries), s.commits)
	}
}
func gi070Synthetic(o *configReadObservation) configFacts {
	f := o.facts
	for _, s := range []*configReadStage{&f.s0, &f.s1, &f.s2, &f.s3, &f.s4, &f.s4b} {
		s.authoritative = true
		s.visible = true
		s.physical = true
		s.nonNullKeys = true
		s.exactBytes = true
	}
	return f
}

func TestGI070OfflineReader01SQLBinding(t *testing.T) {
	t.Run("begin_failure", func(t *testing.T) { s := gi070Fixture(); s.beginErr = errors.New("begin"); gi070Failed(t, s, 0) })
	t.Run("exact_templates", func(t *testing.T) {
		s := gi070Fixture()
		session, result, o := gi070Run(t, s)
		want := []string{configIdentitySQL, configBindingsSQL, "SELECT id FROM admin_roles WHERE id IN ($1)", "SELECT id,role_id,permission_id FROM admin_role_permissions WHERE role_id IN ($1)", "SELECT id,code FROM admin_permissions WHERE convert_to(code,'UTF8')=convert_to($1::text,'UTF8') OR id IN ($2)", "SELECT id,code FROM admin_permissions WHERE convert_to(code,'UTF8') IN (convert_to($1::text,'UTF8'))"}
		if result != configReaderTentativeReadObservation || o == nil || !reflect.DeepEqual(s.queries, want) || s.options != (driver.TxOptions{Isolation: driver.IsolationLevel(sql.LevelRepeatableRead), ReadOnly: true}) {
			t.Fatal("SQL/options/result mismatch")
		}
		values := [][]any{{"user';--"}, {int64(7)}, {int64(2)}, {int64(2)}, {"config:read", int64(3)}, {"config:read"}}
		for i, args := range s.args {
			for j, a := range args {
				if a.Ordinal != j+1 || a.Value != values[i][j] {
					t.Fatal("parameter mismatch")
				}
			}
			if s.contexts[i] != session.ownedCtx.Context {
				t.Fatal("context changed")
			}
		}
	})
	t.Run("sorted_domains", func(t *testing.T) {
		s := gi070Fixture()
		s.steps[1].values = append(s.steps[1].values, []driver.Value{int64(12), int64(7), int64(1), "global", nil, nil, nil, nil})
		s.steps[2].values = append(s.steps[2].values, []driver.Value{int64(1)})
		s.steps[3].values = append(s.steps[3].values, []driver.Value{int64(22), int64(1), int64(4)})
		s.steps[4].values = append(s.steps[4].values, []driver.Value{int64(4), "alpha:read"})
		s.steps[5].values = append(s.steps[5].values, []driver.Value{int64(4), "alpha:read"})
		_, r, o := gi070Run(t, s)
		if r != configReaderTentativeReadObservation || !reflect.DeepEqual(o.facts.s2.ids, []int64{1, 2}) || !reflect.DeepEqual(o.facts.s4b.codes, []string{"alpha:read", "config:read"}) {
			t.Fatal("domain sorting")
		}
	})
}
func TestGI070OfflineReader02Cardinality(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3} {
		for _, active := range []bool{false, true} {
			t.Run(fmt.Sprintf("rows%d_active%v", n, active), func(t *testing.T) {
				s := gi070Fixture()
				row := s.steps[0].values[0]
				row[1] = active
				s.steps[0].values = nil
				for i := 0; i < n; i++ {
					s.steps[0].values = append(s.steps[0].values, append([]driver.Value(nil), row...))
				}
				session, result := gi070Start(t, s)
				if n > 1 {
					if result != configReaderUnavailable {
						t.Fatal("ambiguous accepted")
					}
				} else if n == 0 || !active {
					if result != configReaderIdentityRejected {
						t.Fatal("rejection")
					}
				} else if session.state != configReaderPaused {
					t.Fatal("not paused")
				}
				if len(s.queries) != 1 || s.commits != 0 {
					t.Fatal("read beyond identity")
				}
				session.abort()
			})
		}
	}
	t.Run("mixed", func(t *testing.T) {
		s := gi070Fixture()
		row := append([]driver.Value(nil), s.steps[0].values[0]...)
		row[1] = false
		s.steps[0].values = append(s.steps[0].values, row)
		gi070Failed(t, s, 1)
	})
}
func TestGI070OfflineReader03BadIdentity(t *testing.T) {
	for col, values := range map[int][]driver.Value{0: {nil, int64(0), int64(-1), "7", float64(7)}, 1: {nil, "true", int64(1)}, 2: {nil, "infinity", "-infinity", "2030-01-01", []byte("infinity")}} {
		for i, value := range values {
			t.Run(fmt.Sprintf("col%d_%d", col, i), func(t *testing.T) { s := gi070Fixture(); s.steps[0].values[0][col] = value; gi070Failed(t, s, 1) })
		}
	}
}
func TestGI070OfflineReader04Pause(t *testing.T) {
	t.Run("abort", func(t *testing.T) {
		s := gi070Fixture()
		session, _ := gi070Start(t, s)
		if len(s.queries) != 1 || s.commits != 0 {
			t.Fatal("not paused")
		}
		session.abort()
		session.abort()
		if session.state != configReaderAborted || s.rollbacks != 1 || len(s.queries) != 1 {
			t.Fatal("abort not idempotent")
		}
	})
	for _, abort := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel_abort%v", abort), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			s := gi070Fixture()
			session, _ := beginConfigOfflineIdentity(ctx, gi070DB(t, s), "x", configRead)
			cancel()
			if abort {
				session.abort()
				if session.state != configReaderAborted {
					t.Fatal("abort")
				}
			} else {
				r, o := session.readRelations()
				if r != configReaderUnavailable || o != nil || session.state != configReaderFailed {
					t.Fatal("cancel continued")
				}
			}
			if len(s.queries) != 1 || s.commits != 0 || !session.rollbackAttempted {
				t.Fatal("cancel boundary")
			}
		})
	}
}
func TestGI070OfflineReader05EmptyDomains(t *testing.T) {
	t.Run("empty_bindings", func(t *testing.T) {
		s := gi070Fixture()
		s.steps[1].values = nil
		s.steps = append(s.steps[:2], s.steps[4:]...)
		_, r, o := gi070Run(t, s)
		if r != configReaderTentativeReadObservation || len(s.queries) != 4 || o.facts.s2.state != configStageEmptySkip || o.facts.s3.state != configStageEmptySkip || classifyConfigFacts(gi070Synthetic(o), configRead) != configDeny {
			t.Fatal("empty skip")
		}
	})
	t.Run("empty_edges", func(t *testing.T) {
		s := gi070Fixture()
		s.steps[3].values = nil
		_, r, o := gi070Run(t, s)
		if r != configReaderTentativeReadObservation || len(s.queries) != 6 || classifyConfigFacts(gi070Synthetic(o), configRead) != configDeny {
			t.Fatal("empty edges")
		}
	})
	for _, id := range []driver.Value{nil, int64(0), int64(-1)} {
		t.Run(fmt.Sprint(id), func(t *testing.T) { s := gi070Fixture(); s.steps[1].values[0][2] = id; gi070Failed(t, s, 2) })
	}
}
func TestGI070OfflineReader06Metadata(t *testing.T) {
	for stage := 0; stage < 6; stage++ {
		for _, variant := range []string{"count", "order", "unknown", "missing"} {
			t.Run(fmt.Sprintf("s%d_%s", stage, variant), func(t *testing.T) {
				s := gi070Fixture()
				r := s.steps[stage]
				switch variant {
				case "count":
					r.columns = append(r.columns, "extra")
				case "order":
					r.columns[0] = "wrong"
				case "unknown":
					r.types[0] = "DOMAIN"
				case "missing":
					r.types[0] = ""
				}
				gi070Failed(t, s, stage+1)
			})
		}
	}
	for _, name := range []string{"TIMESTAMP", "CITEXT", "BPCHAR"} {
		t.Run(name, func(t *testing.T) {
			s := gi070Fixture()
			if name == "TIMESTAMP" {
				s.steps[0].types[2] = name
			} else {
				s.steps[1].types[3] = name
			}
			gi070Failed(t, s, 2)
		})
	}
	for _, name := range []string{"INT2", "INT4", "INT8"} {
		t.Run(name, func(t *testing.T) {
			s := gi070Fixture()
			for _, r := range s.steps {
				for i, n := range r.types {
					if n == "INT8" {
						r.types[i] = name
					}
					if n == "TEXT" {
						r.types[i] = "VARCHAR"
					}
				}
			}
			_, result, _ := gi070Run(t, s)
			if result != configReaderTentativeReadObservation {
				t.Fatal("allowed metadata rejected")
			}
		})
	}
}
func TestGI070OfflineReader07Scanners(t *testing.T) {
	for _, v := range []any{"12", float64(12), int32(12), []byte("12")} {
		var n configIntScanner
		if n.Scan(v) == nil {
			t.Fatal("integer coercion")
		}
	}
	var n configIntScanner
	if n.Scan(nil) != nil || n.fact.state != configNull {
		t.Fatal("integer null")
	}
	if n.Scan(int64(-9)) != nil || n.fact.value != -9 {
		t.Fatal("integer preservation")
	}
	var text configTextScanner
	if text.Scan(nil) != nil || text.fact.state != configNull {
		t.Fatal("null")
	}
	if text.Scan("") != nil || text.fact.state != configValue {
		t.Fatal("empty")
	}
	buf := []byte("global")
	if text.Scan(buf) != nil {
		t.Fatal("bytes")
	}
	buf[0] = 'X'
	if text.fact.value != "global" {
		t.Fatal("buffer alias")
	}
	for _, v := range []any{int64(3), string([]byte{255}), []byte{255}} {
		if text.Scan(v) == nil {
			t.Fatal("bad text")
		}
	}
	t.Run("non_target_decode_failure", func(t *testing.T) {
		s := gi070Fixture()
		s.steps[1].values[0][4] = int64(4)
		s.steps[4].values = append(s.steps[4].values, []driver.Value{int64(4), "other:read"})
		gi070Failed(t, s, 2)
	})
}
func TestGI070OfflineReader08TimeMapping(t *testing.T) {
	for _, v := range []any{nil, time.Date(12000, 1, 1, 0, 0, 0, 0, time.UTC), "infinity", "-infinity"} {
		var x configTimeScanner
		if x.Scan(v) != nil {
			t.Fatal("allowed time")
		}
	}
	for _, v := range []any{"2030-01-01T00:00:00Z", []byte("infinity"), int64(0)} {
		var x configTimeScanner
		if x.Scan(v) == nil {
			t.Fatal("time coercion")
		}
	}
	for _, v := range []driver.Value{"infinity", "-infinity"} {
		t.Run(fmt.Sprint(v), func(t *testing.T) { s := gi070Fixture(); s.steps[1].values[0][7] = v; gi070Failed(t, s, 6) })
	}
}
func TestGI070OfflineReader09Precision(t *testing.T) {
	for _, year := range []int{2030, 12000} {
		for _, delta := range []time.Duration{-time.Nanosecond, 0, time.Nanosecond, time.Microsecond} {
			t.Run(fmt.Sprintf("%d_%d", year, delta), func(t *testing.T) {
				s := gi070Fixture()
				t0 := time.Date(year, 1, 1, 0, 0, 0, 123456789, time.UTC)
				expiry := t0.Add(delta).In(time.FixedZone("other", 3600))
				s.steps[0].values[0][2] = t0
				s.steps[1].values[0][7] = expiry
				_, r, o := gi070Run(t, s)
				if r != configReaderTentativeReadObservation || !o.facts.bindings[0].expires.value.Equal(expiry) || o.facts.bindings[0].expires.value.Nanosecond() != expiry.Nanosecond() {
					t.Fatal("precision changed")
				}
				want := configDeny
				if delta > 0 {
					want = configAllow
				}
				if classifyConfigFacts(gi070Synthetic(o), configRead) != want {
					t.Fatal("expiry boundary")
				}
			})
		}
	}
}
func TestGI070OfflineReader10StageErrors(t *testing.T) {
	for stage := 0; stage < 6; stage++ {
		for _, kind := range []string{"query", "next", "scan", "next_close"} {
			t.Run(fmt.Sprintf("s%d_%s", stage, kind), func(t *testing.T) {
				s := gi070Fixture()
				r := s.steps[stage]
				switch kind {
				case "query":
					r.queryErr = errors.New("private-data")
				case "next":
					r.nextErr = errors.New("private-data")
				case "scan":
					r.values[0][0] = "invalid"
				case "next_close":
					r.nextErr = errors.New("private-data")
					r.closeErr = errors.New("private-data")
				}
				session, result, o := gi070Run(t, s)
				if result != configReaderUnavailable || o != nil || s.commits != 0 || len(s.queries) != stage+1 || len(session.diagnostics) == 0 {
					t.Fatal("stage failure escaped")
				}
				if kind != "query" && r.closes != 1 {
					t.Fatal("rows not closed once")
				}
				for _, d := range session.diagnostics {
					if d.category == "private-data" {
						t.Fatal("data leak")
					}
				}
			})
		}
	}
}
func TestGI070OfflineReader11ResultSets(t *testing.T) {
	for stage := 0; stage < 6; stage++ {
		for _, kind := range []string{"extra_empty", "extra_nonempty", "switch_error", "first_error"} {
			t.Run(fmt.Sprintf("s%d_%s", stage, kind), func(t *testing.T) {
				s := gi070Fixture()
				r := s.steps[stage]
				r.extra = true
				if kind == "extra_nonempty" {
					r.extraValues = [][]driver.Value{{int64(999)}}
				}
				if kind == "switch_error" {
					r.extra = false
					r.switchErr = errors.New("switch")
				}
				if kind == "first_error" {
					r.nextErr = errors.New("first")
				}
				firstRows := len(r.values)
				gi070Failed(t, s, stage+1)
				if kind == "first_error" {
					if r.switches != 0 {
						t.Fatal("switched after failure")
					}
				} else if r.switches != 1 {
					t.Fatal("extra set not observed before close")
				}
				if r.reads != firstRows+1 || r.closes != 1 {
					t.Fatal("second set scanned or cleanup wrong")
				}
			})
		}
	}
}
func TestGI070OfflineReader12Cleanup(t *testing.T) {
	for stage := 0; stage < 6; stage++ {
		for _, early := range []bool{false, true} {
			t.Run(fmt.Sprintf("s%d_early%v", stage, early), func(t *testing.T) {
				s := gi070Fixture()
				r := s.steps[stage]
				r.closeErr = errors.New("close")
				if early {
					r.types[0] = "UNKNOWN"
				}
				session, result, o := gi070Run(t, s)
				if result != configReaderUnavailable || o != nil || s.commits != 0 || len(s.queries) != stage+1 || r.closes != 1 {
					t.Fatal("close failure escaped")
				}
				before := len(s.queries)
				session.abort()
				if len(s.queries) != before || !session.rollbackAttempted {
					t.Fatal("cleanup retry")
				}
			})
		}
	}
	t.Run("rollback_error_preserved", func(t *testing.T) {
		s := gi070Fixture()
		s.steps[1].queryErr = errors.New("query")
		s.rollbackErr = errors.New("rollback")
		session, _, _ := gi070Run(t, s)
		found := false
		for _, d := range session.diagnostics {
			found = found || d.category == "rollback"
		}
		if !found {
			t.Fatal("lost rollback error")
		}
	})
}
func TestGI070OfflineReader13Structure(t *testing.T) {
	tests := map[string]func(*gi070Script){
		"missing_role":   func(s *gi070Script) { s.steps[2].values = nil },
		"duplicate_role": func(s *gi070Script) { s.steps[2].values = append(s.steps[2].values, s.steps[2].values[0]) },
		"foreign_role":   func(s *gi070Script) { s.steps[3].values[0][1] = int64(99) },
		"duplicate_edge": func(s *gi070Script) { s.steps[3].values = append(s.steps[3].values, s.steps[3].values[0]) },
		"duplicate_pair": func(s *gi070Script) {
			s.steps[3].values = append(s.steps[3].values, []driver.Value{int64(22), int64(2), int64(3)})
		},
		"missing_target":      func(s *gi070Script) { s.steps[4].values = nil },
		"missing_permission":  func(s *gi070Script) { s.steps[3].values[0][2] = int64(99) },
		"bad_code":            func(s *gi070Script) { s.steps[4].values[0][1] = "Config:read" },
		"duplicate_directory": func(s *gi070Script) { s.steps[4].values = append(s.steps[4].values, s.steps[4].values[0]) },
		"duplicate_code": func(s *gi070Script) {
			s.steps[4].values = append(s.steps[4].values, []driver.Value{int64(99), "config:read"})
		},
		"missing_code_row":   func(s *gi070Script) { s.steps[5].values = nil },
		"wrong_code_id":      func(s *gi070Script) { s.steps[5].values[0][0] = int64(99) },
		"duplicate_code_row": func(s *gi070Script) { s.steps[5].values = append(s.steps[5].values, s.steps[5].values[0]) },
		"duplicate_binding":  func(s *gi070Script) { s.steps[1].values = append(s.steps[1].values, s.steps[1].values[0]) },
		"logical_binding": func(s *gi070Script) {
			r := append([]driver.Value(nil), s.steps[1].values[0]...)
			r[0] = int64(12)
			s.steps[1].values = append(s.steps[1].values, r)
		},
		"bad_scope": func(s *gi070Script) { s.steps[1].values[0][3] = "GLOBAL" },
	}
	for name, edit := range tests {
		t.Run(name, func(t *testing.T) { s := gi070Fixture(); edit(s); gi070Failed(t, s, 6) })
	}
	t.Run("non_target_logical_duplicate", func(t *testing.T) {
		s := gi070Fixture()
		for i := int64(12); i < 14; i++ {
			s.steps[1].values = append(s.steps[1].values, []driver.Value{i, int64(7), int64(4), "odd-scope", nil, nil, nil, "infinity"})
		}
		s.steps[2].values = append(s.steps[2].values, []driver.Value{int64(4)})
		s.steps[3].values = append(s.steps[3].values, []driver.Value{int64(22), int64(4), int64(5)})
		for _, stage := range []int{4, 5} {
			s.steps[stage].values = append(s.steps[stage].values, []driver.Value{int64(5), "other:read"})
		}
		_, r, o := gi070Run(t, s)
		if r != configReaderTentativeReadObservation || len(o.facts.bindings) != 3 || classifyConfigFacts(gi070Synthetic(o), configRead) != configAllow {
			t.Fatal("non target exception lost")
		}
	})
}
func TestGI070OfflineReader14CommitProof(t *testing.T) {
	t.Run("nil_ack_only", func(t *testing.T) {
		s := gi070Fixture()
		session, r, o := gi070Run(t, s)
		if r != configReaderTentativeReadObservation || session.state != configReaderFinished || !o.commitAckObserved || s.commits != 1 || classifyConfigFacts(o.facts, configRead) != configIndeterminate {
			t.Fatal("proof isolation")
		}
		for _, st := range []configReadStage{o.facts.s0, o.facts.s1, o.facts.s2, o.facts.s3, o.facts.s4, o.facts.s4b} {
			if st.authoritative || st.visible || st.physical || st.nonNullKeys || st.exactBytes {
				t.Fatal("proof manufactured")
			}
		}
	})
	for _, err := range []error{errors.New("unknown"), sql.ErrTxDone, context.Canceled} {
		t.Run(err.Error(), func(t *testing.T) {
			s := gi070Fixture()
			s.commitErr = err
			session, r, o := gi070Run(t, s)
			if r != configReaderUnavailable || o != nil || session.state != configReaderFailed || s.commits != 1 || !session.rollbackAttempted {
				t.Fatal("commit failure")
			}
		})
	}
	t.Run("cancel_in_commit", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		s := gi070Fixture()
		s.onCommit = cancel
		s.commitErr = context.Canceled
		session, _ := beginConfigOfflineIdentity(ctx, gi070DB(t, s), "x", configRead)
		r, o := session.readRelations()
		if r != configReaderUnavailable || o != nil || s.commits != 1 {
			t.Fatal("issued commit misreported")
		}
	})
}
func TestGI070OfflineReader15LifecycleCancellation(t *testing.T) {
	for _, terminal := range []string{"finished", "failed", "rejected", "aborted"} {
		t.Run(terminal, func(t *testing.T) {
			s := gi070Fixture()
			if terminal == "rejected" {
				s.steps[0].values = nil
			}
			if terminal == "failed" {
				s.steps[1].queryErr = errors.New("query")
			}
			session, _ := gi070Start(t, s)
			switch terminal {
			case "finished", "failed":
				session.readRelations()
			case "aborted":
				session.abort()
			}
			q, c, rb, state := len(s.queries), s.commits, s.rollbacks, session.state
			for i := 0; i < 2; i++ {
				r, o := session.readRelations()
				if r != configReaderUnavailable || o != nil {
					t.Fatal("old facts replay")
				}
				session.abort()
			}
			if len(s.queries) != q || s.commits != c || s.rollbacks != rb || session.state != state {
				t.Fatal("terminal mutated")
			}
		})
	}
	t.Run("zero_nil", func(t *testing.T) {
		var nilSession *configReaderSession
		nilSession.abort()
		if _, o := nilSession.readRelations(); o != nil {
			t.Fatal("nil output")
		}
		var zero configReaderSession
		if _, o := zero.readRelations(); o != nil {
			t.Fatal("zero output")
		}
	})
	for _, kind := range []string{"nil_ctx", "wrong_ctx", "nil_tx", "wrong_tx", "nil_context", "wrong_context"} {
		t.Run(kind, func(t *testing.T) {
			s := gi070Fixture()
			session, _ := gi070Start(t, s)
			foreign := gi070Fixture()
			other, _ := gi070Start(t, foreign)
			defer other.abort()
			switch kind {
			case "nil_ctx":
				session.ctx = nil
			case "wrong_ctx":
				session.ctx = context.WithValue(context.Background(), struct{}{}, 1)
			case "nil_tx":
				session.tx = nil
			case "wrong_tx":
				session.tx = other.tx
			case "nil_context":
				session.readContext = nil
			case "wrong_context":
				session.facts.context = &configReadContext{}
			}
			session.readRelations()
			if len(s.queries) != 1 || s.commits != 0 || s.rollbacks != 1 || foreign.rollbacks != 0 {
				t.Fatal("wrong ownership cleanup")
			}
		})
	}
	t.Run("controlled_reentry", func(t *testing.T) {
		s := gi070Fixture()
		session, _ := gi070Start(t, s)
		s.steps[1].onNext = func(int) {
			q, c, rb := len(s.queries), s.commits, s.rollbacks
			r, o := session.readRelations()
			session.abort()
			if r != configReaderUnavailable || o != nil || len(s.queries) != q || s.commits != c || s.rollbacks != rb {
				t.Fatal("reentry issued operation")
			}
		}
		r, _ := session.readRelations()
		if r != configReaderTentativeReadObservation {
			t.Fatal("owner interrupted")
		}
	})
	for stage := 1; stage < 6; stage++ {
		for _, atEOF := range []bool{false, true} {
			t.Run(fmt.Sprintf("cancel_s%d_eof%v", stage, atEOF), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				s := gi070Fixture()
				r := s.steps[stage]
				r.onNext = func(at int) {
					if !atEOF || at == len(r.values) {
						cancel()
					}
				}
				session, _ := beginConfigOfflineIdentity(ctx, gi070DB(t, s), "x", configRead)
				result, o := session.readRelations()
				if result != configReaderUnavailable || o != nil || len(s.queries) != stage+1 || s.commits != 0 {
					t.Fatal("cancel continued")
				}
			})
		}
	}
	t.Run("fresh_recovery", func(t *testing.T) {
		bad := gi070Fixture()
		bad.steps[4].nextErr = errors.New("decode")
		gi070Failed(t, bad, 5)
		fresh := gi070Fixture()
		_, r, o := gi070Run(t, fresh)
		if r != configReaderTentativeReadObservation || o == nil || len(fresh.queries) != 6 {
			t.Fatal("fresh recovery")
		}
	})
}

// Codec evidence is local pgx v5.7.1 DecodeDatabaseSQLValue, not a database/sql
// transaction, server typmod, schema, visibility, or COMMIT proof.
func TestGI070OfflineReaderPGXCodec(t *testing.T) {
	m := pgtype.NewMap()
	codec := pgtype.TimestamptzCodec{}
	for _, format := range []int16{pgtype.BinaryFormatCode, pgtype.TextFormatCode} {
		for _, which := range []string{"null", "finite", "positive", "negative"} {
			t.Run(fmt.Sprintf("%d_%s", format, which), func(t *testing.T) {
				var src []byte
				if which != "null" {
					if format == pgtype.TextFormatCode {
						switch which {
						case "finite":
							src = []byte("2030-01-01\x2001:00:00.123456+01:00")
						case "positive":
							src = []byte("infinity")
						case "negative":
							src = []byte("-infinity")
						}
					} else {
						src = make([]byte, 8)
						var n int64
						switch which {
						case "finite":
							n = 946771200123456
						case "positive":
							n = 1<<63 - 1
						case "negative":
							n = -1 << 63
						}
						binary.BigEndian.PutUint64(src, uint64(n))
					}
				}
				value, err := codec.DecodeDatabaseSQLValue(m, pgtype.TimestamptzOID, format, src)
				if err != nil {
					t.Fatal(err)
				}
				var scan configTimeScanner
				if scan.Scan(value) != nil {
					t.Fatal("stdlib output rejected")
				}
				switch which {
				case "null":
					if scan.fact.state != configTimeNull {
						t.Fatal("null")
					}
				case "finite":
					if scan.fact.state != configTimeFiniteZoned || scan.fact.value.Nanosecond() != 123456000 {
						t.Fatal("finite microseconds")
					}
				case "positive":
					if scan.fact.state != configTimePositiveInfinity {
						t.Fatal("infinity")
					}
				case "negative":
					if scan.fact.state != configTimeNegativeInfinity {
						t.Fatal("-infinity")
					}
				}
			})
		}
	}
	t.Run("timestamp_time_not_metadata_proof", func(t *testing.T) {
		value, err := (&pgtype.TimestampCodec{}).DecodeDatabaseSQLValue(m, pgtype.TimestampOID, pgtype.TextFormatCode, []byte("2030-01-01\x2000:00:00"))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := value.(time.Time); !ok {
			t.Fatal("expected time.Time")
		}
		if configReaderTypeAllowed("time", "TIMESTAMP") {
			t.Fatal("unzoned accepted")
		}
	})
	t.Run("decode_failure", func(t *testing.T) {
		if _, err := codec.DecodeDatabaseSQLValue(m, pgtype.TimestamptzOID, pgtype.BinaryFormatCode, []byte{1}); err == nil {
			t.Fatal("invalid binary")
		}
	})
}

func TestGI070OfflineReaderAdditionalCheckpoints(t *testing.T) {
	for stage := 0; stage < 6; stage++ {
		t.Run(fmt.Sprintf("close_cancel_s%d", stage), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			script := gi070Fixture()
			script.steps[stage].onClose = cancel
			session, result := beginConfigOfflineIdentity(ctx, gi070DB(t, script), "x", configRead)
			var observation *configReadObservation
			if session.state == configReaderPaused {
				result, observation = session.readRelations()
			}
			if result != configReaderUnavailable || observation != nil || len(script.queries) != stage+1 || script.commits != 0 {
				t.Fatal("close checkpoint continued")
			}
		})
	}
	t.Run("fixed_write", func(t *testing.T) {
		script := gi070Fixture()
		for _, i := range []int{4, 5} {
			script.steps[i].values[0][1] = "config:write"
		}
		session, _ := beginConfigOfflineIdentity(context.Background(), gi070DB(t, script), "x", configWrite)
		r, o := session.readRelations()
		if r != configReaderTentativeReadObservation || o.facts.context.permission != configWrite || classifyConfigFacts(gi070Synthetic(o), configWrite) != configAllow {
			t.Fatal("write permission")
		}
	})
	t.Run("inconsistent_t0", func(t *testing.T) {
		script := gi070Fixture()
		row := append([]driver.Value(nil), script.steps[0].values[0]...)
		row[2] = row[2].(time.Time).Add(time.Second)
		script.steps[0].values = append(script.steps[0].values, row)
		gi070Failed(t, script, 1)
	})
	t.Run("byte_text_full_flow", func(t *testing.T) {
		script := gi070Fixture()
		script.steps[1].values[0][3] = []byte("global")
		script.steps[1].values[0][4] = []byte("")
		for _, i := range []int{4, 5} {
			script.steps[i].values[0][1] = []byte("config:read")
		}
		_, r, o := gi070Run(t, script)
		if r != configReaderTentativeReadObservation || o.facts.bindings[0].tenant.state != configValue || o.facts.bindings[0].project.state != configNull {
			t.Fatal("text state lost")
		}
	})
}

// A legal Context need not be comparable as an interface value.
type gi070NonComparableContext struct {
	context.Context
	values []string
}

func TestGI070OfflineReaderNonComparableContext(t *testing.T) {
	for _, abort := range []bool{false, true} {
		t.Run(fmt.Sprintf("abort_%v", abort), func(t *testing.T) {
			original := gi070NonComparableContext{Context: context.Background(), values: []string{"marker"}}
			script := gi070Fixture()
			session, _ := beginConfigOfflineIdentity(original, gi070DB(t, script), "x", configRead)
			if session.state != configReaderPaused {
				t.Fatal("identity failed")
			}
			if abort {
				session.abort()
				if session.state != configReaderAborted || script.rollbacks != 1 {
					t.Fatal("cleanup failed")
				}
				return
			}
			result, observation := session.readRelations()
			if result != configReaderTentativeReadObservation || observation == nil || script.commits != 1 {
				t.Fatal("valid context rejected")
			}
			for _, passed := range script.contexts {
				v, ok := passed.(gi070NonComparableContext)
				if !ok || len(v.values) != 1 || &v.values[0] != &original.values[0] {
					t.Fatal("original context not forwarded")
				}
			}
			session.abort()
			if script.rollbacks != 0 {
				t.Fatal("finished session rolled back")
			}
		})
	}
}
