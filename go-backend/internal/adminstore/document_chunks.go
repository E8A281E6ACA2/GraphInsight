package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type DocumentChunksQuery struct {
	KBID                string
	DocID               string
	Offset              int
	Limit               int
	OperatorID          *int
	ExpectedAuthVersion *int64
}

type DocumentChunkItem struct {
	ChunkID         string    `json:"chunk_id"`
	Content         string    `json:"content"`
	ContentRevision int64     `json:"content_revision"`
	GraphStatus     string    `json:"graph_status"`
	VectorStatus    string    `json:"vector_status"`
	ParserVersion   *string   `json:"parser_version,omitempty"`
	EditedAt        time.Time `json:"edited_at"`
	IsEnabled       *bool     `json:"is_enabled,omitempty"`
	HasOverride     bool      `json:"has_override"`
	OriginalContent string    `json:"original_content,omitempty"`
	QAHints         []string  `json:"qa_hints,omitempty"`
}

type DocumentPublicationMeta struct {
	Published     bool    `json:"published"`
	Generation    int64   `json:"generation,omitempty"`
	ManifestID    string  `json:"manifest_id,omitempty"`
	ManifestState string  `json:"manifest_state,omitempty"`
	GraphStatus   string  `json:"graph_status,omitempty"`
	VectorStatus  string  `json:"vector_status,omitempty"`
	VectorNS      *string `json:"vector_namespace,omitempty"`
	GraphNS       string  `json:"graph_namespace,omitempty"`
}

type DocumentChunksResult struct {
	KBID        string                   `json:"kb_id"`
	DocID       string                   `json:"doc_id"`
	Total       int                      `json:"total"`
	Offset      int                      `json:"offset"`
	Limit       int                      `json:"limit"`
	Publication *DocumentPublicationMeta `json:"publication,omitempty"`
	Chunks      []DocumentChunkItem      `json:"chunks"`
}

type KBPublicationItem struct {
	DocID             string    `json:"doc_id"`
	DocName           string    `json:"doc_name,omitempty"`
	CurrentGeneration int64     `json:"current_generation"`
	CurrentManifestID string    `json:"current_manifest_id"`
	ManifestState     string    `json:"manifest_state"`
	GraphNamespace    string    `json:"graph_namespace"`
	VectorNamespace   *string   `json:"vector_namespace,omitempty"`
	GraphStatus       string    `json:"graph_status"`
	VectorStatus      string    `json:"vector_status"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type KBPublicationsSummary struct {
	KBID             string              `json:"kb_id"`
	PublishedCount   int                 `json:"published_count"`
	PendingGCCount   int                 `json:"pending_gc_count"`
	DeletedDocsCount int                 `json:"deleted_docs_count"`
	Publications     []KBPublicationItem `json:"publications"`
}

func (c *Client) ListDocumentChunks(ctx context.Context, req DocumentChunksQuery) (DocumentChunksResult, error) {
	if c == nil || c.db == nil {
		return DocumentChunksResult{}, errors.New("admin store is not initialized")
	}
	kbID := strings.TrimSpace(req.KBID)
	docID := strings.TrimSpace(req.DocID)
	if kbID == "" || docID == "" {
		return DocumentChunksResult{}, ErrDocumentNotFound
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var docActive bool
	err := c.db.QueryRowContext(ctx, `
		SELECT (deleted_at IS NULL AND LOWER(COALESCE(status, 'active')) <> 'deleted') AS active
		FROM knowledge_base_documents
		WHERE kb_id = $1 AND doc_id = $2
	`, kbID, docID).Scan(&docActive)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !docActive) {
		return DocumentChunksResult{}, ErrDocumentNotFound
	}
	if err != nil {
		return DocumentChunksResult{}, fmt.Errorf("verify document active status failed: %w", err)
	}

	var pubMeta *DocumentPublicationMeta
	snap, snapErr := c.OpenReadSnapshot(ctx, ReadSnapshotRequest{
		KBIDs:               []string{kbID},
		DocIDs:              []string{docID},
		ReaderID:            "chunks-inspector",
		TTL:                 30 * time.Second,
		OperatorID:          req.OperatorID,
		ExpectedAuthVersion: req.ExpectedAuthVersion,
	})
	if snapErr == nil {
		if len(snap.PinIDs) > 0 {
			defer func() {
				_ = c.CloseReadSnapshot(context.Background(), snap)
			}()
		}
		if allowed, ok := snap.GetAllowed(kbID, docID); ok {
			pubMeta = &DocumentPublicationMeta{
				Published:     true,
				Generation:    allowed.Generation,
				ManifestID:    allowed.ManifestID,
				ManifestState: allowed.ManifestState,
				GraphStatus:   allowed.GraphStatus,
				VectorStatus:  allowed.VectorStatus,
				VectorNS:      allowed.VectorNamespace,
				GraphNS:       allowed.GraphNamespace,
			}
		}
	} else if errors.Is(snapErr, ErrAuthVersionRevoked) {
		return DocumentChunksResult{}, ErrAuthVersionRevoked
	} else if errors.Is(snapErr, ErrDocumentTombstoned) {
		return DocumentChunksResult{}, ErrDocumentNotFound
	} else {
		return DocumentChunksResult{}, snapErr
	}

	var total int
	if err := c.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM chunk_revisions
		WHERE kb_id = $1 AND doc_id = $2 AND revision_status = 'current'
	`, kbID, docID).Scan(&total); err != nil {
		return DocumentChunksResult{}, fmt.Errorf("count chunk_revisions failed: %w", err)
	}

	rows, err := c.db.QueryContext(ctx, `
		SELECT chunk_id, content, content_revision, graph_status, vector_status, parser_version, edited_at
		FROM chunk_revisions
		WHERE kb_id = $1 AND doc_id = $2 AND revision_status = 'current'
		ORDER BY chunk_id ASC
		LIMIT $3 OFFSET $4
	`, kbID, docID, limit, offset)
	if err != nil {
		return DocumentChunksResult{}, fmt.Errorf("query chunk_revisions failed: %w", err)
	}
	defer rows.Close()

	chunks := make([]DocumentChunkItem, 0)
	for rows.Next() {
		var item DocumentChunkItem
		var parserVer sql.NullString
		if err := rows.Scan(
			&item.ChunkID,
			&item.Content,
			&item.ContentRevision,
			&item.GraphStatus,
			&item.VectorStatus,
			&parserVer,
			&item.EditedAt,
		); err != nil {
			return DocumentChunksResult{}, err
		}
		if parserVer.Valid && strings.TrimSpace(parserVer.String) != "" {
			v := strings.TrimSpace(parserVer.String)
			item.ParserVersion = &v
		}
		chunks = append(chunks, item)
	}
	if err := rows.Err(); err != nil {
		return DocumentChunksResult{}, err
	}
	_ = rows.Close()

	// Best-effort overlay of scoped chunk overrides; gracefully ignored in legacy mock fixtures.
	overrides, ovErr := c.GetChunkOverridesForDoc(ctx, kbID, docID)
	for i := range chunks {
		if ovErr == nil {
			if ov, found := overrides[chunks[i].ChunkID]; found {
				chunks[i].HasOverride = true
				en := ov.IsEnabled
				chunks[i].IsEnabled = &en
				if len(ov.QAHints) > 0 {
					chunks[i].QAHints = ov.QAHints
				}
				if ov.OverrideContent != nil && strings.TrimSpace(*ov.OverrideContent) != "" {
					chunks[i].OriginalContent = chunks[i].Content
					chunks[i].Content = *ov.OverrideContent
				}
				continue
			}
		}
		en := true
		chunks[i].IsEnabled = &en
	}

	return DocumentChunksResult{
		KBID:        kbID,
		DocID:       docID,
		Total:       total,
		Offset:      offset,
		Limit:       limit,
		Publication: pubMeta,
		Chunks:      chunks,
	}, nil
}

func (c *Client) GetKBPublicationsSummary(ctx context.Context, kbID string) (KBPublicationsSummary, error) {
	if c == nil || c.db == nil {
		return KBPublicationsSummary{}, errors.New("admin store is not initialized")
	}
	cleanKB := strings.TrimSpace(kbID)
	if cleanKB == "" {
		return KBPublicationsSummary{}, ErrKBNotFound
	}

	rows, err := c.db.QueryContext(ctx, `
		SELECT dp.doc_id, COALESCE(d.name, ''), dp.current_generation, dp.current_manifest_id,
		       pm.state, pm.graph_namespace, pm.vector_namespace,
		       pm.graph_status, pm.vector_status, dp.updated_at
		FROM document_publications dp
		JOIN publication_manifests pm
		  ON pm.manifest_id = dp.current_manifest_id
		 AND pm.kb_id = dp.kb_id
		 AND pm.doc_id = dp.doc_id
		JOIN knowledge_base_documents d
		  ON d.kb_id = dp.kb_id
		 AND d.doc_id = dp.doc_id
		WHERE dp.kb_id = $1
		  AND d.deleted_at IS NULL
		  AND LOWER(COALESCE(d.status, 'active')) <> 'deleted'
		ORDER BY dp.updated_at DESC, dp.doc_id ASC
	`, cleanKB)
	if err != nil {
		return KBPublicationsSummary{}, fmt.Errorf("query kb publications failed: %w", err)
	}
	defer rows.Close()

	pubs := make([]KBPublicationItem, 0)
	for rows.Next() {
		var item KBPublicationItem
		var vecNS sql.NullString
		if err := rows.Scan(
			&item.DocID,
			&item.DocName,
			&item.CurrentGeneration,
			&item.CurrentManifestID,
			&item.ManifestState,
			&item.GraphNamespace,
			&vecNS,
			&item.GraphStatus,
			&item.VectorStatus,
			&item.UpdatedAt,
		); err != nil {
			return KBPublicationsSummary{}, err
		}
		if vecNS.Valid && strings.TrimSpace(vecNS.String) != "" {
			v := strings.TrimSpace(vecNS.String)
			item.VectorNamespace = &v
		}
		pubs = append(pubs, item)
	}
	if err := rows.Err(); err != nil {
		return KBPublicationsSummary{}, err
	}

	var pendingGCCount int
	if err := c.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM publication_manifests
		WHERE kb_id = $1
		  AND state IN ('retired', 'cleaning', 'pending_gc')
		  AND full_purged = FALSE
	`, cleanKB).Scan(&pendingGCCount); err != nil {
		return KBPublicationsSummary{}, fmt.Errorf("count pending gc manifests failed: %w", err)
	}

	var deletedDocsCount int
	if err := c.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM knowledge_base_documents
		WHERE kb_id = $1
		  AND (deleted_at IS NOT NULL OR LOWER(COALESCE(status, 'active')) = 'deleted')
	`, cleanKB).Scan(&deletedDocsCount); err != nil {
		return KBPublicationsSummary{}, fmt.Errorf("count deleted documents failed: %w", err)
	}

	return KBPublicationsSummary{
		KBID:             cleanKB,
		PublishedCount:   len(pubs),
		PendingGCCount:   pendingGCCount,
		DeletedDocsCount: deletedDocsCount,
		Publications:     pubs,
	}, nil
}
