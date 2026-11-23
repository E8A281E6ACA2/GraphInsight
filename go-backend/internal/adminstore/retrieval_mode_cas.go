package adminstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"
)

const RetrievalModeMaxVersion int64 = 2147483647
const retrievalModeMaxSafeID int64 = 9007199254740991

// RetrievalModeError deliberately carries neither raw data nor a driver error.
type RetrievalModeError struct {
	Status  int
	Code    string
	Message string
}

func (e *RetrievalModeError) Error() string { return e.Code }
func retrievalModeFailure(code string) error {
	e := &RetrievalModeError{Status: 503, Code: code, Message: "配置数据服务不可用"}
	switch code {
	case "INVALID_BODY":
		e.Status = 400
		e.Message = "请求体错误"
	case "NOT_FOUND":
		e.Status = 404
		e.Message = "配置不存在"
	case "VERSION_CONFLICT":
		e.Status = 409
		e.Message = "配置版本已变更"
	case "UNKNOWN_COMMIT":
		e.Message = "保存结果待核实"
	}
	return e
}

// InvalidRetrievalModeBody is shared with the target-only HTTP parser.
func InvalidRetrievalModeBody() error { return retrievalModeFailure("INVALID_BODY") }
func RetrievalModeUnavailable() error { return retrievalModeFailure("ADMIN_STORE_UNAVAILABLE") }
func ValidRetrievalModeValue(v string) bool {
	switch v {
	case "keyword", "vector", "hybrid", "graph_hybrid":
		return true
	}
	return false
}

type RetrievalModeInput struct {
	Value           string
	ExpectedVersion int64
}

// Actor is explicit synthetic input at L0, not an authorization capability.
// Production construction and trusted context wiring are intentionally absent.
type RetrievalModeActor struct {
	ID      int64
	TraceID string
}
type RetrievalModeRawRow struct {
	ID, Category, Key, Value, IsSensitive, IsEncrypted, UpdatedBy, UpdatedAt, Version any
}
type RetrievalModeDTO struct {
	ID          int64      `json:"id"`
	Category    string     `json:"category"`
	Key         string     `json:"key"`
	Value       string     `json:"value"`
	IsSensitive bool       `json:"is_sensitive"`
	IsEncrypted bool       `json:"is_encrypted"`
	UpdatedBy   *int64     `json:"updated_by,omitempty"`
	UpdatedAt   *time.Time `json:"updated_at"`
	Version     int64      `json:"version"`
}

func rawRetrievalInteger(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int32:
		return int64(n), true
	case int:
		return int64(n), true
	}
	return (0), false
}
func ClassifyRetrievalModeRows(rows []RetrievalModeRawRow, complete bool) (RetrievalModeDTO, error) {
	bad := func() (RetrievalModeDTO, error) { return RetrievalModeDTO{}, RetrievalModeUnavailable() }
	if !complete || len(rows) > 1 {
		return bad()
	}
	if len(rows) == 0 {
		return RetrievalModeDTO{}, retrievalModeFailure("NOT_FOUND")
	}
	r := rows[0]
	id, ok := rawRetrievalInteger(r.ID)
	if !ok || id < 1 || id > retrievalModeMaxSafeID {
		return bad()
	}
	version, ok := rawRetrievalInteger(r.Version)
	if !ok || version < 1 || version > RetrievalModeMaxVersion {
		return bad()
	}
	category, ok := r.Category.(string)
	if !ok || category != "retrieval" {
		return bad()
	}
	key, ok := r.Key.(string)
	if !ok || key != "mode" {
		return bad()
	}
	value, ok := r.Value.(string)
	if !ok || !ValidRetrievalModeValue(value) {
		return bad()
	}
	sensitive, ok := r.IsSensitive.(bool)
	if !ok || sensitive {
		return bad()
	}
	encrypted, ok := r.IsEncrypted.(bool)
	if !ok || encrypted {
		return bad()
	}
	d := RetrievalModeDTO{ID: id, Category: category, Key: key, Value: value, Version: version}
	if r.UpdatedBy != nil {
		n, ok := rawRetrievalInteger(r.UpdatedBy)
		if !ok || n < 1 || n > retrievalModeMaxSafeID {
			return bad()
		}
		d.UpdatedBy = &n
	}
	if r.UpdatedAt != nil {
		t, ok := r.UpdatedAt.(time.Time)
		if !ok {
			return bad()
		}
		if _, err := t.MarshalJSON(); err != nil {
			return bad()
		}
		d.UpdatedAt = &t
	}
	return d, nil
}

const retrievalModeColumns = `id, category, key, value, is_sensitive, is_encrypted, updated_by, updated_at, version`

// Unwired: no existing Client method or route constructs this adapter.
type RetrievalModeCASAdapter struct{ db *sql.DB }

func NewRetrievalModeCASAdapter(db *sql.DB) *RetrievalModeCASAdapter {
	return &RetrievalModeCASAdapter{db: db}
}
func readRetrievalModeRows(rows *sql.Rows) (RetrievalModeDTO, error) {
	defer rows.Close()
	raw := make([]RetrievalModeRawRow, 0, 1)
	for rows.Next() {
		var r RetrievalModeRawRow
		if err := rows.Scan(&r.ID, &r.Category, &r.Key, &r.Value, &r.IsSensitive, &r.IsEncrypted, &r.UpdatedBy, &r.UpdatedAt, &r.Version); err != nil {
			return RetrievalModeDTO{}, RetrievalModeUnavailable()
		}
		raw = append(raw, r)
		if len(raw) > 1 {
			return RetrievalModeDTO{}, RetrievalModeUnavailable()
		}
	}
	if rows.Err() != nil {
		return RetrievalModeDTO{}, RetrievalModeUnavailable()
	}
	if rows.NextResultSet() || rows.Err() != nil {
		return RetrievalModeDTO{}, RetrievalModeUnavailable()
	}
	if rows.Close() != nil || rows.Err() != nil {
		return RetrievalModeDTO{}, RetrievalModeUnavailable()
	}
	return ClassifyRetrievalModeRows(raw, true)
}
func (a *RetrievalModeCASAdapter) Get(ctx context.Context) (RetrievalModeDTO, error) {
	if ctx == nil || a == nil || a.db == nil {
		return RetrievalModeDTO{}, RetrievalModeUnavailable()
	}
	rows, err := a.db.QueryContext(ctx, `SELECT `+retrievalModeColumns+` FROM admin_configs WHERE category = $1 AND key = $2`, "retrieval", "mode")
	if err != nil {
		return RetrievalModeDTO{}, RetrievalModeUnavailable()
	}
	return readRetrievalModeRows(rows)
}
func (a *RetrievalModeCASAdapter) CompareAndSwap(ctx context.Context, in RetrievalModeInput, actor RetrievalModeActor) (RetrievalModeDTO, error) {
	fail := func() (RetrievalModeDTO, error) { return RetrievalModeDTO{}, RetrievalModeUnavailable() }
	if !ValidRetrievalModeValue(in.Value) || in.ExpectedVersion < 1 || in.ExpectedVersion > RetrievalModeMaxVersion {
		return RetrievalModeDTO{}, InvalidRetrievalModeBody()
	}
	if ctx == nil || a == nil || a.db == nil || actor.ID < 1 || actor.ID > retrievalModeMaxSafeID || !validRetrievalTrace(actor.TraceID) {
		return fail()
	}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: false})
	if err != nil {
		return fail()
	}
	defer tx.Rollback() // Cleanup only: never changes the selected outcome after Commit.
	rows, err := tx.QueryContext(ctx, `SELECT `+retrievalModeColumns+` FROM admin_configs WHERE category = $1 AND key = $2 FOR UPDATE`, "retrieval", "mode")
	if err != nil {
		return fail()
	}
	before, err := readRetrievalModeRows(rows)
	if err != nil {
		return RetrievalModeDTO{}, err
	}
	if before.Version != in.ExpectedVersion {
		return RetrievalModeDTO{}, retrievalModeFailure("VERSION_CONFLICT")
	}
	if before.Version == RetrievalModeMaxVersion {
		return fail()
	}
	rows, err = tx.QueryContext(ctx, `UPDATE admin_configs SET value = $3, updated_by = $4, updated_at = NOW(), version = version +1 WHERE category = $1 AND key = $2 AND version = $5 RETURNING `+retrievalModeColumns, "retrieval", "mode", in.Value, actor.ID, in.ExpectedVersion)
	if err != nil {
		return fail()
	}
	after, err := readRetrievalModeRows(rows)
	if err != nil || after.ID != before.ID || after.Value != in.Value || after.Version != before.Version+1 || after.UpdatedBy == nil || *after.UpdatedBy != actor.ID {
		return fail()
	}
	details, _ := json.Marshal(struct {
		Category string `json:"category"`
		Key      string `json:"key"`
		Before   int64  `json:"version_before"`
		After    int64  `json:"version_after"`
	}{"retrieval", "mode", before.Version, after.Version})
	result, err := tx.ExecContext(ctx, `INSERT INTO admin_logs (user_id, operator_id, tenant_id, trace_id, action, resource, resource_id, details, ip_address, user_agent, status) VALUES ($1, $1, NULL, $2, 'update', 'config', $3, $4, NULL, NULL, 'success')`, actor.ID, actor.TraceID, strconv.FormatInt(after.ID, 10), string(details))
	if err != nil || result == nil {
		return fail()
	}
	n, err := retrievalModeRowsAffected(result)
	if err != nil || n != 1 {
		return fail()
	}
	if tx.Commit() != nil {
		return RetrievalModeDTO{}, retrievalModeFailure("UNKNOWN_COMMIT")
	}
	return after, nil
}

// database/sql can wrap a nil driver.Result in a non-nil sql.Result.
// Such a broken driver result is a precommit failure, never permission to commit.
func retrievalModeRowsAffected(result sql.Result) (n int64, err error) {
	defer func() {
		if recover() != nil {
			n = 0
			err = RetrievalModeUnavailable()
		}
	}()
	return result.RowsAffected()
}
func validRetrievalTrace(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
