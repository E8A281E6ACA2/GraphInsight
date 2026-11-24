package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/scope"
)

const documentsRoutePrefix = "/api/documents/"

type chunkOverrideStore interface {
	UpsertChunkOverride(ctx context.Context, input adminstore.UpsertChunkOverrideInput) (adminstore.ChunkOverrideRecord, error)
	DeleteChunkOverride(ctx context.Context, req adminstore.DeleteChunkOverrideInput) (bool, error)
}

type chunkOverrideLiveAuthVerifier interface {
	VerifyPrincipalLiveAuth(ctx context.Context, principalID int, expectedAuthVersion *int64) error
}

type chunkOverrideUpdateRequest struct {
	OverrideContent *string  `json:"override_content"`
	IsEnabled       *bool    `json:"is_enabled"`
	QAHints         []string `json:"qa_hints"`
}

func isValidSinglePathSegment(seg string) bool {
	if seg == "" || strings.TrimSpace(seg) != seg {
		return false
	}
	if seg == "." || seg == ".." || strings.Contains(seg, "..") {
		return false
	}
	if strings.Contains(seg, "/") || strings.Contains(seg, `\`) {
		return false
	}
	lower := strings.ToLower(seg)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
		return false
	}
	return true
}

func isChunkOverridePath(rawPath string) (docID string, chunkID string, ok bool) {
	if !strings.HasPrefix(rawPath, documentsRoutePrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(rawPath, documentsRoutePrefix)
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] != "chunks" {
		return "", "", false
	}
	doc := parts[0]
	chunk := parts[2]
	if !isValidSinglePathSegment(doc) || !isValidSinglePathSegment(chunk) {
		return "", "", false
	}
	return doc, chunk, true
}

func buildNativeChunkOverrideHandler(
	_ config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	docStore adminDocumentStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", guard.wrap("kb:write", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut && r.Method != http.MethodDelete {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}

		docID, chunkID, validPath := isChunkOverridePath(r.URL.Path)
		if !validPath {
			WriteJSON(w, http.StatusBadRequest, "非法的文档或分块路径", map[string]string{"error_code": "INVALID_PATH"})
			return
		}

		if docStore == nil {
			logger.Error("document store unavailable for chunk override")
			WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		overrideStore, ok := docStore.(chunkOverrideStore)
		if !ok {
			logger.Error("chunk override store unavailable")
			WriteJSON(w, http.StatusServiceUnavailable, "分块微调服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		kb, kbOK := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:write")
		if !kbOK {
			return
		}

		opID, opAV, _, opOK := resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)
		if !opOK {
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
			return
		}
		if opID != nil && *opID > 0 {
			if verifier, hasVerifier := docStore.(chunkOverrideLiveAuthVerifier); hasVerifier {
				if authErr := verifier.VerifyPrincipalLiveAuth(r.Context(), *opID, opAV); authErr != nil {
					if errors.Is(authErr, adminstore.ErrAuthVersionRevoked) {
						w.Header().Set("WWW-Authenticate", "Bearer")
						WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
						return
					}
					WriteJSON(w, http.StatusServiceUnavailable, "认证服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
					return
				}
			}
		}

		row, err := docStore.GetDocument(r.Context(), docID)
		if errors.Is(err, adminstore.ErrDocumentNotFound) || (err == nil && (row.KBID != kb.ID || isDocumentRowTombstoned(row))) {
			WriteJSON(w, http.StatusNotFound, "知识库文档不存在", map[string]string{"error_code": scope.CodeKBNotFound})
			return
		}
		if err != nil {
			logger.Error("get document registry row failed for chunk override", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "查询文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		tracePtr := resolveRequestTraceID(r)
		var subjectPtr *string
		if sub := strings.TrimSpace(r.Header.Get("x-auth-user-name")); sub != "" {
			subjectPtr = &sub
		}
		tenantID := kb.TenantID
		projectID := kb.ProjectID

		if r.Method == http.MethodDelete {
			deleted, delErr := overrideStore.DeleteChunkOverride(r.Context(), adminstore.DeleteChunkOverrideInput{
				KBID:                kb.ID,
				DocID:               docID,
				ChunkID:             chunkID,
				OperatorID:          opID,
				ActorSubject:        subjectPtr,
				ExpectedAuthVersion: opAV,
				TraceID:             tracePtr,
				TenantID:            &tenantID,
				ProjectID:           &projectID,
			})
			if delErr != nil {
				writeChunkOverrideMutationError(w, logger, delErr)
				return
			}
			WriteJSON(w, http.StatusOK, "分块覆盖已重置为原始内容", map[string]interface{}{
				"kb_id":    kb.ID,
				"doc_id":   docID,
				"chunk_id": chunkID,
				"reset":    true,
				"deleted":  deleted,
			})
			return
		}

		bodyBytes, readErr := io.ReadAll(io.LimitReader(r.Body, 256*1024))
		if readErr != nil {
			WriteJSON(w, http.StatusBadRequest, "读取请求体失败", map[string]string{"error_code": "INVALID_REQUEST"})
			return
		}
		var rawMap map[string]json.RawMessage
		if err := json.Unmarshal(bodyBytes, &rawMap); err != nil {
			WriteJSON(w, http.StatusBadRequest, "无效的 JSON 请求体", map[string]string{"error_code": "INVALID_JSON"})
			return
		}
		var payload chunkOverrideUpdateRequest
		if err := json.Unmarshal(bodyBytes, &payload); err != nil {
			WriteJSON(w, http.StatusBadRequest, "无效的 JSON 请求体", map[string]string{"error_code": "INVALID_JSON"})
			return
		}
		_, hasQAHints := rawMap["qa_hints"]

		rec, upErr := overrideStore.UpsertChunkOverride(r.Context(), adminstore.UpsertChunkOverrideInput{
			KBID:                kb.ID,
			DocID:               docID,
			ChunkID:             chunkID,
			OverrideContent:     payload.OverrideContent,
			IsEnabled:           payload.IsEnabled,
			QAHints:             payload.QAHints,
			HasQAHints:          hasQAHints,
			OperatorID:          opID,
			ActorSubject:        subjectPtr,
			ExpectedAuthVersion: opAV,
			TraceID:             tracePtr,
			TenantID:            &tenantID,
			ProjectID:           &projectID,
		})
		if upErr != nil {
			writeChunkOverrideMutationError(w, logger, upErr)
			return
		}
		WriteJSON(w, http.StatusOK, "分块覆盖已保存", rec)
	}))
}

func writeChunkOverrideMutationError(w http.ResponseWriter, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统处于写冻结维护状态", map[string]string{"error_code": "WRITE_FROZEN"})
	case errors.Is(err, adminstore.ErrOpsWriteFreezeUnavailable):
		WriteJSON(w, http.StatusServiceUnavailable, "写冻结检查服务不可用", map[string]string{"error_code": "WRITE_FREEZE_UNAVAILABLE"})
	case errors.Is(err, adminstore.ErrAuthVersionRevoked):
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
	case errors.Is(err, adminstore.ErrChunkOverrideTooLarge):
		WriteJSON(w, http.StatusRequestEntityTooLarge, "分块覆盖内容超过 64 KiB 限制", map[string]string{"error_code": "CHUNK_OVERRIDE_TOO_LARGE"})
	case errors.Is(err, adminstore.ErrInvalidChunkOverride):
		WriteJSON(w, http.StatusBadRequest, err.Error(), map[string]string{"error_code": "INVALID_CHUNK_OVERRIDE"})
	default:
		logger.Error("chunk override mutation failed", "error", err.Error())
		WriteJSON(w, http.StatusServiceUnavailable, "保存分块覆盖失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
	}
}
