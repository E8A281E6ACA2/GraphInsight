package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/authz"
)

func TestGenerateScopedAPIKeySecretAndAuditRedaction(t *testing.T) {
	plaintext, prefix, hash, err := GenerateScopedAPIKeySecret()
	if err != nil {
		t.Fatalf("GenerateScopedAPIKeySecret failed: %v", err)
	}
	if !strings.HasPrefix(plaintext, "gi_live_") || len(plaintext) != 40 {
		t.Fatalf("unexpected plaintext token format: %q len=%d", plaintext, len(plaintext))
	}
	if prefix != plaintext[:16] || len(prefix) != 16 {
		t.Fatalf("unexpected prefix: got=%q want=%q", prefix, plaintext[:16])
	}
	if len(hash) != 64 || hash != HashAPIKeyToken(plaintext) {
		t.Fatalf("unexpected sha256 hash: %q", hash)
	}
	if strings.Contains(hash, plaintext) {
		t.Fatal("hash must never contain plaintext")
	}

	redactor := (&Client{}).NewRequestRedactor(plaintext)
	scrubbed := redactor.RedactText("Authorization: Bearer "+plaintext+" failed for key="+plaintext, false)
	if strings.Contains(scrubbed, plaintext) || strings.Contains(scrubbed, "gi_live_") {
		t.Fatalf("expected plaintext gi_live_ secret scrubbed, got %q", scrubbed)
	}
	details := redactor.RedactDetails(map[string]interface{}{
		"api_key": plaintext,
		"message": "call with " + plaintext,
	})
	if details["api_key"] != "[REDACTED]" {
		t.Fatalf("expected api_key redacted, got %#v", details["api_key"])
	}
	if msg, _ := details["message"].(string); strings.Contains(msg, plaintext) || strings.Contains(msg, "gi_live_") {
		t.Fatalf("expected message scrubbed, got %q", msg)
	}
}

func TestScopedAPIKeyLifecycleAndAuthFailClosed(t *testing.T) {
	now := time.Now().UTC()
	keyCols := []string{
		"id", "key_uid", "name", "description", "key_prefix", "owner_user_id", "owner_subject",
		"auth_version", "kb_ids_json", "agent_uid", "permissions_json", "rate_limit_rpm",
		"expires_at", "revoked_at", "revoked_by", "last_used_at", "total_requests",
		"created_by", "created_at", "updated_at",
	}

	// 1. Validation failures fail closed before DB hit
	cVal := &Client{db: sql.OpenDB(mrConnector{s: &modelRegistryOfflineScript{}})}
	if _, _, err := cVal.CreateScopedAPIKey(context.Background(), CreateScopedAPIKeyInput{
		Name:        "empty-kb",
		OwnerUserID: 1,
	}); err == nil {
		t.Fatal("expected error for empty kb_ids")
	}
	if _, _, err := cVal.CreateScopedAPIKey(context.Background(), CreateScopedAPIKeyInput{
		Name:         "bad-rpm",
		OwnerUserID:  1,
		KBIDs:        []string{"kb-1"},
		RateLimitRPM: 9999,
	}); err == nil {
		t.Fatal("expected error for rate_limit_rpm > 6000")
	}
	if _, _, err := cVal.CreateScopedAPIKey(context.Background(), CreateScopedAPIKeyInput{
		Name:        "bad-perm",
		OwnerUserID: 1,
		KBIDs:       []string{"kb-1"},
		Permissions: []string{"rbac:admin"},
	}); err == nil {
		t.Fatal("expected error for privileged permission")
	}

	// 2. Create -> List -> Revoke -> RecordUsage
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "insert into api_keys",
				cols:     keyCols,
				rows: [][]driver.Value{{
					int64(1), "ak-1001", "Partner QA Key", "read-only partner", "gi_live_12345678",
					int64(7), "partner-svc", int64(2), `["kb-alpha","kb-beta"]`, nil,
					`["qa:ask","graph:read"]`, int64(120), nil, nil, nil, nil, int64(0),
					int64(7), now, now,
				}},
			},
			{
				matchSQL: "from api_keys order by id desc",
				cols:     keyCols,
				rows: [][]driver.Value{{
					int64(1), "ak-1001", "Partner QA Key", "read-only partner", "gi_live_12345678",
					int64(7), "partner-svc", int64(2), `["kb-alpha","kb-beta"]`, nil,
					`["qa:ask","graph:read"]`, int64(120), nil, nil, nil, nil, int64(0),
					int64(7), now, now,
				}},
			},
			{
				matchSQL: "set last_used_at",
			},
			{
				matchSQL: "set revoked_at",
				cols:     keyCols,
				rows: [][]driver.Value{{
					int64(1), "ak-1001", "Partner QA Key", "read-only partner", "gi_live_12345678",
					int64(7), "partner-svc", int64(2), `["kb-alpha","kb-beta"]`, nil,
					`["qa:ask","graph:read"]`, int64(120), nil, now, int64(7), now, int64(1),
					int64(7), now, now,
				}},
			},
		},
	}
	c := &Client{db: sql.OpenDB(mrConnector{s: script})}
	created, plaintext, err := c.CreateScopedAPIKey(context.Background(), CreateScopedAPIKeyInput{
		KeyUID:       "ak-1001",
		Name:         "Partner QA Key",
		Description:  "read-only partner",
		OwnerUserID:  7,
		OwnerSubject: "partner-svc",
		AuthVersion:  2,
		KBIDs:        []string{"kb-alpha", "kb-beta", "kb-alpha"},
		Permissions:  []string{"qa:ask", "graph:read"},
		RateLimitRPM: 120,
	})
	if err != nil {
		t.Fatalf("CreateScopedAPIKey failed: %v", err)
	}
	if !strings.HasPrefix(plaintext, "gi_live_") || created.KeyUID != "ak-1001" {
		t.Fatalf("unexpected create output: %+v token=%q", created, plaintext)
	}
	items, err := c.ListScopedAPIKeys(context.Background())
	if err != nil || len(items) != 1 || items[0].KeyPrefix != "gi_live_12345678" {
		t.Fatalf("ListScopedAPIKeys failed: err=%v items=%+v", err, items)
	}
	if err := c.RecordAPIKeyUsage(context.Background(), "ak-1001"); err != nil {
		t.Fatalf("RecordAPIKeyUsage failed: %v", err)
	}
	actor := 7
	revoked, err := c.RevokeScopedAPIKey(context.Background(), "ak-1001", &actor)
	if err != nil || revoked.RevokedAt == nil {
		t.Fatalf("RevokeScopedAPIKey failed: err=%v rec=%+v", err, revoked)
	}

	// 3. AuthenticateAPIKey fail-closed cases
	authCols := []string{
		"key_uid", "name", "owner_user_id", "owner_subject", "auth_version",
		"kb_ids_json", "agent_uid", "permissions_json", "rate_limit_rpm",
		"expires_at", "revoked_at", "username", "email", "is_active", "auth_version",
	}
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	authScript := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			// valid
			{
				matchSQL: "left join admin_users",
				cols:     authCols,
				rows: [][]driver.Value{{
					"ak-1", "k1", int64(7), "partner", int64(3), `["kb-1"]`, nil, `["qa:ask"]`, int64(60),
					future, nil, "partner", "partner@example.com", true, int64(3),
				}},
			},
			// revoked
			{
				matchSQL: "left join admin_users",
				cols:     authCols,
				rows: [][]driver.Value{{
					"ak-2", "k2", int64(7), "partner", int64(3), `["kb-1"]`, nil, `["qa:ask"]`, int64(60),
					future, now, "partner", "partner@example.com", true, int64(3),
				}},
			},
			// expired
			{
				matchSQL: "left join admin_users",
				cols:     authCols,
				rows: [][]driver.Value{{
					"ak-3", "k3", int64(7), "partner", int64(3), `["kb-1"]`, nil, `["qa:ask"]`, int64(60),
					past, nil, "partner", "partner@example.com", true, int64(3),
				}},
			},
			// owner auth_version mismatch
			{
				matchSQL: "left join admin_users",
				cols:     authCols,
				rows: [][]driver.Value{{
					"ak-4", "k4", int64(7), "partner", int64(3), `["kb-1"]`, nil, `["qa:ask"]`, int64(60),
					future, nil, "partner", "partner@example.com", true, int64(4),
				}},
			},
			// missing row -> sql.ErrNoRows -> ErrInvalidAPIKey
			{
				matchSQL: "left join admin_users",
				cols:     authCols,
				rows:     [][]driver.Value{},
			},
		},
	}
	cAuth := &Client{db: sql.OpenDB(mrConnector{s: authScript})}
	if _, err := cAuth.AuthenticateAPIKey(context.Background(), "not_a_live_key"); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("expected ErrInvalidAPIKey on bad prefix, got %v", err)
	}
	validRes, err := cAuth.AuthenticateAPIKey(context.Background(), "gi_live_11112222333344445555666677778888")
	if err != nil || validRes.KeyUID != "ak-1" || validRes.OwnerEmail != "partner@example.com" {
		t.Fatalf("expected valid auth, got res=%+v err=%v", validRes, err)
	}
	if _, err := cAuth.AuthenticateAPIKey(context.Background(), "gi_live_11112222333344445555666677778888"); !errors.Is(err, ErrAPIKeyRevoked) {
		t.Fatalf("expected ErrAPIKeyRevoked, got %v", err)
	}
	if _, err := cAuth.AuthenticateAPIKey(context.Background(), "gi_live_11112222333344445555666677778888"); !errors.Is(err, ErrAPIKeyExpired) {
		t.Fatalf("expected ErrAPIKeyExpired, got %v", err)
	}
	if _, err := cAuth.AuthenticateAPIKey(context.Background(), "gi_live_11112222333344445555666677778888"); !errors.Is(err, authz.ErrTokenRevoked) {
		t.Fatalf("expected authz.ErrTokenRevoked on owner auth_version mismatch, got %v", err)
	}
	if _, err := cAuth.AuthenticateAPIKey(context.Background(), "gi_live_11112222333344445555666677778888"); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("expected ErrInvalidAPIKey on empty result, got %v", err)
	}
}

func TestEmbedWidgetConfigStoreCRUD(t *testing.T) {
	now := time.Now().UTC()
	cols := []string{
		"id", "widget_uid", "name", "slug", "api_key_uid", "kb_id", "agent_uid", "title",
		"welcome_message", "theme_mode", "primary_color", "allowed_origins_json", "is_enabled",
		"deleted_at", "created_by", "updated_by", "created_at", "updated_at",
	}
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "insert into embed_widget_configs",
				cols:     cols,
				rows: [][]driver.Value{{
					int64(1), "ew-1", "Portal Assistant", "portal-assistant", "ak-1001", "kb-alpha", nil,
					"GraphInsight Helper", "Welcome!", "light", "#0F5132", `["https://portal.example.com"]`,
					true, nil, int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "from embed_widget_configs where deleted_at is null order by id desc",
				cols:     cols,
				rows: [][]driver.Value{{
					int64(1), "ew-1", "Portal Assistant", "portal-assistant", "ak-1001", "kb-alpha", nil,
					"GraphInsight Helper", "Welcome!", "light", "#0F5132", `["https://portal.example.com"]`,
					true, nil, int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "from embed_widget_configs where widget_uid = $1",
				cols:     cols,
				rows: [][]driver.Value{{
					int64(1), "ew-1", "Portal Assistant", "portal-assistant", "ak-1001", "kb-alpha", nil,
					"GraphInsight Helper", "Welcome!", "light", "#0F5132", `["https://portal.example.com"]`,
					true, nil, int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "set name =",
				cols:     cols,
				rows: [][]driver.Value{{
					int64(1), "ew-1", "Portal Assistant", "portal-assistant", "ak-1001", "kb-alpha", nil,
					"Updated Title", "Welcome!", "dark", "#1B7F79", `["https://docs.example.com"]`,
					true, nil, int64(1), int64(2), now, now,
				}},
			},
			{
				matchSQL: "set deleted_at =",
			},
		},
	}
	c := &Client{db: sql.OpenDB(mrConnector{s: script})}
	created, err := c.CreateEmbedWidgetConfig(context.Background(), EmbedWidgetCreateInput{
		WidgetUID:      "ew-1",
		Name:           "Portal Assistant",
		Slug:           "portal-assistant",
		APIKeyUID:      "ak-1001",
		KBID:           "kb-alpha",
		Title:          "GraphInsight Helper",
		WelcomeMessage: "Welcome!",
		ThemeMode:      "light",
		PrimaryColor:   "#0F5132",
		AllowedOrigins: []string{"https://portal.example.com"},
	})
	if err != nil || created.WidgetUID != "ew-1" {
		t.Fatalf("CreateEmbedWidgetConfig failed: err=%v rec=%+v", err, created)
	}
	list, err := c.ListEmbedWidgetConfigs(context.Background())
	if err != nil || len(list) != 1 {
		t.Fatalf("ListEmbedWidgetConfigs failed: err=%v len=%d", err, len(list))
	}
	newTitle := "Updated Title"
	newTheme := "dark"
	newColor := "#1B7F79"
	updBy := 2
	updated, err := c.UpdateEmbedWidgetConfig(context.Background(), "ew-1", EmbedWidgetUpdateInput{
		Title:             &newTitle,
		ThemeMode:         &newTheme,
		PrimaryColor:      &newColor,
		AllowedOrigins:    []string{"https://docs.example.com"},
		HasAllowedOrigins: true,
		UpdatedBy:         &updBy,
	})
	if err != nil || updated.ThemeMode != "dark" || len(updated.AllowedOrigins) != 1 {
		t.Fatalf("UpdateEmbedWidgetConfig failed: err=%v rec=%+v", err, updated)
	}
	if err := c.SoftDeleteEmbedWidgetConfig(context.Background(), "ew-1", &updBy); err != nil {
		t.Fatalf("SoftDeleteEmbedWidgetConfig failed: %v", err)
	}
}
