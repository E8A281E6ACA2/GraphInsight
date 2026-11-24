package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"
)

func parserEngineCols() []string {
	return []string{
		"id", "engine_uid", "name", "provider", "deployment_mode", "base_url", "endpoint_path",
		"api_key_encrypted", "api_key_masked", "supported_extensions_json", "fallback_policy",
		"timeout_seconds", "extra_config_json", "is_builtin", "is_default", "is_enabled",
		"last_health_status", "last_health_version", "last_health_checked_at", "last_health_error",
		"created_by", "updated_by", "created_at", "updated_at",
	}
}

func TestStage23ParserEngineSecretLifecycleAndBuiltinProtection(t *testing.T) {
	now := time.Date(2026, 11, 24, 18, 0, 0, 0, time.UTC)
	const secret = "stage23-admin-secret-key"
	rawKey := "sk-mineru-test-999988887777"
	encInitial, err := EncryptModelAPIKey(secret, rawKey)
	if err != nil {
		t.Fatalf("EncryptModelAPIKey failed: %v", err)
	}
	masked := MaskModelAPIKey(rawKey)

	var captured [][]driver.NamedValue
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			// 1. CreateParserEngine insert
			{
				matchSQL: "INSERT INTO admin_parser_engines",
				cols:     parserEngineCols(),
				rows: [][]driver.Value{{
					int64(2), "pe_mineru", "MinerU Cloud", "mineru", "cloud_api", "https://mineru.example.com", "/file_parse",
					encInitial, masked, `["pdf"]`, "fallback_native", int64(120), `{}`, false, false, true,
					nil, nil, nil, nil, nil, nil, now, now,
				}},
			},
			// 2. UpdateParserEngine with blank api_key preserves encInitial
			{
				matchSQL: "FROM admin_parser_engines WHERE engine_uid",
				cols:     parserEngineCols(),
				rows: [][]driver.Value{{
					int64(2), "pe_mineru", "MinerU Cloud", "mineru", "cloud_api", "https://mineru.example.com", "/file_parse",
					encInitial, masked, `["pdf"]`, "fallback_native", int64(120), `{}`, false, false, true,
					nil, nil, nil, nil, nil, nil, now, now,
				}},
			},
			{
				matchSQL: "UPDATE admin_parser_engines",
				cols:     parserEngineCols(),
				rows: [][]driver.Value{{
					int64(2), "pe_mineru", "MinerU Cloud v2", "mineru", "cloud_api", "https://mineru.example.com", "/file_parse",
					encInitial, masked, `["pdf"]`, "fallback_native", int64(120), `{}`, false, false, true,
					nil, nil, nil, nil, nil, nil, now, now,
				}},
			},
			// 3. UpdateParserEngine with clear_api_key=true clears secret
			{
				matchSQL: "FROM admin_parser_engines WHERE engine_uid",
				cols:     parserEngineCols(),
				rows: [][]driver.Value{{
					int64(2), "pe_mineru", "MinerU Cloud v2", "mineru", "cloud_api", "https://mineru.example.com", "/file_parse",
					encInitial, masked, `["pdf"]`, "fallback_native", int64(120), `{}`, false, false, true,
					nil, nil, nil, nil, nil, nil, now, now,
				}},
			},
			{
				matchSQL: "UPDATE admin_parser_engines",
				cols:     parserEngineCols(),
				rows: [][]driver.Value{{
					int64(2), "pe_mineru", "MinerU Cloud v2", "mineru", "cloud_api", "https://mineru.example.com", "/file_parse",
					nil, "", `["pdf"]`, "fallback_native", int64(120), `{}`, false, false, true,
					nil, nil, nil, nil, nil, nil, now, now,
				}},
			},
			// 4. SoftDeleteParserEngine on builtin returns ErrBuiltinEngineProtected
			{
				matchSQL: "FROM admin_parser_engines WHERE engine_uid",
				cols:     parserEngineCols(),
				rows: [][]driver.Value{{
					int64(1), "builtin-native-default", "GraphInsight Builtin Native", "native", "builtin", "", "",
					nil, "", `["pdf","md"]`, "fallback_native", int64(120), `{}`, true, true, true,
					"healthy", "native-v1", now, nil, nil, nil, now, now,
				}},
			},
		},
	}

	db := sql.OpenDB(paramCaptureConnector{s: script, params: &captured})
	defer db.Close()
	client := &Client{db: db}

	created, err := client.CreateParserEngine(context.Background(), CreateParserEngineInput{
		EngineUID:      "pe_mineru",
		Name:           "MinerU Cloud",
		Provider:       "mineru",
		DeploymentMode: "cloud_api",
		BaseURL:        "https://mineru.example.com",
		APIKey:         rawKey,
	}, secret)
	if err != nil {
		t.Fatalf("CreateParserEngine failed: %v", err)
	}
	if !created.HasAPIKey || created.APIKeyMasked != masked {
		t.Fatalf("unexpected masked key: %+v", created)
	}
	// Verify DB param $7 is enc:v1 ciphertext, never plaintext
	insertKeyParam, _ := captured[0][6].Value.(string)
	if !strings.HasPrefix(insertKeyParam, "enc:v1:") || strings.Contains(insertKeyParam, rawKey) {
		t.Fatalf("expected encrypted api_key param, got %q", insertKeyParam)
	}

	// Blank api_key preserves encrypted ciphertext
	blank := "   "
	newName := "MinerU Cloud v2"
	_, err = client.UpdateParserEngine(context.Background(), "pe_mineru", UpdateParserEngineInput{
		Name:   &newName,
		APIKey: &blank,
	}, secret)
	if err != nil {
		t.Fatalf("UpdateParserEngine blank key failed: %v", err)
	}
	preservedKeyParam, _ := captured[2][5].Value.(string)
	if preservedKeyParam != encInitial {
		t.Fatalf("expected preserved ciphertext %s, got %v", encInitial, captured[2][5].Value)
	}

	// clear_api_key clears secret
	cleared, err := client.UpdateParserEngine(context.Background(), "pe_mineru", UpdateParserEngineInput{
		ClearAPIKey: true,
	}, secret)
	if err != nil {
		t.Fatalf("UpdateParserEngine clear key failed: %v", err)
	}
	if cleared.HasAPIKey || cleared.APIKeyMasked != "" {
		t.Fatalf("expected cleared key, got %+v", cleared)
	}
	if captured[4][5].Value != nil {
		t.Fatalf("expected nil api_key_encrypted on clear_api_key, got %v", captured[4][5].Value)
	}

	// Builtin cannot be deleted
	err = client.SoftDeleteParserEngine(context.Background(), "builtin-native-default")
	if !errors.Is(err, ErrBuiltinEngineProtected) {
		t.Fatalf("expected ErrBuiltinEngineProtected, got %v", err)
	}
}

func TestStage23SetDefaultParserEngineTransaction(t *testing.T) {
	now := time.Date(2026, 11, 24, 18, 0, 0, 0, time.UTC)
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "SELECT 1 FROM admin_parser_engines",
				cols:     []string{"?column?"},
				rows:     [][]driver.Value{{int64(1)}},
			},
			{
				matchSQL: "UPDATE admin_parser_engines SET is_default = FALSE",
			},
			{
				matchSQL: "UPDATE admin_parser_engines SET is_default = TRUE",
				cols:     parserEngineCols(),
				rows: [][]driver.Value{{
					int64(2), "pe_mineru", "MinerU Local", "mineru", "local_self_hosted", "http://127.0.0.1:8009", "/file_parse",
					nil, "", `["pdf"]`, "fallback_native", int64(120), `{}`, false, true, true,
					nil, nil, nil, nil, nil, nil, now, now,
				}},
			},
		},
	}
	db := sql.OpenDB(mrConnector{s: script})
	defer db.Close()
	client := &Client{db: db}

	rec, err := client.SetDefaultParserEngine(context.Background(), "pe_mineru")
	if err != nil {
		t.Fatalf("SetDefaultParserEngine failed: %v", err)
	}
	if !rec.IsDefault || !rec.IsEnabled || rec.EngineUID != "pe_mineru" {
		t.Fatalf("unexpected default engine: %+v", rec)
	}
}
