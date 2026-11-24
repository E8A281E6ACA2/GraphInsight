package adminstore

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMCPRegistryCryptoApprovalAndStoreTx(t *testing.T) {
	if _, err := NormalizeMCPTransport("ftp"); err == nil {
		t.Fatal("expected unsupported transport error")
	}
	if _, err := NormalizeMCPPermissionMode("root_shell"); err == nil {
		t.Fatal("expected unsupported permission_mode error")
	}

	secret := "stage17-admin-secret-32bytes-key"
	digest, err := ComputeMCPArgsSHA256(map[string]interface{}{"b": 2, "a": "x&y"})
	if err != nil || len(digest) != 64 {
		t.Fatalf("ComputeMCPArgsSHA256 failed: %s %v", digest, err)
	}
	tok, exp, err := IssueMCPApprovalToken(secret, 42, "srv-1", "write_doc", digest, 120)
	if err != nil || exp <= time.Now().UTC().Unix() {
		t.Fatalf("IssueMCPApprovalToken failed: %v", err)
	}
	if !strings.HasPrefix(tok, "mcpapp.v1.") {
		t.Fatalf("unexpected token prefix: %s", tok)
	}
	parts := strings.Split(strings.TrimPrefix(tok, "mcpapp.v1."), ".")
	if len(parts) != 2 {
		t.Fatalf("malformed token parts: %s", tok)
	}
	keySum := sha256.Sum256([]byte(mcpApprovalKDFPrefix + secret))
	mac := hmac.New(sha256.New, keySum[:])
	_, _ = mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if parts[1] != expectedSig {
		t.Fatalf("HMAC mismatch: got=%s want=%s", parts[1], expectedSig)
	}

	// stdio disabled fail-closed
	actorID := 10
	av := int64(1)
	subj := "ops"
	meta := ModelAuditContext{
		ActorID:          &actorID,
		Subject:          &subj,
		AuthVersion:      &av,
		AuthVersionCheck: AuthVersionCheck{Enforce: true, HasUID: true, UID: 10, HasAuthVersion: true, AuthVersion: 1},
	}

	cDisabled := &Client{
		db:                         sql.OpenDB(mrConnector{s: &modelRegistryOfflineScript{}}),
		adminSecretKey:             secret,
		opsWriteFreezeCheckEnabled: false,
	}
	if _, err := cDisabled.CreateMCPServerWithAudit(context.Background(), MCPServerCreateRequest{
		ServerUID: "mcp-stdio",
		Name:      "Stdio",
		Transport: "stdio",
		Command:   []string{"npx", "mcp-server"},
	}, meta, false); !errors.Is(err, ErrMCPStdioDisabled) {
		t.Fatalf("expected ErrMCPStdioDisabled, got %v", err)
	}

	now := time.Now().UTC()
	srvCols := []string{
		"id", "server_uid", "name", "description", "transport", "endpoint_url", "command_json",
		"auth_headers_encrypted", "auth_headers_masked_json", "has_auth_headers", "is_enabled",
		"timeout_seconds", "allow_private_hosts", "last_sync_status", "last_sync_error", "last_synced_at",
		"created_by", "updated_by", "created_at", "updated_at",
	}
	encHdr, _ := EncryptModelAPIKey(secret, `{"Authorization":"Bearer mcp-live-key-8899"}`)
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "from ops_protocol_state", cols: []string{"switchover_state", "write_freeze"}, rows: [][]driver.Value{{"active", false}}},
			{matchSQL: "from admin_users", cols: []string{"is_active", "auth_version"}, rows: [][]driver.Value{{true, int64(1)}}},
			{
				matchSQL: "insert into mcp_servers",
				cols:     srvCols,
				rows: [][]driver.Value{{
					int64(1), "srv-docs", "Docs MCP", "", "streamable_http", "https://93.184.216.34/mcp", `[]`,
					encHdr, `{"Authorization":"Bear****8899"}`, true, true,
					int64(15), false, nil, nil, nil,
					int64(10), int64(10), now, now,
				}},
			},
			{matchSQL: "insert into admin_logs"},
			{matchSQL: "insert into audit_event_ledger"},
		},
	}
	cCreate := &Client{
		db:                         sql.OpenDB(mrConnector{s: script}),
		adminSecretKey:             secret,
		opsWriteFreezeCheckEnabled: true,
	}
	created, err := cCreate.CreateMCPServerWithAudit(context.Background(), MCPServerCreateRequest{
		ServerUID:   "srv-docs",
		Name:        "Docs MCP",
		Transport:   "streamable_http",
		EndpointURL: "https://93.184.216.34/mcp",
		AuthHeaders: map[string]string{"Authorization": "Bearer mcp-live-key-8899"},
	}, meta, false)
	if err != nil {
		t.Fatalf("CreateMCPServerWithAudit: %v", err)
	}
	if !created.HasAuthHeaders || strings.Contains(created.AuthHeadersMasked["Authorization"], "mcp-live-key-8899") {
		t.Fatalf("header masking failed: %+v", created)
	}
}
