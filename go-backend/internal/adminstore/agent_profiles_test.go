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

func TestAgentProfileValidationAndBuiltinProtection(t *testing.T) {
	if _, _, err := ValidateAgentEnabledTools([]string{"search_kb", "bad_tool"}); err == nil {
		t.Fatal("expected unsupported tool error")
	}
	tools, encoded, err := ValidateAgentEnabledTools([]string{"search_kb", "search_kb", "think"})
	if err != nil {
		t.Fatalf("unexpected tool validation err: %v", err)
	}
	if len(tools) != 2 || !strings.Contains(encoded, "think") {
		t.Fatalf("unexpected tools dedup: %v %s", tools, encoded)
	}
	if _, err := NormalizeAgentMode("bad_mode"); err == nil {
		t.Fatal("expected mode validation error")
	}

	now := time.Now().UTC()
	actorID := 10
	av := int64(1)
	subject := "admin"
	meta := ModelAuditContext{
		ActorID:          &actorID,
		Subject:          &subject,
		AuthVersion:      &av,
		AuthVersionCheck: AuthVersionCheck{HasAuthVersion: true, AuthVersion: 1},
	}

	// 1. Delete builtin agent -> ErrBuiltinAgentProtected after admin_users -> agent_profiles FOR UPDATE
	scriptDelBuiltin := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "from ops_protocol_state", cols: []string{"switchover_state", "write_freeze"}, rows: [][]driver.Value{{"active", false}}},
			{matchSQL: "from admin_users", cols: []string{"is_active", "auth_version"}, rows: [][]driver.Value{{true, int64(1)}}},
			{matchSQL: "from agent_profiles", cols: []string{"id", "is_builtin"}, rows: [][]driver.Value{{int64(1), true}}},
		},
	}
	cDel := &Client{db: sql.OpenDB(mrConnector{s: scriptDelBuiltin}), opsWriteFreezeCheckEnabled: true, adminSecretKey: "secret-key"}
	if err := cDel.DeleteAgentProfileWithAudit(context.Background(), "builtin-smart-react", meta); !errors.Is(err, ErrBuiltinAgentProtected) {
		t.Fatalf("expected ErrBuiltinAgentProtected, got %v", err)
	}

	// 2. Create custom agent -> redacted prompt in admin_logs & audit_event_ledger (zero raw secret)
	agentCols := []string{
		"id", "agent_uid", "name", "description", "mode", "is_builtin", "is_enabled",
		"model_uid", "system_prompt", "prompt_template", "max_iterations", "temperature",
		"enabled_tools_json", "kb_scope_ids_json", "extra_config_json",
		"created_by", "updated_by", "created_at", "updated_at",
	}
	scriptCreate := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{matchSQL: "from ops_protocol_state", cols: []string{"switchover_state", "write_freeze"}, rows: [][]driver.Value{{"active", false}}},
			{matchSQL: "from admin_users", cols: []string{"is_active", "auth_version"}, rows: [][]driver.Value{{true, int64(1)}}},
			{
				matchSQL: "insert into agent_profiles",
				cols:     agentCols,
				rows: [][]driver.Value{{
					int64(99), "custom-agent-1", "Custom Agent", "desc", "react", false, true,
					nil, "secret-system-prompt-body", "{{question}}", int64(6), 0.2,
					`["search_kb","think"]`, `[]`, `{}`,
					10, 10, now, now,
				}},
			},
			{matchSQL: "insert into admin_logs"},
			{matchSQL: "insert into audit_event_ledger"},
		},
	}
	cCreate := &Client{db: sql.OpenDB(mrConnector{s: scriptCreate}), opsWriteFreezeCheckEnabled: true, adminSecretKey: "secret-key"}
	maxIter := 6
	temp := 0.2
	created, err := cCreate.CreateAgentProfileWithAudit(context.Background(), AgentProfileCreateRequest{
		AgentUID:       "custom-agent-1",
		Name:           "Custom Agent",
		Description:    "desc",
		Mode:           "react",
		SystemPrompt:   "secret-system-prompt-body",
		PromptTemplate: "{{question}}",
		MaxIterations:  &maxIter,
		Temperature:    &temp,
		EnabledTools:   []string{"search_kb", "think"},
	}, meta)
	if err != nil {
		t.Fatalf("CreateAgentProfileWithAudit failed: %v", err)
	}
	if created.AgentUID != "custom-agent-1" || created.IsBuiltin {
		t.Fatalf("unexpected created agent: %+v", created)
	}
}
