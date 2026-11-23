package adminstore

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
	"time"
)

func TestListDocumentChunksFallbackAndPublicationsSummary(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()

	// 1. Unpublished document falls back to direct chunk_revisions query
	clientFallback, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM knowledge_base_documents WHERE kb_id = $1 AND doc_id = $2",
			cols:     []string{"active"},
			rows:     [][]driver.Value{{true}},
		},
		// OpenReadSnapshot queries:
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
		// chunk_revisions count & rows:
		{
			matchSQL: "SELECT COUNT(*) FROM chunk_revisions",
			cols:     []string{"total"},
			rows:     [][]driver.Value{{int64(2)}},
		},
		{
			matchSQL: "SELECT chunk_id, content, content_revision",
			cols:     []string{"chunk_id", "content", "content_revision", "graph_status", "vector_status", "parser_version", "edited_at"},
			rows: [][]driver.Value{
				{"c-1", "First chunk", int64(1), "pending", "pending", "v1", now},
				{"c-2", "Second chunk", int64(1), "indexed", "indexed", "v1", now},
			},
		},
	})
	defer clientFallback.Close()

	res, err := clientFallback.ListDocumentChunks(context.Background(), DocumentChunksQuery{
		KBID:   "kb-1",
		DocID:  "doc-1",
		Offset: 0,
		Limit:  50,
	})
	if err != nil {
		t.Fatalf("ListDocumentChunks fallback failed: %v", err)
	}
	if res.Total != 2 || len(res.Chunks) != 2 || res.Publication != nil {
		t.Fatalf("unexpected fallback result: %+v", res)
	}

	// 2. Tombstoned doc returns ErrDocumentNotFound
	clientDeleted, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM knowledge_base_documents WHERE kb_id = $1 AND doc_id = $2",
			cols:     []string{"active"},
			rows:     [][]driver.Value{{false}},
		},
	})
	defer clientDeleted.Close()

	_, err = clientDeleted.ListDocumentChunks(context.Background(), DocumentChunksQuery{
		KBID:  "kb-1",
		DocID: "doc-deleted",
	})
	if !errors.Is(err, ErrDocumentNotFound) {
		t.Fatalf("expected ErrDocumentNotFound for deleted doc, got %v", err)
	}

	// 3. GetKBPublicationsSummary aggregates published docs, pending GC, and deleted docs
	clientSummary, _ := newStage14MockClient([]stage14SQLStep{
		{
			matchSQL: "FROM document_publications dp",
			cols: []string{
				"doc_id", "name", "current_generation", "current_manifest_id",
				"state", "graph_namespace", "vector_namespace", "graph_status", "vector_status", "updated_at",
			},
			rows: [][]driver.Value{
				{"doc-1", "report.pdf", int64(3), "man-3", "published", "gns-1", "vns-1", "indexed", "indexed", now},
			},
		},
		{
			matchSQL: "FROM publication_manifests",
			cols:     []string{"cnt"},
			rows:     [][]driver.Value{{int64(2)}},
		},
		{
			matchSQL: "FROM knowledge_base_documents",
			cols:     []string{"cnt"},
			rows:     [][]driver.Value{{int64(4)}},
		},
	})
	defer clientSummary.Close()

	summary, err := clientSummary.GetKBPublicationsSummary(context.Background(), "kb-1")
	if err != nil {
		t.Fatalf("GetKBPublicationsSummary failed: %v", err)
	}
	if summary.PublishedCount != 1 || summary.PendingGCCount != 2 || summary.DeletedDocsCount != 4 {
		t.Fatalf("unexpected publications summary: %+v", summary)
	}
}
