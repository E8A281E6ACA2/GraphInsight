package adminstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"graphinsight/go-backend/internal/config"
)

func TestAuditRedactorDeterministicAndSafe(t *testing.T) {
	const tokenCanary = "TOKEN_CANARY_9f8a7b6c5d4e3f2a"
	const promptCanary = "PROMPT_CANARY_secret_medical_question_42"

	r := NewAuditRedactor()
	r.RegisterSecret(tokenCanary)

	req := AuditEventRequest{
		Action:     "qa_ask",
		Resource:   "kb_scope",
		ResourceID: optionalAuditString("kb-prod-key_1234567890"),
		TraceID:    optionalAuditString("trace-api-v2-abc123456789"),
		Details: map[string]interface{}{
			"question":            promptCanary,
			"answer_preview":      "Answer referencing " + tokenCanary,
			"prompt_tokens":       128,
			"total_tokens":        256,
			"max_tokens":          1024,
			"authorization":       "Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJhZG1pbiJ9.sig123456789",
			"provider_api_key":    "sk-live-abcdef1234567890",
			"postgres_uri":        "postgres://graphuser:superpass@127.0.0.1:5432/graphdb",
			"note_with_key_token": "upstream said Bearer abc.def.ghi and " + tokenCanary,
		},
	}
	r.RedactAuditRequest(&req)

	rawBytes, err := json.Marshal(req.Details)
	if err != nil {
		t.Fatalf("marshal details: %v", err)
	}
	encoded := string(rawBytes)
	if strings.Contains(encoded, tokenCanary) || strings.Contains(encoded, promptCanary) {
		t.Fatalf("canary leaked into redacted details: %s", encoded)
	}
	if strings.Contains(encoded, "superpass") || strings.Contains(encoded, "sk-live-abcdef1234567890") {
		t.Fatalf("secret leaked into redacted details: %s", encoded)
	}
	if req.ResourceID == nil || *req.ResourceID != "kb-prod-key_1234567890" {
		t.Fatalf("structural resource_id corrupted: %v", req.ResourceID)
	}
	if req.TraceID == nil || *req.TraceID != "trace-api-v2-abc123456789" {
		t.Fatalf("structural trace_id corrupted: %v", req.TraceID)
	}
	if got := req.Details["prompt_tokens"]; got != 128 {
		t.Fatalf("expected prompt_tokens=128 untouched, got %v", got)
	}
	qVal, _ := req.Details["question"].(string)
	if !strings.HasPrefix(qVal, "[REDACTED_TEXT len=") {
		t.Fatalf("expected hashed placeholder for prompt body, got %q", qVal)
	}
	if req.Details["provider_api_key"] != redactedTokenValue {
		t.Fatalf("expected provider_api_key redacted, got %v", req.Details["provider_api_key"])
	}

	bReq := BusinessAuditRequest{
		Action:       "login",
		ErrorMessage: optionalAuditString("bad bearer Bearer xyz12345678 and " + tokenCanary),
		Details: map[string]interface{}{
			"prompt":   promptCanary,
			"password": "my-secret-password",
		},
	}
	r.RedactBusinessAuditRequest(&bReq)
	if bReq.ErrorMessage == nil || strings.Contains(*bReq.ErrorMessage, tokenCanary) {
		t.Fatalf("canary leaked in business audit error_message: %v", bReq.ErrorMessage)
	}
	bRaw, _ := json.Marshal(bReq.Details)
	if strings.Contains(string(bRaw), promptCanary) || strings.Contains(string(bRaw), "my-secret-password") {
		t.Fatalf("canary or password leaked in business audit details: %s", string(bRaw))
	}
}

func TestStandaloneRejectionSinkSpillBoundsAndDurabilityGap(t *testing.T) {
	tmpDir := t.TempDir()
	spillPath := filepath.Join(tmpDir, "rejections.jsonl")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	sink := NewStandaloneRejectionSink(config.Config{
		AdminSecretKey:                "TOKEN_CANARY_secret_key_for_unit_test",
		AuditRejectionSpillPath:       spillPath,
		AuditRejectionSpillMaxBytes:   16384,
		AuditRejectionSpillMaxLineBytes: 1024,
	}, logger)

	var alertMu sync.Mutex
	var alerts []AuditDurabilityAlert
	sink.SetAlertHook(func(a AuditDurabilityAlert) {
		alertMu.Lock()
		defer alertMu.Unlock()
		alerts = append(alerts, a)
	})

	// Concurrent spill writes coordinated by sidecar .lock
	const workers = 12
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		i := i
		go func() {
			defer wg.Done()
			tid := fmt.Sprintf("trace-worker-%02d", i)
			res := sink.RecordRejectionAudit(context.Background(), AuditEventRequest{
				EventID:   fmt.Sprintf("rej-conc-%02d", i),
				TraceID:   &tid,
				Action:    "authz_rejected",
				Resource:  "http_route",
				Outcome:   "rejected",
				ErrorCode: optionalAuditString("UNAUTHORIZED"),
				Details: map[string]interface{}{
					"question": "PROMPT_CANARY_worker_secret",
					"secret":   "TOKEN_CANARY_secret_key_for_unit_test",
					"worker":   i,
				},
			})
			if res.State != "buffered_spill" {
				t.Errorf("worker %d expected buffered_spill, got %s (err=%v)", i, res.State, res.Err)
			}
		}()
	}
	wg.Wait()

	if _, err := os.Stat(spillPath + ".lock"); err != nil {
		t.Fatalf("expected sidecar lock file %s.lock: %v", spillPath, err)
	}
	snap := sink.Snapshot()
	if snap.SpillBufferedCount != workers || snap.SpillPendingLines != workers {
		t.Fatalf("expected %d buffered/pending lines, got %+v", workers, snap)
	}
	rawSpill, err := os.ReadFile(spillPath)
	if err != nil {
		t.Fatalf("read spill file: %v", err)
	}
	if strings.Contains(string(rawSpill), "TOKEN_CANARY") || strings.Contains(string(rawSpill), "PROMPT_CANARY") {
		t.Fatalf("canary leaked to spill file: %s", string(rawSpill))
	}

	// Exceed single line cap -> AUDIT_DURABILITY_GAP
	oversized := sink.RecordRejectionAudit(context.Background(), AuditEventRequest{
		EventID:   "rej-oversized",
		Action:    "authz_rejected",
		Resource:  "http_route",
		Outcome:   "rejected",
		ErrorCode: optionalAuditString("FORBIDDEN"),
		Details:   map[string]interface{}{"blob": strings.Repeat("x", 1500)},
	})
	if oversized.State != "AUDIT_DURABILITY_GAP" || !oversized.GapAlertEmitted {
		t.Fatalf("expected AUDIT_DURABILITY_GAP on oversized line, got %+v", oversized)
	}

	// Exceed total file capacity -> AUDIT_DURABILITY_GAP
	capSink := NewStandaloneRejectionSink(config.Config{
		AuditRejectionSpillPath:       filepath.Join(tmpDir, "cap.jsonl"),
		AuditRejectionSpillMaxBytes:   350,
		AuditRejectionSpillMaxLineBytes: 1024,
	}, logger)
	if r1 := capSink.RecordRejectionAudit(context.Background(), AuditEventRequest{
		EventID: "rej-cap-1", Action: "authz_rejected", Resource: "http_route", Outcome: "rejected",
	}); r1.State != "buffered_spill" {
		t.Fatalf("expected first line buffered_spill, got %+v", r1)
	}
	if r2 := capSink.RecordRejectionAudit(context.Background(), AuditEventRequest{
		EventID: "rej-cap-2", Action: "authz_rejected", Resource: "http_route", Outcome: "rejected",
	}); r2.State != "AUDIT_DURABILITY_GAP" || !r2.GapAlertEmitted {
		t.Fatalf("expected AUDIT_DURABILITY_GAP when total spill capacity exceeded, got %+v", r2)
	}

	// Fault hook on spill -> AUDIT_DURABILITY_GAP
	sink.SetFaultHook(func(_ context.Context, stage string) error {
		if stage == "spill" {
			return errors.New("injected disk EIO with TOKEN_CANARY_secret_key_for_unit_test")
		}
		return nil
	})
	faulted := sink.RecordRejectionAudit(context.Background(), AuditEventRequest{
		EventID:  "rej-faulted",
		Action:   "authz_rejected",
		Resource: "http_route",
		Outcome:  "rejected",
	})
	if faulted.State != "AUDIT_DURABILITY_GAP" || !faulted.GapAlertEmitted {
		t.Fatalf("expected AUDIT_DURABILITY_GAP on spill fault, got %+v", faulted)
	}

	alertMu.Lock()
	defer alertMu.Unlock()
	if len(alerts) != 2 {
		t.Fatalf("expected 2 durability gap alerts, got %d", len(alerts))
	}
	for _, a := range alerts {
		if strings.Contains(a.Reason, "TOKEN_CANARY") {
			t.Fatalf("alert reason leaked secret canary: %s", a.Reason)
		}
	}

	if got := normalizeSpillMaxBytes(0); got != defaultAuditSpillMaxBytes {
		t.Fatalf("expected default 4MiB max bytes, got %d", got)
	}
	if got := normalizeSpillMaxLineBytes(-1); got != defaultAuditSpillMaxLineBytes {
		t.Fatalf("expected default 64KiB max line bytes, got %d", got)
	}
}

func TestAuditReadScopesExplicitFilterPartitioning(t *testing.T) {
	kbOnly := AuditReadScopes{
		KBs: []ScopeKBTuple{{TenantID: "t1", ProjectID: "p1", KBID: "kb1"}},
	}
	if kbOnly.AllowsExplicitFilter("t1", "") {
		t.Fatalf("kb-only caller must not pass tenant filter without effKB")
	}
	if kbOnly.AllowsExplicitFilter("t1", "p1") {
		t.Fatalf("kb-only caller must not pass project filter without effKB")
	}
	if !kbOnly.AllowsExplicitFilter("", "") {
		t.Fatalf("kb-only caller should pass unfiltered Case B and be restricted by SQL WHERE")
	}

	projOnly := AuditReadScopes{
		Projects: []TenantProjectPair{{TenantID: "t1", ProjectID: "p1"}},
	}
	if projOnly.AllowsExplicitFilter("t1", "") {
		t.Fatalf("project-only caller must not read whole tenant")
	}
	if !projOnly.AllowsExplicitFilter("t1", "p1") {
		t.Fatalf("project-only caller should read its authorized project")
	}
	if projOnly.AllowsExplicitFilter("t1", "p2") {
		t.Fatalf("project-only caller must not read another project")
	}

	tenantScope := AuditReadScopes{
		Tenants: map[string]struct{}{"t1": {}},
	}
	if !tenantScope.AllowsExplicitFilter("t1", "p-any") {
		t.Fatalf("tenant caller should filter within authorized tenant")
	}
	if tenantScope.AllowsExplicitFilter("t2", "") {
		t.Fatalf("tenant caller must not read another tenant")
	}
}
