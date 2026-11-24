package adminstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func wikiPageCols() []string {
	return []string{
		"id", "page_uid", "kb_id", "slug", "title", "summary", "content_md", "parent_page_uid",
		"source_doc_ids_json", "source_epochs_json", "graph_entities_json", "citations_json",
		"read_snapshot_id", "version", "is_stale", "stale_reason", "created_by", "updated_by",
		"created_at", "updated_at",
	}
}

func artifactCols() []string {
	return []string{
		"id", "artifact_uid", "kb_id", "session_uid", "title", "artifact_type", "mime_type",
		"content_text", "metadata_json", "version", "owner_user_id", "created_at", "updated_at",
	}
}

func automationRunCols() []string {
	return []string{
		"id", "run_uid", "automation_uid", "kb_id", "status", "fencing_epoch", "read_snapshot_id",
		"trigger_source", "action_payload_json", "output_artifact_uid", "output_summary",
		"error_message", "approved_by", "approved_at", "started_at", "finished_at", "created_at",
	}
}

type paramCaptureConnector struct {
	s      *modelRegistryOfflineScript
	params *[][]driver.NamedValue
}

func (c paramCaptureConnector) Connect(_ context.Context) (driver.Conn, error) {
	return &paramCaptureConn{s: c.s, params: c.params}, nil
}
func (c paramCaptureConnector) Driver() driver.Driver { return nil }

type paramCaptureConn struct {
	s      *modelRegistryOfflineScript
	params *[][]driver.NamedValue
}

func (c *paramCaptureConn) Prepare(_ string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *paramCaptureConn) Close() error                          { return nil }
func (c *paramCaptureConn) Begin() (driver.Tx, error)             { return &mrTx{}, nil }
func (c *paramCaptureConn) BeginTx(_ context.Context, _ driver.TxOptions) (driver.Tx, error) {
	return &mrTx{}, nil
}
func (c *paramCaptureConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.params != nil {
		cp := make([]driver.NamedValue, len(args))
		copy(cp, args)
		*c.params = append(*c.params, cp)
	}
	step, err := c.s.next(query)
	if err != nil {
		return nil, err
	}
	return &mrRows{cols: step.cols, rows: step.rows}, nil
}
func (c *paramCaptureConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.params != nil {
		cp := make([]driver.NamedValue, len(args))
		copy(cp, args)
		*c.params = append(*c.params, cp)
	}
	_, err := c.s.next(query)
	if err != nil {
		return nil, err
	}
	return driver.RowsAffected(1), nil
}

func TestStage21WikiCompileAndDocEpochStaleness(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	var captured [][]driver.NamedValue
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "FROM knowledge_base_documents WHERE kb_id",
				cols:     []string{"doc_id", "delete_epoch", "deleted_at"},
				rows: [][]driver.Value{
					{"doc-active", int64(3), nil},
					{"doc-deleted", int64(2), now},
				},
			},
			{
				matchSQL: "SELECT page_uid FROM wiki_pages",
				cols:     []string{"page_uid"},
				rows:     nil,
			},
			{
				matchSQL: "INSERT INTO wiki_pages",
				cols:     wikiPageCols(),
				rows: [][]driver.Value{{
					int64(1), "wp_abc", "kb-1", "arch-overview", "Architecture Overview", "Summary", "# Body", nil,
					`["doc-active"]`, `{"doc-active":3}`, `["GraphInsight"]`, `[{"doc_id":"doc-active","title":"Active"}]`,
					"snap-1", int64(1), false, nil, int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "FROM wiki_pages WHERE kb_id = $1 AND deleted_at IS NULL",
				cols:     wikiPageCols(),
				rows: [][]driver.Value{{
					int64(1), "wp_abc", "kb-1", "arch-overview", "Architecture Overview", "Summary", "# Body", nil,
					`["doc-active"]`, `{"doc-active":3}`, `["GraphInsight"]`,
					`[{"doc_id":"doc-active","title":"Active"},{"doc_id":"doc-deleted","title":"Ghost"}]`,
					"snap-1", int64(1), false, nil, int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "FROM knowledge_base_documents WHERE kb_id",
				cols:     []string{"doc_id", "delete_epoch", "deleted_at"},
				rows: [][]driver.Value{
					{"doc-active", int64(4), nil},
					{"doc-deleted", int64(2), now},
				},
			},
			{
				matchSQL: "UPDATE wiki_pages SET is_stale = TRUE",
			},
		},
	}

	db := sql.OpenDB(paramCaptureConnector{s: script, params: &captured})
	defer db.Close()
	client := &Client{db: db}

	compiled, err := client.CompileWikiSnapshot(context.Background(), CompileWikiInput{
		KBID:           "kb-1",
		ReadSnapshotID: "snap-1",
		Pages: []CompileWikiPageDraft{{
			Slug:          "arch-overview",
			Title:         "Architecture Overview",
			Summary:       "Summary",
			ContentMD:     "# Body",
			SourceDocIDs:  []string{"doc-active", "doc-deleted"},
			GraphEntities: []string{"GraphInsight"},
			Citations: []WikiCitation{
				{DocID: "doc-active", Title: "Active"},
				{DocID: "doc-deleted", Title: "Ghost"},
			},
		}},
	})
	if err != nil {
		t.Fatalf("CompileWikiSnapshot failed: %v", err)
	}
	if len(compiled) != 1 || len(compiled[0].SourceDocIDs) != 1 || compiled[0].SourceDocIDs[0] != "doc-active" {
		t.Fatalf("unexpected compiled result: %+v", compiled)
	}
	// Verify INSERT args filtered out doc-deleted and persisted doc-active epoch 3
	if len(captured) < 3 || len(captured[2]) < 10 {
		t.Fatalf("expected captured insert params, got %d calls", len(captured))
	}
	insertDocsJSON, _ := captured[2][7].Value.(string)
	insertEpochsJSON, _ := captured[2][8].Value.(string)
	insertCitesJSON, _ := captured[2][10].Value.(string)
	if strings.Contains(insertDocsJSON, "doc-deleted") || strings.Contains(insertCitesJSON, "doc-deleted") {
		t.Fatalf("deleted doc leaked into compiled payload: docs=%s cites=%s", insertDocsJSON, insertCitesJSON)
	}
	if !strings.Contains(insertEpochsJSON, `"doc-active":3`) {
		t.Fatalf("expected doc-active epoch 3, got %s", insertEpochsJSON)
	}

	pages, err := client.ListWikiPages(context.Background(), "kb-1")
	if err != nil {
		t.Fatalf("ListWikiPages failed: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("expected 1 page, got %d", len(pages))
	}
	if !pages[0].IsStale {
		t.Fatalf("expected page to become stale after doc-active delete_epoch 3 -> 4")
	}
	if pages[0].StaleReason == nil || !strings.Contains(*pages[0].StaleReason, "delete_epoch changed (3 -> 4)") {
		t.Fatalf("unexpected stale reason: %v", pages[0].StaleReason)
	}
	if len(pages[0].Citations) != 1 || pages[0].Citations[0].DocID != "doc-active" {
		t.Fatalf("expected tombstoned citation filtered out, got %+v", pages[0].Citations)
	}
}

func TestStage21ArtifactCRUDAndVersionIncrement(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	kb := "kb-1"
	uid := 7
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "INSERT INTO generated_artifacts",
				cols:     artifactCols(),
				rows: [][]driver.Value{{
					int64(10), "art_1", kb, nil, "Diagram v1", "html", "text/html",
					"<h1>v1</h1>", `{"tag":"alpha"}`, int64(1), int64(uid), now, now,
				}},
			},
			{
				matchSQL: "FROM generated_artifacts WHERE artifact_uid",
				cols:     artifactCols(),
				rows: [][]driver.Value{{
					int64(10), "art_1", kb, nil, "Diagram v1", "html", "text/html",
					"<h1>v1</h1>", `{"tag":"alpha"}`, int64(1), int64(uid), now, now,
				}},
			},
			{
				matchSQL: "UPDATE generated_artifacts",
				cols:     artifactCols(),
				rows: [][]driver.Value{{
					int64(10), "art_1", kb, nil, "Diagram v2", "html", "text/html",
					"<h1>v2</h1>", `{"tag":"beta"}`, int64(2), int64(uid), now, now,
				}},
			},
			{
				matchSQL: "UPDATE generated_artifacts SET deleted_at",
			},
		},
	}

	db := sql.OpenDB(mrConnector{s: script})
	defer db.Close()
	client := &Client{db: db}

	created, err := client.CreateArtifact(context.Background(), CreateArtifactInput{
		ArtifactUID:  "art_1",
		KBID:         &kb,
		Title:        "Diagram v1",
		ArtifactType: "html",
		MimeType:     "text/html",
		ContentText:  "<h1>v1</h1>",
		Metadata:     map[string]interface{}{"tag": "alpha"},
		OwnerUserID:  &uid,
	})
	if err != nil {
		t.Fatalf("CreateArtifact failed: %v", err)
	}
	if created.Version != 1 || created.ArtifactUID != "art_1" {
		t.Fatalf("unexpected created artifact: %+v", created)
	}

	newTitle := "Diagram v2"
	newBody := "<h1>v2</h1>"
	updated, err := client.UpdateArtifact(context.Background(), "art_1", UpdateArtifactInput{
		Title:       &newTitle,
		ContentText: &newBody,
		Metadata:    map[string]interface{}{"tag": "beta"},
		HasMetadata: true,
	})
	if err != nil {
		t.Fatalf("UpdateArtifact failed: %v", err)
	}
	if updated.Version != 2 || updated.Title != "Diagram v2" {
		t.Fatalf("expected version 2, got %+v", updated)
	}

	if err := client.SoftDeleteArtifact(context.Background(), "art_1"); err != nil {
		t.Fatalf("SoftDeleteArtifact failed: %v", err)
	}
}

func TestStage21AutomationLeaseFencingAndHITLApproval(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	var captured [][]driver.NamedValue
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "UPDATE ai_automations",
				cols:     []string{"lease_epoch"},
				rows:     [][]driver.Value{{int64(2)}},
			},
			{
				matchSQL: "UPDATE ai_automations",
				cols:     []string{"lease_epoch"},
				rows:     nil,
			},
			{
				matchSQL: "SELECT 1 FROM ai_automations",
				cols:     []string{"?column?"},
				rows:     [][]driver.Value{{int64(1)}},
			},
			{
				matchSQL: "INSERT INTO automation_runs",
				cols:     automationRunCols(),
				rows: [][]driver.Value{{
					int64(5), "run_1", "auto_1", "kb-1", "pending_approval", int64(2), "snap-9",
					"manual", `{"action":"update_wiki"}`, nil, "awaiting review", nil, nil, nil, now, nil, now,
				}},
			},
			{
				matchSQL: "UPDATE automation_runs",
				cols:     automationRunCols(),
				rows: [][]driver.Value{{
					int64(5), "run_1", "auto_1", "kb-1", "approved", int64(2), "snap-9",
					"manual", `{"action":"update_wiki"}`, nil, "awaiting review", nil, int64(99), now, now, now, now,
				}},
			},
			{
				matchSQL: "UPDATE automation_runs",
				cols:     automationRunCols(),
				rows:     nil,
			},
			{
				matchSQL: "SELECT 1 FROM automation_runs",
				cols:     []string{"?column?"},
				rows:     [][]driver.Value{{int64(1)}},
			},
		},
	}

	db := sql.OpenDB(paramCaptureConnector{s: script, params: &captured})
	defer db.Close()
	client := &Client{db: db}

	epoch, err := client.AcquireAutomationLease(context.Background(), "auto_1", "worker-a", 30*time.Second)
	if err != nil || epoch != 2 {
		t.Fatalf("expected lease epoch 2, got epoch=%d err=%v", epoch, err)
	}

	_, err = client.AcquireAutomationLease(context.Background(), "auto_1", "worker-b", 30*time.Second)
	if !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("expected ErrLeaseHeld on concurrent lease, got %v", err)
	}

	snap := "snap-9"
	run, tokenOnce, err := client.CreateAutomationRun(context.Background(), CreateAutomationRunInput{
		RunUID:        "run_1",
		AutomationUID: "auto_1",
		KBID:          "kb-1",
		Status:        "pending_approval",
		FencingEpoch:  epoch,
		ReadSnapshotID: &snap,
		TriggerSource: "manual",
		ActionPayload: map[string]interface{}{"action": "update_wiki"},
		OutputSummary: "awaiting review",
	})
	if err != nil {
		t.Fatalf("CreateAutomationRun failed: %v", err)
	}
	if !strings.HasPrefix(tokenOnce, "gi_hitl_") {
		t.Fatalf("expected gi_hitl_ approval token, got %q", tokenOnce)
	}
	expectedSum := sha256.Sum256([]byte(tokenOnce))
	expectedHex := hex.EncodeToString(expectedSum[:])
	// captured[3] is the INSERT INTO automation_runs; arg index 11 ($12) is approval_token_hash
	if len(captured) < 4 || len(captured[3]) < 12 {
		t.Fatalf("missing captured INSERT params")
	}
	storedHash, _ := captured[3][11].Value.(string)
	if storedHash != expectedHex || storedHash == tokenOnce {
		t.Fatalf("expected SHA-256 hash %s in DB, got %v", expectedHex, storedHash)
	}
	if run.FencingEpoch != 2 {
		t.Fatalf("expected fencing epoch 2, got %d", run.FencingEpoch)
	}

	approvedRun, err := client.ResolveAutomationRunApproval(context.Background(), "run_1", true, 99, "")
	if err != nil || approvedRun.Status != "approved" {
		t.Fatalf("expected approved status, got %+v err=%v", approvedRun, err)
	}

	_, err = client.ResolveAutomationRunApproval(context.Background(), "run_1", true, 99, "")
	if !errors.Is(err, ErrApprovalConflict) {
		t.Fatalf("expected ErrApprovalConflict on double approve, got %v", err)
	}
}

func TestStage21ValidationErrorsAndWriteFreeze(t *testing.T) {
	db := sql.OpenDB(mrConnector{s: &modelRegistryOfflineScript{}})
	defer db.Close()
	client := &Client{db: db}

	_, err := client.UpsertWikiPage(context.Background(), UpsertWikiPageInput{KBID: "kb-1", Slug: "", Title: "T"})
	var valErr *Stage21ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected Stage21ValidationError for wiki page, got %v", err)
	}

	_, err = client.CreateArtifact(context.Background(), CreateArtifactInput{Title: "A", ArtifactType: "executable_binary"})
	if !errors.As(err, &valErr) {
		t.Fatalf("expected Stage21ValidationError for artifact, got %v", err)
	}

	_, err = client.CreateAutomation(context.Background(), CreateAutomationInput{
		Name: "N", KBID: "kb-1", PromptTemplate: "", ScheduleType: "manual",
	})
	if !errors.As(err, &valErr) {
		t.Fatalf("expected Stage21ValidationError for automation, got %v", err)
	}

	// checkOpsWriteAllowed scans mode and write_freeze
	freezeScript := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{{
			matchSQL: "ops_protocol_state",
			cols:     []string{"mode", "write_freeze"},
			rows:     [][]driver.Value{{"READ_ONLY", true}},
		}},
	}
	freezeDB := sql.OpenDB(mrConnector{s: freezeScript})
	defer freezeDB.Close()
	freezeClient := &Client{db: freezeDB, opsWriteFreezeCheckEnabled: true}
	_, err = freezeClient.CreateArtifact(context.Background(), CreateArtifactInput{
		Title: "Blocked", ArtifactType: "markdown", ContentText: "x",
	})
	if !errors.Is(err, ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen, got %v", err)
	}
}
