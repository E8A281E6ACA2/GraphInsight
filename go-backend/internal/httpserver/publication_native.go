package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/scope"
)

type adminPublicationStore interface {
	GetCurrentPublication(ctx context.Context, kbID string, docID string) (adminstore.PublicationInfo, error)
}

func asAdminPublicationStore(store interface{}) adminPublicationStore {
	typed, _ := store.(adminPublicationStore)
	return typed
}

var _ adminPublicationStore = (*adminstore.Client)(nil)

func parseAdminDocumentPublicationPath(rawPath string) (string, bool) {
	const prefix = "/api/v1/admin/documents/"
	if !strings.HasPrefix(rawPath, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(rawPath, prefix)
	if rest == "" || strings.HasPrefix(rest, "/") || strings.HasSuffix(rest, "/") ||
		strings.Contains(rest, "//") || strings.Contains(rest, `\`) {
		return "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[1] != "publication" {
		return "", false
	}
	if !isValidSingleDocID(parts[0]) {
		return "", false
	}
	return parts[0], true
}

func buildNativeDocumentPublicationHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	docStore adminDocumentStore,
	pubStore adminPublicationStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		docID, valid := parseAdminDocumentPublicationPath(r.URL.Path)
		if !valid {
			WriteJSON(w, http.StatusNotFound, "Not found", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		// Auth check BEFORE nil-store check (NOTE-8A-V2-02)
		if !guard.allowRequest(w, r, "kb:read") {
			return
		}
		if kbStore == nil || docStore == nil || pubStore == nil {
			logger.Error("publication store unavailable", "doc_id", docID)
			WriteJSON(w, http.StatusServiceUnavailable, "发布状态存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		kb, ok := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:read")
		if !ok {
			return
		}

		row, err := docStore.GetDocument(r.Context(), docID)
		if errors.Is(err, adminstore.ErrDocumentNotFound) || (err == nil && (row.KBID != kb.ID || isDocumentRowTombstoned(row))) {
			WriteJSON(w, http.StatusNotFound, "知识库文档不存在", map[string]string{"error_code": scope.CodeKBNotFound})
			return
		}
		if err != nil {
			logger.Error("get document registry row for publication failed", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "查询文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		pub, err := pubStore.GetCurrentPublication(r.Context(), kb.ID, docID)
		if errors.Is(err, adminstore.ErrPublicationNotFound) {
			WriteJSON(w, http.StatusNotFound, "文档尚无已发布版本", map[string]string{"error_code": "PUBLICATION_NOT_FOUND"})
			return
		}
		if err != nil {
			logger.Error("get current publication failed", "kb_id", kb.ID, "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "查询发布状态失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		WriteJSON(w, http.StatusOK, "ok", pub)
	})
}
