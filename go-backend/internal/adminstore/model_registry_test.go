package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/config"
)

type modelRegistryOfflineStep struct {
	matchSQL string
	cols     []string
	rows     [][]driver.Value
	err      error
}

type modelRegistryOfflineScript struct {
	mu       sync.Mutex
	steps    []modelRegistryOfflineStep
	idx      int
	executed []string
}

func (s *modelRegistryOfflineScript) next(query string) (modelRegistryOfflineStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.executed = append(s.executed, strings.Join(strings.Fields(query), " "))
	if s.idx >= len(s.steps) {
		return modelRegistryOfflineStep{}, errors.New("unexpected SQL call: " + strings.Join(strings.Fields(query), " "))
	}
	step := s.steps[s.idx]
	s.idx++
	if step.matchSQL != "" && !strings.Contains(strings.ToLower(query), strings.ToLower(step.matchSQL)) {
		return modelRegistryOfflineStep{}, errors.New("SQL mismatch: got=" + strings.Join(strings.Fields(query), " ") + " want contains=" + step.matchSQL)
	}
	return step, step.err
}

type mrConnector struct{ s *modelRegistryOfflineScript }

func (c mrConnector) Connect(_ context.Context) (driver.Conn, error) { return &mrConn{s: c.s}, nil }
func (c mrConnector) Driver() driver.Driver                        { return nil }

type mrConn struct{ s *modelRegistryOfflineScript }

func (c *mrConn) Prepare(_ string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *mrConn) Close() error                          { return nil }
func (c *mrConn) Begin() (driver.Tx, error)             { return c.BeginTx(context.Background(), driver.TxOptions{}) }
func (c *mrConn) BeginTx(_ context.Context, _ driver.TxOptions) (driver.Tx, error) {
	return &mrTx{}, nil
}
func (c *mrConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	step, err := c.s.next(query)
	if err != nil {
		return nil, err
	}
	return &mrRows{cols: step.cols, rows: step.rows}, nil
}
func (c *mrConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	_, err := c.s.next(query)
	if err != nil {
		return nil, err
	}
	return driver.RowsAffected(1), nil
}

type mrTx struct{}

func (t *mrTx) Commit() error   { return nil }
func (t *mrTx) Rollback() error { return nil }

type mrRows struct {
	cols []string
	rows [][]driver.Value
	pos  int
}

func (r *mrRows) Columns() []string { return r.cols }
func (r *mrRows) Close() error      { return nil }
func (r *mrRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.pos])
	r.pos++
	return nil
}

func modelConfigRowValues(id int64, uid, name, cat, prov, baseURL, modelName, encKey, masked string, isDefault, isEnabled bool) []driver.Value {
	now := time.Date(2026, 11, 24, 1, 0, 0, 0, time.UTC)
	return []driver.Value{
		id, uid, name, cat, prov, baseURL, modelName, encKey, masked,
		isDefault, isEnabled, `{"temperature":0.2}`, nil, nil, nil, int64(7), int64(7), now, now,
	}
}

var modelSelectCols = []string{
	"id", "model_uid", "name", "category", "provider", "base_url", "model_name",
	"api_key_encrypted", "api_key_masked", "is_default", "is_enabled", "extra_config_json",
	"last_test_status", "last_test_latency_ms", "last_tested_at",
	"created_by", "updated_by", "created_at", "updated_at",
}

func TestModelValidationAndJSONNeverExposesCiphertext(t *testing.T) {
	if _, err := NormalizeModelCategory("badcat"); !errors.Is(err, ErrModelValidation) {
		t.Fatalf("expected ErrModelValidation for bad category, got %v", err)
	}
	for _, badURL := range []string{
		"ftp://example.com",
		"https://user:pass@example.com/v1",
		"https://api.example.com/v1?api_key=sk-123",
		"https://api.example.com/v1#frag",
		"https://" + strings.Repeat("a", 510) + ".com",
	} {
		if _, err := ValidateModelBaseURL(badURL, true); !errors.Is(err, ErrModelValidation) {
			t.Fatalf("expected ValidateModelBaseURL reject %q, got %v", badURL, err)
		}
	}
	if _, _, err := ValidateModelExtraConfig(map[string]interface{}{"api_key": "sk-secret"}); !errors.Is(err, ErrModelValidation) {
		t.Fatalf("expected extra_config secret field rejected, got %v", err)
	}
	item := ModelConfigItem{
		ModelUID:        "mdl-demo",
		APIKeyEncrypted: "enc:v1:supersecretciphertext",
		APIKeyMasked:    "sk-d****wxyz",
		HasAPIKey:       true,
	}
	raw, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("Marshal ModelConfigItem: %v", err)
	}
	if strings.Contains(string(raw), "api_key_encrypted") || strings.Contains(string(raw), "enc:v1:") {
		t.Fatalf("JSON leaked ciphertext: %s", string(raw))
	}
}

func TestModelRegistryOfflineCreatePreserveClearFreezeAndProbeRead(t *testing.T) {
	ctx := context.Background()
	secret := "stage13-unit-secret"
	plainKey := "sk-live-secret-99887766"
	encKey, err := EncryptModelAPIKey(secret, plainKey)
	if err != nil {
		t.Fatalf("EncryptModelAPIKey: %v", err)
	}
	uid := 7
	av := int64(3)
	subj := "admin@example.invalid"

	// 1. Write freeze fails closed BEFORE mutation
	freezeScript := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "FROM ops_protocol_state", cols: []string{"switchover_state", "write_freeze"}, rows: [][]driver.Value{{"write_frozen", true}}},
		},
	}
	freezeClient := &Client{db: sql.OpenDB(mrConnector{freezeScript}), opsWriteFreezeCheckEnabled: true, adminSecretKey: secret}
	if _, err := freezeClient.CreateModelConfigWithAudit(ctx, ModelConfigCreateRequest{
		Name: "Frozen LLM", Category: "llm", Provider: "openai", ModelName: "gpt-test",
	}, ModelAuditContext{ActorID: &uid}); !errors.Is(err, ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen, got %v", err)
	}

	// 2. GetModelConfigProbeTarget reads without FOR UPDATE lock and decrypts key
	probeScript := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "FROM admin_model_configs", cols: modelSelectCols, rows: [][]driver.Value{
				modelConfigRowValues(11, "mdl-p1", "Probe LLM", "llm", "openai", "https://api.example.com/v1", "gpt-4o", encKey, "sk-l****7766", true, true),
			}},
		},
	}
	probeClient := &Client{db: sql.OpenDB(mrConnector{probeScript}), adminSecretKey: secret}
	target, err := probeClient.GetModelConfigProbeTarget(ctx, "mdl-p1")
	if err != nil {
		t.Fatalf("GetModelConfigProbeTarget: %v", err)
	}
	if target.PlainAPIKey != plainKey {
		t.Fatalf("decrypted key mismatch: got %q", target.PlainAPIKey)
	}
	if strings.Contains(strings.ToLower(probeScript.executed[0]), "for update") {
		t.Fatalf("GetModelConfigProbeTarget MUST NOT hold FOR UPDATE lock: %s", probeScript.executed[0])
	}

	// 3. Update blank key preserves existing encKey; auth_version mismatch -> ErrAuthVersionRevoked
	revokedScript := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "FROM admin_users", cols: []string{"is_active", "auth_version"}, rows: [][]driver.Value{{true, int64(4)}}},
		},
	}
	revClient := &Client{db: sql.OpenDB(mrConnector{revokedScript}), adminSecretKey: secret}
	if _, err := revClient.RecordModelConfigTestWithAudit(ctx, "mdl-p1", ModelTestResultUpdate{
		TestStatus: "success", LatencyMS: 42, TestedAt: time.Now(),
	}, ModelAuditContext{
		ActorID:          &uid,
		Subject:          &subj,
		AuthVersion:      &av,
		AuthVersionCheck: AuthVersionCheck{Enforce: true, HasUID: true, UID: 7, HasAuthVersion: true, AuthVersion: av},
	}); !errors.Is(err, ErrAuthVersionRevoked) {
		t.Fatalf("expected ErrAuthVersionRevoked on bumped auth_version, got %v", err)
	}

	// 4. Blank API key preserved on UpdateModelConfigWithAudit
	updScript := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "FROM admin_users", cols: []string{"is_active", "auth_version"}, rows: [][]driver.Value{{true, av}}},
			{matchSQL: "SELECT category FROM admin_model_configs", cols: []string{"category"}, rows: [][]driver.Value{{"llm"}}},
			{matchSQL: "SELECT", cols: modelSelectCols, rows: [][]driver.Value{
				modelConfigRowValues(11, "mdl-p1", "Probe LLM", "llm", "openai", "https://api.example.com/v1", "gpt-4o", encKey, "sk-l****7766", true, true),
			}},
			{matchSQL: "UPDATE admin_model_configs", cols: modelSelectCols, rows: [][]driver.Value{
				modelConfigRowValues(11, "mdl-p1", "Renamed LLM", "llm", "openai", "https://api.example.com/v1", "gpt-4o", encKey, "sk-l****7766", true, true),
			}},
			{matchSQL: "INSERT INTO admin_logs"},
			{matchSQL: "INSERT INTO audit_event_ledger", cols: []string{"id"}, rows: [][]driver.Value{{int64(1)}}},
		},
	}
	updClient := &Client{db: sql.OpenDB(mrConnector{updScript}), adminSecretKey: secret}
	updClient.initAuditFromConfig(config.Config{AdminSecretKey: secret})
	newName := "Renamed LLM"
	blankKey := "   "
	updated, err := updClient.UpdateModelConfigWithAudit(ctx, "mdl-p1", ModelConfigUpdateRequest{
		Name:   &newName,
		APIKey: &blankKey,
	}, ModelAuditContext{
		ActorID:          &uid,
		Subject:          &subj,
		AuthVersion:      &av,
		AuthVersionCheck: AuthVersionCheck{Enforce: true, HasUID: true, UID: 7, HasAuthVersion: true, AuthVersion: av},
	})
	if err != nil {
		t.Fatalf("UpdateModelConfigWithAudit blank key: %v", err)
	}
	if !updated.HasAPIKey || updated.APIKeyMasked != "sk-l****7766" || updated.APIKeyEncrypted != encKey {
		t.Fatalf("expected existing encrypted key preserved on blank update, got %+v", updated)
	}

	// 5. clear_api_key=true erases encrypted key and mask
	clrScript := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "FROM admin_users", cols: []string{"is_active", "auth_version"}, rows: [][]driver.Value{{true, av}}},
			{matchSQL: "SELECT category FROM admin_model_configs", cols: []string{"category"}, rows: [][]driver.Value{{"llm"}}},
			{matchSQL: "SELECT", cols: modelSelectCols, rows: [][]driver.Value{
				modelConfigRowValues(11, "mdl-p1", "Renamed LLM", "llm", "openai", "https://api.example.com/v1", "gpt-4o", encKey, "sk-l****7766", true, true),
			}},
			{matchSQL: "UPDATE admin_model_configs", cols: modelSelectCols, rows: [][]driver.Value{
				modelConfigRowValues(11, "mdl-p1", "Renamed LLM", "llm", "openai", "https://api.example.com/v1", "gpt-4o", "", "", true, true),
			}},
			{matchSQL: "INSERT INTO admin_logs"},
			{matchSQL: "INSERT INTO audit_event_ledger", cols: []string{"id"}, rows: [][]driver.Value{{int64(2)}}},
		},
	}
	clrClient := &Client{db: sql.OpenDB(mrConnector{clrScript}), adminSecretKey: secret}
	clrClient.initAuditFromConfig(config.Config{AdminSecretKey: secret})
	cleared, err := clrClient.UpdateModelConfigWithAudit(ctx, "mdl-p1", ModelConfigUpdateRequest{
		ClearAPIKey: true,
	}, ModelAuditContext{
		ActorID:          &uid,
		Subject:          &subj,
		AuthVersion:      &av,
		AuthVersionCheck: AuthVersionCheck{Enforce: true, HasUID: true, UID: 7, HasAuthVersion: true, AuthVersion: av},
	})
	if err != nil {
		t.Fatalf("UpdateModelConfigWithAudit clear_api_key: %v", err)
	}
	if cleared.HasAPIKey || cleared.APIKeyMasked != "" || cleared.APIKeyEncrypted != "" {
		t.Fatalf("expected cleared API key fields, got %+v", cleared)
	}
}
