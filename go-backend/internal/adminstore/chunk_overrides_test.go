package adminstore

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestStage26ChunkOverrideValidation(t *testing.T) {
	t.Parallel()

	oversized := strings.Repeat("a", MaxChunkOverrideBytes+1)
	if _, _, _, err := validateChunkOverrideInput(UpsertChunkOverrideInput{
		KBID:            "kb-1",
		DocID:           "doc-1",
		ChunkID:         "c-1",
		OverrideContent: &oversized,
	}); !errors.Is(err, ErrChunkOverrideTooLarge) {
		t.Fatalf("expected ErrChunkOverrideTooLarge, got %v", err)
	}

	tooManyHints := make([]string, MaxChunkOverrideQAHints+1)
	for i := range tooManyHints {
		tooManyHints[i] = "hint"
	}
	if _, _, _, err := validateChunkOverrideInput(UpsertChunkOverrideInput{
		KBID:    "kb-1",
		DocID:   "doc-1",
		ChunkID: "c-1",
		QAHints: tooManyHints,
	}); !errors.Is(err, ErrInvalidChunkOverride) {
		t.Fatalf("expected ErrInvalidChunkOverride for >20 hints, got %v", err)
	}

	blank := "   "
	if _, _, _, err := validateChunkOverrideInput(UpsertChunkOverrideInput{
		KBID:            "kb-1",
		DocID:           "doc-1",
		ChunkID:         "c-1",
		OverrideContent: &blank,
	}); !errors.Is(err, ErrInvalidChunkOverride) {
		t.Fatalf("expected ErrInvalidChunkOverride for blank enabled content, got %v", err)
	}

	disabled := false
	contentPtr, enabled, hints, err := validateChunkOverrideInput(UpsertChunkOverrideInput{
		KBID:      "kb-1",
		DocID:     "doc-1",
		ChunkID:   "c-2",
		IsEnabled: &disabled,
		QAHints:   []string{"  What is GraphInsight?  ", "What is GraphInsight?", "  Pricing  "},
	})
	if err != nil {
		t.Fatalf("expected disable+hints input valid, got %v", err)
	}
	if contentPtr != nil || enabled || len(hints) != 2 || hints[0] != "What is GraphInsight?" || hints[1] != "Pricing" {
		t.Fatalf("unexpected normalized values: content=%v enabled=%v hints=%v", contentPtr, enabled, hints)
	}
}

func TestStage26ChunkOverrideStoreUpsertDeleteAndListOverlay(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	actorID := 7
	av := int64(3)
	edited := "Refined chunk answer"

	// 1. UpsertChunkOverride happy path
	clientUpsert, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM ops_protocol_state",
			cols:     []string{"switchover_state", "write_freeze"},
			rows:     [][]driver.Value{{"active", false}},
		},
		{
			matchSQL: "FROM admin_users",
			cols:     []string{"is_active", "auth_version"},
			rows:     [][]driver.Value{{true, int64(3)}},
		},
		{
			matchSQL: "INSERT INTO chunk_overrides",
		},
		{
			matchSQL: "INSERT INTO audit_event_ledger",
			cols:     []string{"id"},
			rows:     [][]driver.Value{{int64(101)}},
		},
	})
	defer clientUpsert.Close()

	rec, err := clientUpsert.UpsertChunkOverride(context.Background(), UpsertChunkOverrideInput{
		KBID:                "kb-1",
		DocID:               "doc-1",
		ChunkID:             "c-1",
		OverrideContent:     &edited,
		QAHints:             []string{"Question A"},
		OperatorID:          &actorID,
		ExpectedAuthVersion: &av,
	})
	if err != nil {
		t.Fatalf("UpsertChunkOverride failed: %v", err)
	}
	if !rec.IsEnabled || rec.OverrideContent == nil || *rec.OverrideContent != edited || len(rec.QAHints) != 1 {
		t.Fatalf("unexpected override record: %+v", rec)
	}

	// 2. DeleteChunkOverride happy path
	clientDelete, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM ops_protocol_state",
			cols:     []string{"switchover_state", "write_freeze"},
			rows:     [][]driver.Value{{"active", false}},
		},
		{
			matchSQL: "FROM admin_users",
			cols:     []string{"is_active", "auth_version"},
			rows:     [][]driver.Value{{true, int64(3)}},
		},
		{
			matchSQL: "DELETE FROM chunk_overrides",
		},
		{
			matchSQL: "INSERT INTO audit_event_ledger",
			cols:     []string{"id"},
			rows:     [][]driver.Value{{int64(102)}},
		},
	})
	defer clientDelete.Close()

	deleted, err := clientDelete.DeleteChunkOverride(context.Background(), DeleteChunkOverrideInput{
		KBID:                "kb-1",
		DocID:               "doc-1",
		ChunkID:             "c-1",
		OperatorID:          &actorID,
		ExpectedAuthVersion: &av,
	})
	if err != nil || !deleted {
		t.Fatalf("DeleteChunkOverride failed: deleted=%v err=%v", deleted, err)
	}

	// 3. ListDocumentChunks overlays chunk_overrides cleanly
	clientOverlay, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM knowledge_base_documents WHERE kb_id = $1 AND doc_id = $2",
			cols:     []string{"active"},
			rows:     [][]driver.Value{{true}},
		},
		{
			matchSQL: "FROM knowledge_base_documents WHERE kb_id = ANY($1) AND doc_id = ANY($2)",
			cols:     []string{"kb_id", "doc_id", "delete_epoch", "active"},
			rows:     [][]driver.Value{{"kb-1", "doc-1", int64(0), true}},
		},
		{
			matchSQL: "FROM document_publications WHERE kb_id = ANY($1) AND doc_id = ANY($2)",
			cols:     []string{"kb_id", "doc_id", "current_manifest_id"},
			rows:     [][]driver.Value{},
		},
		{
			matchSQL: "SELECT COUNT(*) FROM chunk_revisions",
			cols:     []string{"total"},
			rows:     [][]driver.Value{{int64(2)}},
		},
		{
			matchSQL: "SELECT chunk_id, content, content_revision",
			cols:     []string{"chunk_id", "content", "content_revision", "graph_status", "vector_status", "parser_version", "edited_at"},
			rows: [][]driver.Value{
				{"c-1", "Original chunk 1", int64(1), "indexed", "indexed", "v1", now},
				{"c-2", "Original chunk 2", int64(1), "indexed", "indexed", "v1", now},
			},
		},
		{
			matchSQL: "FROM chunk_overrides",
			cols:     []string{"kb_id", "doc_id", "chunk_id", "override_content", "is_enabled", "qa_hints_json", "updated_by", "updated_at"},
			rows: [][]driver.Value{
				{"kb-1", "doc-1", "c-1", "Edited chunk 1", false, `["Hint X"]`, int64(7), now},
			},
		},
	})
	defer clientOverlay.Close()

	res, err := clientOverlay.ListDocumentChunks(context.Background(), DocumentChunksQuery{
		KBID:  "kb-1",
		DocID: "doc-1",
	})
	if err != nil {
		t.Fatalf("ListDocumentChunks overlay failed: %v", err)
	}
	if len(res.Chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(res.Chunks))
	}
	c1, c2 := res.Chunks[0], res.Chunks[1]
	if !c1.HasOverride || c1.Content != "Edited chunk 1" || c1.OriginalContent != "Original chunk 1" {
		t.Fatalf("expected c-1 content overlaid, got %+v", c1)
	}
	if c1.IsEnabled == nil || *c1.IsEnabled || len(c1.QAHints) != 1 || c1.QAHints[0] != "Hint X" {
		t.Fatalf("expected c-1 disabled + hint, got %+v", c1)
	}
	if c2.HasOverride || c2.Content != "Original chunk 2" || c2.IsEnabled == nil || !*c2.IsEnabled {
		t.Fatalf("expected c-2 unmodified enabled, got %+v", c2)
	}
}
