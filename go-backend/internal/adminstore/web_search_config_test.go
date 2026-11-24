package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"testing"
	"time"
)

func TestWebSearchConfigEncryptionAndAuditTx(t *testing.T) {
	if _, err := NormalizeWebSearchProviderType("google_scrape"); err == nil {
		t.Fatal("expected unsupported provider_type error")
	}

	now := time.Now().UTC()
	actorID := 11
	av := int64(1)
	subject := "opsadmin"
	meta := ModelAuditContext{
		ActorID:          &actorID,
		Subject:          &subject,
		AuthVersion:      &av,
		AuthVersionCheck: AuthVersionCheck{HasAuthVersion: true, AuthVersion: 1},
	}

	secret := "stage16-admin-secret-for-aead"
	rawAPIKey := "tvly-supersecret-live-key-987654"
	encKey, err := EncryptModelAPIKey(secret, rawAPIKey)
	if err != nil {
		t.Fatalf("EncryptModelAPIKey: %v", err)
	}
	masked := MaskModelAPIKey(rawAPIKey)

	wsCols := []string{
		"id", "provider_uid", "name", "provider_type", "base_url",
		"api_key_encrypted", "api_key_masked", "is_default", "is_enabled", "extra_config_json",
		"last_test_status", "last_test_latency_ms", "last_tested_at",
		"created_by", "updated_by", "created_at", "updated_at",
	}

	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "from ops_protocol_state", cols: []string{"switchover_state", "write_freeze"}, rows: [][]driver.Value{{"active", false}}},
			{matchSQL: "from admin_users", cols: []string{"is_active", "auth_version"}, rows: [][]driver.Value{{true, int64(1)}}},
			{matchSQL: "from admin_web_search_providers order by id asc for update", cols: []string{"id"}, rows: [][]driver.Value{}},
			{matchSQL: "update admin_web_search_providers set is_default = false"},
			{
				matchSQL: "insert into admin_web_search_providers",
				cols:     wsCols,
				rows: [][]driver.Value{{
					int64(1), "ws-tavily-1", "Tavily Prod", "tavily", "https://api.tavily.com/search",
					encKey, masked, true, true, `{}`,
					nil, nil, nil,
					11, 11, now, now,
				}},
			},
			{matchSQL: "insert into admin_logs"},
			{matchSQL: "insert into audit_event_ledger"},
			// Probe target read & decrypt
			{
				matchSQL: "from admin_web_search_providers",
				cols:     wsCols,
				rows: [][]driver.Value{{
					int64(1), "ws-tavily-1", "Tavily Prod", "tavily", "https://api.tavily.com/search",
					encKey, masked, true, true, `{}`,
					nil, nil, nil,
					11, 11, now, now,
				}},
			},
		},
	}

	client := &Client{db: sql.OpenDB(mrConnector{s: script}), opsWriteFreezeCheckEnabled: true, adminSecretKey: secret}
	created, err := client.CreateWebSearchProviderWithAudit(context.Background(), WebSearchCreateRequest{
		ProviderUID:  "ws-tavily-1",
		Name:         "Tavily Prod",
		ProviderType: "tavily",
		BaseURL:      "https://api.tavily.com/search",
		APIKey:       rawAPIKey,
		IsDefault:    true,
	}, meta)
	if err != nil {
		t.Fatalf("CreateWebSearchProviderWithAudit: %v", err)
	}
	if !created.HasAPIKey || strings.Contains(created.APIKeyMasked, "supersecret") {
		t.Fatalf("API key leaked or HasAPIKey false: %+v", created)
	}

	target, err := client.GetWebSearchProbeTarget(context.Background(), "ws-tavily-1")
	if err != nil {
		t.Fatalf("GetWebSearchProbeTarget: %v", err)
	}
	if target.PlainAPIKey != rawAPIKey {
		t.Fatalf("decrypted key mismatch")
	}
}
