package httpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/graph"
	"graphinsight/go-backend/internal/orchestrator"
	"graphinsight/go-backend/internal/scope"
)

const (
	documentsSoftDeleteDirName = ".trash"
	documentsSoftDeleteMetaExt = ".meta.json"
	defaultSoftDeleteRetention = 7
	documentDryRunPreviewLimit = 20
)

var supportedDocumentExts = map[string]struct{}{
	".txt":      {},
	".md":       {},
	".markdown": {},
	".csv":      {},
	".json":     {},
	".log":      {},
	".docx":     {},
	".pdf":      {},
}

type documentChunkReader interface {
	ListDocumentChunks(ctx context.Context, req adminstore.DocumentChunksQuery) (adminstore.DocumentChunksResult, error)
}

type vectorCleanupClient interface {
	DoJSONWithOptions(ctx context.Context, method, path, rawQuery string, body []byte, headers map[string]string, options orchestrator.RequestOptions) (int, []byte, error)
}

type vectorCleanupRequest struct {
	DocID string `json:"doc_id"`
	KBID  string `json:"kb_id"`
}

func buildVectorCleanupHeaders(r *http.Request, kb adminstore.KnowledgeBaseItem) map[string]string {
	traceID := strings.TrimSpace(r.Header.Get("X-Trace-Id"))
	if traceID == "" {
		traceID = newForwardTraceID()
	}
	return map[string]string{
		"X-Go-Orchestrator": "graphinsight-go",
		"X-Trace-Id":        traceID,
		"x-tenant-id":       kb.TenantID,
		"x-project-id":      kb.ProjectID,
		"x-kb-id":           kb.ID,
	}
}

const vectorCleanupAttempts = 3

func requestVectorCleanup(r *http.Request, client vectorCleanupClient, logger *slog.Logger, docID string, kb adminstore.KnowledgeBaseItem, cfgOpt ...config.Config) (attempted bool, success bool, retryable bool) {
	var cfg config.Config
	if len(cfgOpt) > 0 {
		cfg = cfgOpt[0]
	}
	if client == nil {
		logger.Warn("vector cleanup skipped: orchestrator client unavailable", "doc_id", docID, "kb_id", kb.ID)
		return false, false, false
	}
	body, err := json.Marshal(vectorCleanupRequest{DocID: docID, KBID: kb.ID})
	if err != nil {
		logger.Warn("vector cleanup encode failed", "doc_id", docID, "kb_id", kb.ID, "error", err.Error())
		return true, false, true
	}
	var lastStatus int
	var lastErrMsg string
	for attempt := 1; attempt <= vectorCleanupAttempts; attempt++ {
		if r.Context().Err() != nil {
			return true, false, true
		}
		headers := buildVectorCleanupHeaders(r, kb)
		if cfg.InternalAuthEnforce {
			principal, hasP := resolveDelegationPrincipal(r, "kb:delete")
			if !hasP || principal.UserID < 1 || principal.AuthVersion < 1 {
				logger.Warn("vector cleanup aborted: missing valid delegation principal", "doc_id", docID, "kb_id", kb.ID)
				return true, false, true
			}
			tok, signErr := SignUserDelegationToken(cfg, principal, "kb:delete", "/api/internal/vector/delete-doc", http.MethodPost, kb.TenantID, kb.ProjectID, []string{kb.ID}, headers["X-Trace-Id"])
			if signErr != nil {
				logger.Warn("vector cleanup aborted: sign internal delegation failed", "doc_id", docID, "kb_id", kb.ID, "error", signErr.Error())
				return true, false, true
			}
			headers[internalTokenHeader] = tok
		}
		status, _, err := client.DoJSONWithOptions(
			r.Context(),
			http.MethodPost,
			"/api/internal/vector/delete-doc",
			"",
			body,
			headers,
			orchestrator.RequestOptions{Timeout: 15 * time.Second},
		)
		if err == nil && status < http.StatusBadRequest {
			return true, true, false
		}
		lastStatus = status
		lastErrMsg = fmt.Sprintf("status %d", lastStatus)
		if err != nil {
			lastErrMsg = err.Error()
		}
		logger.Warn("vector cleanup attempt failed",
			"doc_id", docID, "kb_id", kb.ID, "attempt", attempt, "detail", lastErrMsg)
		if attempt < vectorCleanupAttempts {
			select {
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			case <-r.Context().Done():
				return true, false, true
			}
		}
	}
	return true, false, true
}

func auditVectorCleanupFailed(r *http.Request, guard businessPermissionGuard, logger *slog.Logger, docID string, kb adminstore.KnowledgeBaseItem) {
	writer, ok := guard.adminStore.(businessAuditWriter)
	if !ok {
		return
	}
	operatorID := resolveDocumentOperatorID(r, "kb:delete")
	traceID := resolveRequestTraceID(r)
	if err := writer.RecordBusinessAudit(r.Context(), adminstore.BusinessAuditRequest{
		OperatorID: operatorID,
		TenantID:   scopeStringPtr(kb.TenantID),
		ProjectID:  scopeStringPtr(kb.ProjectID),
		KBID:       scopeStringPtr(kb.ID),
		TraceID:    traceID,
		Action:     "document_vector_cleanup_failed",
		Resource:   "kb_document",
		ResourceID: scopeStringPtr(docID),
		Details: map[string]interface{}{
			"kb_id":     kb.ID,
			"doc_id":    docID,
			"retryable": true,
		},
		Status: "failed",
	}); err != nil {
		logger.Warn("write vector cleanup failure audit failed", "doc_id", docID, "error", err.Error())
	}
}

type deletedDocumentMeta struct {
	DocID        string      `json:"doc_id"`
	KBID         string      `json:"kb_id,omitempty"`
	TenantID     string      `json:"tenant_id,omitempty"`
	ProjectID    string      `json:"project_id,omitempty"`
	RelativePath string      `json:"relative_path,omitempty"`
	SHA256       string      `json:"sha256,omitempty"`
	DeleteEpoch  int64       `json:"delete_epoch,omitempty"`
	Name         string      `json:"name"`
	Ext          string      `json:"ext"`
	Size         int64       `json:"size"`
	OriginalPath string      `json:"original_path"`
	TrashPath    string      `json:"trash_path"`
	DeletedAt    int64       `json:"deleted_at"`
	ExpiresAt    int64       `json:"expires_at"`
	PurgeGraph   *bool       `json:"purge_graph"`
	Operator     interface{} `json:"operator"`
}

type deletedDocumentRecord struct {
	Meta     *deletedDocumentMeta
	MetaPath string
}

type documentTrashInput struct {
	DocID        string
	KBID         string
	TenantID     string
	ProjectID    string
	RelativePath string
	SHA256       string
	DeleteEpoch  int64
	Name         string
	FilePath     string
	PurgeGraph   bool
	Operator     string
}

func isDocumentRowTombstoned(row adminstore.DocumentRegistryItem) bool {
	return row.DeletedAt != nil || strings.EqualFold(strings.TrimSpace(row.Status), adminstore.DocumentStatusDeleted)
}

func isValidSingleDocID(docID string) bool {
	trimmed := strings.TrimSpace(docID)
	if trimmed == "" || trimmed == "." || trimmed == ".." || len(trimmed) > 64 {
		return false
	}
	return !strings.ContainsAny(trimmed, `/\`) && !strings.ContainsRune(trimmed, '\x00')
}

// buildNativeDocumentsListHandler GET /api/documents（kb:read，强制 kb 作用域）。
func buildNativeDocumentsListHandler(
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	docStore adminDocumentStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if !guard.allowRequest(w, r, "kb:read") {
			return
		}
		if docStore == nil {
			logger.Error("document registry store unavailable")
			WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		kb, ok := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:read")
		if !ok {
			return
		}
		page := boundedIntQuery(r, "page", 1, 1, 1_000_000)
		pageSize := boundedIntQuery(r, "page_size", 50, 1, 500)
		result, err := docStore.ListDocumentsByKB(r.Context(), adminstore.DocumentListQuery{
			KBID:     kb.ID,
			Page:     page,
			PageSize: pageSize,
		})
		if err != nil {
			logger.Error("list documents failed", "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "获取文档列表失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		items := make([]map[string]interface{}, 0, len(result.Items))
		for _, row := range result.Items {
			if isDocumentRowTombstoned(row) {
				continue
			}
			items = append(items, documentRegistryItemResponse(cfg, kb, row))
		}
		WriteJSON(w, http.StatusOK, "ok", map[string]interface{}{
			"items":     items,
			"total":     result.Total,
			"page":      page,
			"page_size": pageSize,
			"kb_id":     kb.ID,
		})
	})
}

func documentRegistryItemResponse(cfg config.Config, kb adminstore.KnowledgeBaseItem, row adminstore.DocumentRegistryItem) map[string]interface{} {
	updatedAt := int64(0)
	if filePath, scopeErr := resolveDocumentPhysicalPath(cfg, kb, row.RelativePath); scopeErr == nil {
		if info, statErr := os.Stat(filePath); statErr == nil {
			updatedAt = info.ModTime().UnixMilli()
		}
	}
	if updatedAt == 0 {
		if row.UpdatedAt != nil {
			updatedAt = row.UpdatedAt.UnixMilli()
		} else {
			updatedAt = row.CreatedAt.UnixMilli()
		}
	}
	return map[string]interface{}{
		"id":            row.DocID,
		"doc_id":        row.DocID,
		"kb_id":         row.KBID,
		"name":          row.Name,
		"ext":           strings.ToLower(filepath.Ext(row.Name)),
		"size":          row.Size,
		"sha256":        row.SHA256,
		"updated_at":    updatedAt,
		"relative_path": row.RelativePath,
		"status":        row.Status,
		"delete_epoch":  row.DeleteEpoch,
		"graph_status":  row.GraphStatus,
		"vector_status": row.VectorStatus,
		"version":       row.Version,
	}
}

func documentMetadataResponse(cfg config.Config, kb adminstore.KnowledgeBaseItem, row adminstore.DocumentRegistryItem) map[string]interface{} {
	dto := documentRegistryItemResponse(cfg, kb, row)
	dto["mime_type"] = row.MimeType
	dto["created_at"] = row.CreatedAt.UnixMilli()
	return dto
}

// buildNativeDocumentReadHandler GET /api/documents/{doc_id}, /content, /download（kb:read）。
func buildNativeDocumentReadHandler(
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	docStore adminDocumentStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if !guard.allowRequest(w, r, "kb:read") {
			return
		}
		if docStore == nil {
			logger.Error("document registry store unavailable")
			WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		kb, ok := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:read")
		if !ok {
			return
		}

		docID, mode, valid := parseDocumentReadSubpath(r.URL.Path)
		if !valid {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		row, err := docStore.GetDocument(r.Context(), docID)
		if errors.Is(err, adminstore.ErrDocumentNotFound) || (err == nil && (row.KBID != kb.ID || isDocumentRowTombstoned(row))) {
			WriteJSON(w, http.StatusNotFound, "知识库文档不存在", map[string]string{"error_code": scope.CodeKBNotFound})
			return
		}
		if err != nil {
			logger.Error("get document registry row failed", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "查询文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		if mode == "meta" {
			WriteJSON(w, http.StatusOK, "ok", documentMetadataResponse(cfg, kb, row))
			return
		}

		if mode == "chunks" {
			chunkReader, ok := docStore.(documentChunkReader)
			if !ok {
				logger.Error("document chunk reader unavailable")
				WriteJSON(w, http.StatusServiceUnavailable, "文档分块读取服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			offset := parsePositiveQueryInt(r, "offset", 0, 0, 1_000_000)
			limit := parsePositiveQueryInt(r, "limit", 50, 1, 200)
			opID, opAV, _, _ := resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)
			result, chunkErr := chunkReader.ListDocumentChunks(r.Context(), adminstore.DocumentChunksQuery{
				KBID:                kb.ID,
				DocID:               docID,
				Offset:              offset,
				Limit:               limit,
				OperatorID:          opID,
				ExpectedAuthVersion: opAV,
			})
			if errors.Is(chunkErr, adminstore.ErrDocumentNotFound) || errors.Is(chunkErr, adminstore.ErrDocumentTombstoned) {
				WriteJSON(w, http.StatusNotFound, "知识库文档不存在", map[string]string{"error_code": scope.CodeKBNotFound})
				return
			}
			if errors.Is(chunkErr, adminstore.ErrAuthVersionRevoked) {
				w.Header().Set("WWW-Authenticate", "Bearer")
				WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
				return
			}
			if chunkErr != nil {
				logger.Error("list document chunks failed", "doc_id", docID, "kb_id", kb.ID, "error", chunkErr.Error())
				WriteJSON(w, http.StatusServiceUnavailable, "查询文档分块失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			WriteJSON(w, http.StatusOK, "ok", result)
			return
		}

		kbRoot, rootErr := kbDocumentStorageRoot(cfg, kb)
		if rootErr != nil {
			writeScopeError(w, rootErr)
			return
		}
		filePath, pathErr := resolveDocumentPhysicalPath(cfg, kb, row.RelativePath)
		if pathErr != nil {
			writeScopeError(w, pathErr)
			return
		}

		payload, verifiedSHA, readErr := readVerifiedDocumentBytes(kbRoot, filePath, row.Size, row.SHA256)
		if readErr != nil {
			if _, statErr := os.Lstat(filePath); os.IsNotExist(statErr) {
				if remotePayload, remoteSHA, remoteErr := readDocumentBytesFromObjectStorageIfConfigured(
					r.Context(), cfg, asAdminConfigStore(docStore), kb, row,
				); remoteErr == nil {
					payload = remotePayload
					verifiedSHA = remoteSHA
					readErr = nil
				} else if !errors.Is(remoteErr, os.ErrNotExist) {
					logger.Warn("document read object storage fallback failed", "doc_id", docID, "kb_id", kb.ID, "error", remoteErr.Error())
				}
			}
		}
		if readErr != nil {
			logger.Warn("document read integrity gate rejected", "doc_id", docID, "kb_id", kb.ID, "error", readErr.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "文档内容完整性校验失败", map[string]string{"error_code": "DOCUMENT_INTEGRITY_ERROR"})
			return
		}

		safeName := safeDocumentDownloadFilename(row.Name)
		disposition := fmt.Sprintf(`inline; filename="%s"`, safeName)
		if mode == "download" {
			disposition = fmt.Sprintf(`attachment; filename="%s"`, safeName)
		}

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Document-SHA256", verifiedSHA)
		w.Header().Set("X-Document-Version", writeDocumentVersionHeader(row.Version))
		w.Header().Set("Content-Type", safeDocumentContentType(row.MimeType, row.Name))
		w.Header().Set("Content-Disposition", disposition)
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		markRouteOwner(w, "go-native")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	})
}

func parseDocumentReadSubpath(rawPath string) (string, string, bool) {
	if !strings.HasPrefix(rawPath, "/api/documents/") {
		return "", "", false
	}
	rest := strings.TrimPrefix(rawPath, "/api/documents/")
	if rest == "" || strings.HasPrefix(rest, "/") || strings.HasSuffix(rest, "/") ||
		strings.Contains(rest, "//") || strings.Contains(rest, `\`) {
		return "", "", false
	}
	parts := strings.Split(rest, "/")
	switch len(parts) {
	case 1:
		if !isValidSingleDocID(parts[0]) {
			return "", "", false
		}
		return parts[0], "meta", true
	case 2:
		if !isValidSingleDocID(parts[0]) {
			return "", "", false
		}
		if parts[1] == "content" || parts[1] == "download" || parts[1] == "chunks" {
			return parts[0], parts[1], true
		}
		return "", "", false
	default:
		return "", "", false
	}
}

// buildNativeDeletedDocumentsListHandler GET /api/documents/deleted（kb:read，强制 kb 作用域）。
func buildNativeDeletedDocumentsListHandler(
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if !guard.allowRequest(w, r, "kb:read") {
			return
		}
		kb, ok := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:read")
		if !ok {
			return
		}
		items, err := listDeletedDocumentItems(logger, cfg, kb.ID)
		if err != nil {
			logger.Error("list deleted documents failed", "error", err.Error())
			WriteJSON(w, http.StatusInternalServerError, "获取回收站列表失败", map[string]string{"error_code": "INTERNAL_ERROR"})
			return
		}
		WriteJSON(w, http.StatusOK, "ok", map[string]interface{}{"items": items, "kb_id": kb.ID})
	})
}

// buildNativeDocumentsUploadHandler POST /api/documents/upload（kb:write，强制 kb 作用域 + Idempotency-Key）。
func buildNativeDocumentsUploadHandler(
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	docStore adminDocumentStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if !guard.allowRequest(w, r, "kb:write") {
			return
		}
		if docStore == nil {
			logger.Error("document registry store unavailable")
			WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		kb, ok := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:write")
		if !ok {
			return
		}

		idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if len(idempotencyKey) > 128 {
			WriteJSON(w, http.StatusBadRequest, "Idempotency-Key 长度无效", map[string]string{"error_code": "INVALID_REQUEST"})
			return
		}
		lifecycleStore, hasLifecycle := asAdminDocumentLifecycleStore(docStore)
		if idempotencyKey != "" && !hasLifecycle {
			WriteJSON(w, http.StatusServiceUnavailable, "当前文档存储不支持幂等上传", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		if err := r.ParseMultipartForm(maxDocumentReadBytes); err != nil {
			logger.Error("parse upload form failed", "error", err.Error())
			WriteJSON(w, http.StatusBadRequest, "无效上传请求", map[string]string{"error_code": "INVALID_REQUEST"})
			return
		}

		files := r.MultipartForm.File["files"]
		if len(files) == 0 {
			WriteJSON(w, http.StatusBadRequest, "缺少上传文件", map[string]string{"error_code": "INVALID_REQUEST"})
			return
		}
		if idempotencyKey != "" && len(files) != 1 {
			WriteJSON(w, http.StatusBadRequest, "幂等上传仅支持单文件", map[string]string{"error_code": "INVALID_REQUEST"})
			return
		}

		root, scopeErr := ensureKBDocumentRoot(cfg, kb)
		if scopeErr != nil {
			writeScopeError(w, scopeErr)
			return
		}

		if idempotencyKey != "" {
			handleIdempotentUpload(w, r, cfg, logger, kb, lifecycleStore, root, files[0], idempotencyKey)
			return
		}

		uploaded := make([]map[string]interface{}, 0, len(files))
		skipped := make([]map[string]interface{}, 0)
		dbUnavailable := false
		for _, header := range files {
			if hasLifecycle {
				item, skippedItem, storeDown := stageAndBindLegacyUploadItem(cfg, kb, lifecycleStore, root, header, r, logger)
				if storeDown {
					dbUnavailable = true
				}
				if item != nil {
					uploaded = append(uploaded, item)
				}
				if skippedItem != nil {
					skipped = append(skipped, skippedItem)
				}
				continue
			}
			item, skippedItem := saveUploadedDocument(cfg, kb, docStore, root, header, r, logger)
			if item != nil {
				uploaded = append(uploaded, item)
			}
			if skippedItem != nil {
				skipped = append(skipped, skippedItem)
			}
		}

		if len(uploaded) == 0 && len(skipped) == 0 && dbUnavailable {
			WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		WriteJSON(w, http.StatusOK, "上传完成", map[string]interface{}{
			"kb_id":    kb.ID,
			"uploaded": uploaded,
			"skipped":  skipped,
		})
	})
}

func handleIdempotentUpload(
	w http.ResponseWriter,
	r *http.Request,
	cfg config.Config,
	logger *slog.Logger,
	kb adminstore.KnowledgeBaseItem,
	lifecycleStore adminDocumentLifecycleStore,
	root string,
	header *multipart.FileHeader,
	idempotencyKey string,
) {
	if header == nil {
		WriteJSON(w, http.StatusBadRequest, "文件名无效", map[string]string{"error_code": "INVALID_REQUEST"})
		return
	}
	filename := sanitizeDocumentRelativeName(header.Filename)
	if filename == "" {
		WriteJSON(w, http.StatusBadRequest, "文件名无效", map[string]string{"error_code": "INVALID_REQUEST"})
		return
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if _, ok := supportedDocumentExts[ext]; !ok {
		WriteJSON(w, http.StatusBadRequest, "不支持的文件类型", map[string]string{"error_code": "INVALID_REQUEST"})
		return
	}

	src, err := header.Open()
	if err != nil {
		WriteJSON(w, http.StatusBadRequest, "读取上传文件失败", map[string]string{"error_code": "INVALID_REQUEST"})
		return
	}
	defer src.Close()

	principalID := resolveDocumentOperatorID(r, "kb:write")
	artifact, stageErr := WriteStagedUploadFile(root, kb, filename, principalID, idempotencyKey, src)
	if stageErr != nil {
		if errors.Is(stageErr, errDocumentTooLarge) {
			WriteJSON(w, http.StatusBadRequest, "文件超过大小限制", map[string]string{"error_code": "INVALID_REQUEST"})
			return
		}
		logger.Error("write staged upload file failed", "kb_id", kb.ID, "error", stageErr.Error())
		WriteJSON(w, http.StatusInternalServerError, "写入暂存文件失败", map[string]string{"error_code": "INTERNAL_ERROR"})
		return
	}

	_, createErr := lifecycleStore.CreateDocumentStaging(r.Context(), adminstore.DocumentStagingCreateRequest{
		StagingID:          artifact.Manifest.StagingID,
		KBID:               kb.ID,
		TenantID:           kb.TenantID,
		ProjectID:          kb.ProjectID,
		PrincipalID:        principalID,
		IdempotencyKey:     idempotencyKey,
		RequestFingerprint: artifact.Manifest.RequestFingerprint,
		OriginalName:       filename,
		StagedRelPath:      artifact.StagedRelPath,
		Size:               artifact.Manifest.Size,
		SHA256:             artifact.Manifest.SHA256,
	})
	if createErr != nil {
		logger.Error("create document staging failed (preserving staging files)", "staging_id", artifact.Manifest.StagingID, "error", createErr.Error())
		WriteJSON(w, http.StatusServiceUnavailable, "文档暂存服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return
	}

	existingBound, preErr := lifecycleStore.GetBoundStagingByIdempotencyKey(r.Context(), kb.ID, idempotencyKey)
	if preErr == nil {
		_ = lifecycleStore.MarkDocumentStagingAbandoned(r.Context(), artifact.Manifest.StagingID, kb.ID)
		if existingBound.RequestFingerprint != artifact.Manifest.RequestFingerprint {
			WriteJSON(w, http.StatusConflict, "Idempotency-Key 与请求内容不一致", map[string]string{"error_code": "IDEMPOTENCY_CONFLICT"})
			return
		}
		if existingBound.BoundDocID == nil || strings.TrimSpace(*existingBound.BoundDocID) == "" {
			WriteJSON(w, http.StatusConflict, "暂存绑定状态冲突", map[string]string{"error_code": "STAGING_NOT_BINDABLE"})
			return
		}
		winningDoc, docErr := lifecycleStore.GetDocument(r.Context(), *existingBound.BoundDocID)
		if docErr != nil {
			logger.Error("fetch bound winning doc failed", "doc_id", *existingBound.BoundDocID, "error", docErr.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "读取已绑定文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		WriteJSON(w, http.StatusOK, "上传完成", map[string]interface{}{
			"kb_id":             kb.ID,
			"uploaded":          []map[string]interface{}{documentRegistryItemResponse(cfg, kb, winningDoc)},
			"skipped":           []map[string]interface{}{},
			"idempotent_replay": true,
		})
		return
	}
	if !errors.Is(preErr, adminstore.ErrStagingNotFound) {
		logger.Error("idempotency pre-check failed", "kb_id", kb.ID, "error", preErr.Error())
		WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return
	}

	var mimeTypePtr *string
	if mimeType := mime.TypeByExtension(ext); strings.TrimSpace(mimeType) != "" {
		mimeTypePtr = &mimeType
	}
	docID := scope.NewUUID()
	bindRes, bindErr := lifecycleStore.BindStagedDocument(r.Context(), adminstore.DocumentBindRequest{
		StagingID:          artifact.Manifest.StagingID,
		DocID:              docID,
		KBID:               kb.ID,
		TenantID:           kb.TenantID,
		ProjectID:          kb.ProjectID,
		Name:               filename,
		RelativePath:       filename,
		SourceType:         adminstore.DocumentSourceTypeUpload,
		MimeType:           mimeTypePtr,
		Size:               artifact.Manifest.Size,
		SHA256:             artifact.Manifest.SHA256,
		IdempotencyKey:     idempotencyKey,
		RequestFingerprint: artifact.Manifest.RequestFingerprint,
		PrincipalID:        principalID,
		TraceID:            optionalStringHeader(r, traceHeader),
		MaterializeTarget: func(ctx context.Context) (string, func(), error) {
			finalRel, createdPath, matErr := materializeExclusiveDocumentFile(
				root, artifact.PayloadPath, filename, artifact.Manifest.Size, artifact.Manifest.SHA256, ".mat-",
			)
			if matErr != nil {
				return "", nil, matErr
			}
			contentType := ""
			if mimeTypePtr != nil {
				contentType = *mimeTypePtr
			}
			remoteCleanup, objErr := uploadDocumentFileToObjectStorageIfConfigured(
				ctx, cfg, asAdminConfigStore(lifecycleStore), kb, finalRel, createdPath, contentType,
			)
			if objErr != nil {
				if createdPath != "" {
					_ = os.Remove(createdPath)
				}
				return "", nil, objErr
			}
			cleanup := func() {
				if remoteCleanup != nil {
					remoteCleanup()
				}
				if createdPath != "" {
					_ = os.Remove(createdPath)
				}
			}
			return finalRel, cleanup, nil
		},
	})
	if bindErr != nil {
		switch {
		case errors.Is(bindErr, adminstore.ErrIdempotencyConflict):
			WriteJSON(w, http.StatusConflict, "Idempotency-Key 与请求内容不一致", map[string]string{"error_code": "IDEMPOTENCY_CONFLICT"})
		case errors.Is(bindErr, adminstore.ErrStagingNotBindable):
			WriteJSON(w, http.StatusConflict, "暂存记录当前不可绑定", map[string]string{"error_code": "STAGING_NOT_BINDABLE"})
		case errors.Is(bindErr, adminstore.ErrDocumentDuplicate):
			WriteJSON(w, http.StatusConflict, "相同内容已存在于该知识库", map[string]string{"error_code": "DOCUMENT_DUPLICATE"})
		default:
			logger.Error("bind staged document failed (preserving staging files)", "staging_id", artifact.Manifest.StagingID, "error", bindErr.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "文档绑定服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		}
		return
	}

	WriteJSON(w, http.StatusOK, "上传完成", map[string]interface{}{
		"kb_id":             kb.ID,
		"uploaded":          []map[string]interface{}{documentRegistryItemResponse(cfg, kb, bindRes.Document)},
		"skipped":           []map[string]interface{}{},
		"idempotent_replay": bindRes.Replay,
	})
}

func stageAndBindLegacyUploadItem(
	cfg config.Config,
	kb adminstore.KnowledgeBaseItem,
	lifecycleStore adminDocumentLifecycleStore,
	root string,
	header *multipart.FileHeader,
	r *http.Request,
	logger *slog.Logger,
) (map[string]interface{}, map[string]interface{}, bool) {
	originalName := ""
	if header != nil {
		originalName = header.Filename
	}
	skip := func(reason string) (map[string]interface{}, map[string]interface{}, bool) {
		return nil, map[string]interface{}{"name": originalName, "reason": reason}, false
	}

	filename := sanitizeDocumentRelativeName(originalName)
	if filename == "" {
		return skip("文件名无效")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if _, ok := supportedDocumentExts[ext]; !ok {
		return skip("不支持的文件类型")
	}
	if header == nil {
		return skip("文件名无效")
	}

	src, err := header.Open()
	if err != nil {
		return skip(err.Error())
	}
	defer src.Close()

	principalID := resolveDocumentOperatorID(r, "kb:write")
	artifact, stageErr := WriteStagedUploadFile(root, kb, filename, principalID, "", src)
	if stageErr != nil {
		return skip(stageErr.Error())
	}

	if _, createErr := lifecycleStore.CreateDocumentStaging(r.Context(), adminstore.DocumentStagingCreateRequest{
		StagingID:          artifact.Manifest.StagingID,
		KBID:               kb.ID,
		TenantID:           kb.TenantID,
		ProjectID:          kb.ProjectID,
		PrincipalID:        principalID,
		RequestFingerprint: artifact.Manifest.RequestFingerprint,
		OriginalName:       filename,
		StagedRelPath:      artifact.StagedRelPath,
		Size:               artifact.Manifest.Size,
		SHA256:             artifact.Manifest.SHA256,
	}); createErr != nil {
		logger.Error("create staging row failed (leaving staging files for discovery)", "staging_id", artifact.Manifest.StagingID, "error", createErr.Error())
		return nil, nil, true
	}

	var mimeTypePtr *string
	if mimeType := mime.TypeByExtension(ext); strings.TrimSpace(mimeType) != "" {
		mimeTypePtr = &mimeType
	}
	bindRes, bindErr := lifecycleStore.BindStagedDocument(r.Context(), adminstore.DocumentBindRequest{
		StagingID:          artifact.Manifest.StagingID,
		DocID:              scope.NewUUID(),
		KBID:               kb.ID,
		TenantID:           kb.TenantID,
		ProjectID:          kb.ProjectID,
		Name:               filename,
		RelativePath:       filename,
		SourceType:         adminstore.DocumentSourceTypeUpload,
		MimeType:           mimeTypePtr,
		Size:               artifact.Manifest.Size,
		SHA256:             artifact.Manifest.SHA256,
		RequestFingerprint: artifact.Manifest.RequestFingerprint,
		PrincipalID:        principalID,
		TraceID:            optionalStringHeader(r, traceHeader),
		MaterializeTarget: func(ctx context.Context) (string, func(), error) {
			finalRel, createdPath, matErr := materializeExclusiveDocumentFile(
				root, artifact.PayloadPath, filename, artifact.Manifest.Size, artifact.Manifest.SHA256, ".mat-",
			)
			if matErr != nil {
				return "", nil, matErr
			}
			contentType := ""
			if mimeTypePtr != nil {
				contentType = *mimeTypePtr
			}
			remoteCleanup, objErr := uploadDocumentFileToObjectStorageIfConfigured(
				ctx, cfg, asAdminConfigStore(lifecycleStore), kb, finalRel, createdPath, contentType,
			)
			if objErr != nil {
				if createdPath != "" {
					_ = os.Remove(createdPath)
				}
				return "", nil, objErr
			}
			cleanup := func() {
				if remoteCleanup != nil {
					remoteCleanup()
				}
				if createdPath != "" {
					_ = os.Remove(createdPath)
				}
			}
			return finalRel, cleanup, nil
		},
	})
	if bindErr != nil {
		if errors.Is(bindErr, adminstore.ErrDocumentDuplicate) {
			return skip("相同内容已存在于该知识库")
		}
		if errors.Is(bindErr, adminstore.ErrStagingNotBindable) {
			return skip("暂存记录不可绑定")
		}
		logger.Error("bind staged document failed (leaving staging files)", "staging_id", artifact.Manifest.StagingID, "error", bindErr.Error())
		return nil, nil, true
	}

	return documentRegistryItemResponse(cfg, kb, bindRes.Document), nil, false
}

func saveUploadedDocument(
	cfg config.Config,
	kb adminstore.KnowledgeBaseItem,
	docStore adminDocumentStore,
	root string,
	header *multipart.FileHeader,
	r *http.Request,
	logger *slog.Logger,
) (map[string]interface{}, map[string]interface{}) {
	originalName := ""
	if header != nil {
		originalName = header.Filename
	}
	skip := func(reason string) (map[string]interface{}, map[string]interface{}) {
		return nil, map[string]interface{}{"name": originalName, "reason": reason}
	}

	filename := sanitizeDocumentRelativeName(originalName)
	if filename == "" {
		return skip("文件名无效")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if _, ok := supportedDocumentExts[ext]; !ok {
		return skip("不支持的文件类型")
	}
	if header == nil {
		return skip("文件名无效")
	}

	src, err := header.Open()
	if err != nil {
		return skip(err.Error())
	}
	defer src.Close()

	tempPath := filepath.Join(root, ".legacy-"+scope.NewUUID()+".tmp")
	defer func() {
		_ = os.Remove(tempPath)
	}()
	dst, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return skip(err.Error())
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(dst, io.TeeReader(src, hasher))
	closeErr := dst.Close()
	if copyErr != nil {
		return skip(copyErr.Error())
	}
	if closeErr != nil {
		return skip(closeErr.Error())
	}
	shaHex := hex.EncodeToString(hasher.Sum(nil))

	finalName, createdTargetPath, matErr := materializeExclusiveDocumentFile(root, tempPath, filename, written, shaHex, ".mat-")
	if matErr != nil {
		return skip(matErr.Error())
	}

	docID := scope.NewUUID()
	var mimeTypePtr *string
	contentType := ""
	if mimeType := mime.TypeByExtension(ext); strings.TrimSpace(mimeType) != "" {
		mimeTypePtr = &mimeType
		contentType = mimeType
	}
	remoteCleanup, objErr := uploadDocumentFileToObjectStorageIfConfigured(
		r.Context(), cfg, asAdminConfigStore(docStore), kb, finalName, createdTargetPath, contentType,
	)
	if objErr != nil {
		if createdTargetPath != "" {
			_ = os.Remove(createdTargetPath)
		}
		logger.Warn("upload document to object storage failed", "kb_id", kb.ID, "name", finalName, "error", objErr.Error())
		return skip("对象存储写入失败")
	}
	operatorID := resolveDocumentOperatorID(r, "kb:write")
	_, err = docStore.InsertDocument(r.Context(), adminstore.DocumentInsertRequest{
		DocID:        docID,
		KBID:         kb.ID,
		TenantID:     kb.TenantID,
		ProjectID:    kb.ProjectID,
		Name:         finalName,
		RelativePath: finalName,
		SourceType:   adminstore.DocumentSourceTypeUpload,
		MimeType:     mimeTypePtr,
		Size:         written,
		SHA256:       shaHex,
		Version:      1,
		Status:       adminstore.DocumentStatusUploaded,
		CreatedBy:    operatorID,
		UpdatedBy:    operatorID,
	})
	if err != nil {
		if remoteCleanup != nil {
			remoteCleanup()
		}
		if createdTargetPath != "" {
			_ = os.Remove(createdTargetPath)
		}
		if errors.Is(err, adminstore.ErrDocumentDuplicate) {
			return skip("相同内容已存在于该知识库")
		}
		logger.Error("insert document registry row failed", "kb_id", kb.ID, "error", err.Error())
		return skip("文档注册失败")
	}

	return map[string]interface{}{
		"id":            docID,
		"doc_id":        docID,
		"kb_id":         kb.ID,
		"name":          finalName,
		"ext":           ext,
		"size":          written,
		"sha256":        shaHex,
		"relative_path": finalName,
	}, nil
}

// buildNativeDocumentDeleteHandler DELETE /api/documents/{doc_id}（kb:delete，强制 kb 作用域 + Tombstone-First）。
func buildNativeDocumentDeleteHandler(
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	docStore adminDocumentStore,
	graphSvc graphService,
	vectorClient vectorCleanupClient,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if !guard.allowRequest(w, r, "kb:delete") {
			return
		}
		if docStore == nil {
			logger.Error("document registry store unavailable")
			WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		kb, ok := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:delete")
		if !ok {
			return
		}

		docID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/documents/"))
		if !isValidSingleDocID(docID) {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		purgeGraph := parseBoolQuery(r, "purge_graph", true)
		softDelete := parseBoolQuery(r, "soft_delete", true)
		dryRun := parseBoolQuery(r, "dry_run", false)
		verifyAfter := parseBoolQuery(r, "verify_after", true)

		row, err := docStore.GetDocument(r.Context(), docID)
		if errors.Is(err, adminstore.ErrDocumentNotFound) || (err == nil && row.KBID != kb.ID) {
			WriteJSON(w, http.StatusNotFound, "知识库文档不存在", map[string]string{"error_code": scope.CodeKBNotFound})
			return
		}
		if err != nil {
			logger.Error("get document registry row failed", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "删除文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		lifecycleStore, hasLifecycle := asAdminDocumentLifecycleStore(docStore)
		alreadyTombstoned := isDocumentRowTombstoned(row)

		if alreadyTombstoned {
			if dryRun {
				WriteJSON(w, http.StatusNotFound, "知识库文档不存在", map[string]string{"error_code": scope.CodeKBNotFound})
				return
			}
			if softDelete {
				WriteJSON(w, http.StatusOK, "删除完成", map[string]interface{}{
					"doc_id":          docID,
					"kb_id":           kb.ID,
					"dry_run":         false,
					"mode":            deleteModeName(true),
					"already_deleted": true,
					"delete_epoch":    row.DeleteEpoch,
					"file_deleted":    false,
					"file_action":     "none",
					"vector_cleanup": map[string]interface{}{
						"attempted": false,
						"success":   false,
						"retryable": false,
					},
				})
				return
			}
		}

		filePath, pathScopeErr := resolveDocumentPhysicalPath(cfg, kb, row.RelativePath)
		fileExists := false
		if pathScopeErr == nil {
			if info, statErr := os.Stat(filePath); statErr == nil && !info.IsDir() {
				fileExists = true
			}
		}

		beforeActiveDocs, err := registryDocumentTotal(r, docStore, kb.ID)
		if err != nil {
			logger.Error("count active documents failed", "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "删除文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		var beforeGraph *graph.DocumentGraphStats
		var graphPreview *graph.DocumentGraphStats
		if purgeGraph {
			if graphSvc == nil {
				WriteJSON(w, http.StatusServiceUnavailable, "图谱服务不可用", map[string]string{"error_code": "DATABASE_UNAVAILABLE"})
				return
			}
			totals, err := graphSvc.GetDocumentGraphTotalsForKB(r.Context(), kb.ID)
			if err != nil {
				logger.Error("get document graph totals failed", "doc_id", docID, "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "删除文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			beforeGraph = &totals
			preview, err := graphSvc.PreviewDeleteDocumentGraph(r.Context(), docID, kb.ID)
			if err != nil {
				logger.Error("preview delete document graph failed", "doc_id", docID, "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "删除文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			graphPreview = &preview
		}

		if dryRun {
			var afterGraphEstimate map[string]interface{}
			if beforeGraph != nil && graphPreview != nil {
				afterGraphEstimate = map[string]interface{}{
					"documents": maxInt64(beforeGraph.Documents-graphPreview.Documents, 0),
					"chunks":    maxInt64(beforeGraph.Chunks-graphPreview.Chunks, 0),
					"relations": maxInt64(beforeGraph.Relations-graphPreview.Relations, 0),
				}
			}
			WriteJSON(w, http.StatusOK, "删除预览完成", map[string]interface{}{
				"doc_id":  docID,
				"kb_id":   kb.ID,
				"dry_run": true,
				"mode":    deleteModeName(softDelete),
				"candidate_file": map[string]interface{}{
					"exists":        fileExists,
					"name":          row.Name,
					"relative_path": row.RelativePath,
				},
				"graph": graphStatsMap(graphPreview),
				"verification_preview": map[string]interface{}{
					"before_active_documents": beforeActiveDocs,
					"after_active_documents":  maxInt(beforeActiveDocs-boolToInt(true), 0),
					"after_graph_estimate":    afterGraphEstimate,
				},
			})
			return
		}

		deleteEpoch := row.DeleteEpoch
		if hasLifecycle && softDelete {
			tombstonedRow, tombErr := lifecycleStore.TombstoneDocument(r.Context(), adminstore.DocumentTombstoneRequest{
				DocID:      docID,
				KBID:       kb.ID,
				OperatorID: resolveDocumentOperatorID(r, "kb:delete"),
				TraceID:    resolveRequestTraceID(r),
				SoftDelete: true,
			})
			if tombErr != nil {
				logger.Error("tombstone document failed before external moves", "doc_id", docID, "error", tombErr.Error())
				WriteJSON(w, http.StatusServiceUnavailable, "删除文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			deleteEpoch = tombstonedRow.DeleteEpoch
		}

		fileDeleted := false
		fileAction := "none"
		var deletedEntry map[string]interface{}
		if fileExists {
			if softDelete {
				meta, err := softDeleteDocumentFile(cfg, documentTrashInput{
					DocID:        row.DocID,
					KBID:         kb.ID,
					TenantID:     kb.TenantID,
					ProjectID:    kb.ProjectID,
					RelativePath: row.RelativePath,
					SHA256:       row.SHA256,
					DeleteEpoch:  deleteEpoch,
					Name:         row.Name,
					FilePath:     filePath,
					PurgeGraph:   purgeGraph,
					Operator:     currentOperator(r),
				})
				if err != nil {
					logger.Error("soft delete document failed", "doc_id", docID, "error", err.Error())
					WriteJSON(w, http.StatusInternalServerError, "删除文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
					return
				}
				deletedEntry = deletedMetaResponseMap(&meta)
				fileAction = "soft_deleted"
			} else {
				if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
					logger.Error("hard delete document failed", "doc_id", docID, "error", err.Error())
					WriteJSON(w, http.StatusInternalServerError, "删除文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
					return
				}
				deleteDocumentObjectBestEffort(r.Context(), cfg, asAdminConfigStore(docStore), kb, row.RelativePath, logger)
				fileAction = "hard_deleted"
			}
			fileDeleted = true
		} else if !softDelete && alreadyTombstoned {
			if rec, recErr := findDeletedDocumentRecordByID(logger, cfg, docID); recErr == nil && rec != nil && rec.Meta != nil && rec.Meta.KBID == kb.ID {
				cleanupExpiredDeletedItem(logger, rec.MetaPath, rec.Meta.TrashPath)
				fileAction = "hard_deleted"
				fileDeleted = true
			}
			deleteDocumentObjectBestEffort(r.Context(), cfg, asAdminConfigStore(docStore), kb, row.RelativePath, logger)
		} else if !softDelete {
			deleteDocumentObjectBestEffort(r.Context(), cfg, asAdminConfigStore(docStore), kb, row.RelativePath, logger)
		}

		var graphStats *graph.DocumentGraphStats
		if purgeGraph {
			stats, err := graphSvc.DeleteDocumentGraph(r.Context(), docID, kb.ID)
			if err != nil {
				logger.Error("delete document graph failed", "doc_id", docID, "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "删除文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			graphStats = &stats
		}

		if !hasLifecycle || !softDelete {
			if err := docStore.DeleteDocumentRow(r.Context(), docID, kb.ID); err != nil &&
				!errors.Is(err, adminstore.ErrDocumentNotFound) {
				logger.Error("delete document registry row failed", "doc_id", docID, "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "删除文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
		}

		var verification map[string]interface{}
		if verifyAfter {
			afterActiveDocs, err := registryDocumentTotal(r, docStore, kb.ID)
			if err != nil {
				logger.Error("count active documents after delete failed", "error", err.Error())
				WriteJSON(w, http.StatusServiceUnavailable, "删除文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			var afterGraph *graph.DocumentGraphStats
			if purgeGraph {
				stats, err := graphSvc.GetDocumentGraphTotalsForKB(r.Context(), kb.ID)
				if err != nil {
					logger.Error("get document graph totals after delete failed", "error", err.Error())
					WriteJSON(w, http.StatusInternalServerError, "删除文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
					return
				}
				afterGraph = &stats
			}
			deletedCount, err := countDeletedDocuments(logger, cfg, kb.ID)
			if err != nil {
				logger.Error("count deleted documents failed", "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "删除文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			verification = buildDocumentVerification(beforeActiveDocs, afterActiveDocs, deletedCount, beforeGraph, afterGraph)
		}

		cleanupAttempted, cleanupSuccess, cleanupRetryable := requestVectorCleanup(r, vectorClient, logger, docID, kb, cfg)
		if cleanupAttempted && !cleanupSuccess {
			auditVectorCleanupFailed(r, guard, logger, docID, kb)
		}

		WriteJSON(w, http.StatusOK, "删除完成", map[string]interface{}{
			"doc_id":        docID,
			"kb_id":         kb.ID,
			"dry_run":       false,
			"mode":          deleteModeName(softDelete),
			"delete_epoch":  deleteEpoch,
			"file_deleted":  fileDeleted,
			"file_action":   fileAction,
			"deleted_entry": deletedEntry,
			"graph":         graphStatsMap(graphStats),
			"verification":  verification,
			"vector_cleanup": map[string]interface{}{
				"attempted": cleanupAttempted,
				"success":   cleanupSuccess,
				"retryable": cleanupRetryable,
			},
		})
	})
}

// buildNativeDocumentsClearHandler DELETE /api/documents（kb:delete，强制 kb 作用域 + Tombstone-First）。
func buildNativeDocumentsClearHandler(
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	docStore adminDocumentStore,
	graphSvc graphService,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if !guard.allowRequest(w, r, "kb:delete") {
			return
		}
		if docStore == nil {
			logger.Error("document registry store unavailable")
			WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		kb, ok := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:delete")
		if !ok {
			return
		}

		purgeGraph := parseBoolQuery(r, "purge_graph", true)
		softDelete := parseBoolQuery(r, "soft_delete", true)
		dryRun := parseBoolQuery(r, "dry_run", false)
		verifyAfter := parseBoolQuery(r, "verify_after", true)

		rows, err := listAllRegistryRows(r, docStore, kb.ID)
		if err != nil {
			logger.Error("collect kb documents failed", "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "清空知识库失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		beforeActiveDocs := len(rows)

		var beforeGraph *graph.DocumentGraphStats
		var graphPreview *graph.DocumentGraphStats
		if purgeGraph {
			if graphSvc == nil {
				WriteJSON(w, http.StatusServiceUnavailable, "图谱服务不可用", map[string]string{"error_code": "DATABASE_UNAVAILABLE"})
				return
			}
			totals, err := graphSvc.GetDocumentGraphTotalsForKB(r.Context(), kb.ID)
			if err != nil {
				logger.Error("get document graph totals failed", "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "清空知识库失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			beforeGraph = &totals
			preview, err := graphSvc.PreviewClearDocumentGraph(r.Context(), kb.ID)
			if err != nil {
				logger.Error("preview clear document graph failed", "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "清空知识库失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			graphPreview = &preview
		}

		if dryRun {
			namesPreview := make([]string, 0, minInt(len(rows), documentDryRunPreviewLimit))
			for _, row := range rows[:minInt(len(rows), documentDryRunPreviewLimit)] {
				namesPreview = append(namesPreview, row.Name)
			}
			WriteJSON(w, http.StatusOK, "清空预览完成", map[string]interface{}{
				"dry_run":                 true,
				"kb_id":                   kb.ID,
				"mode":                    deleteModeName(softDelete),
				"candidate_files":         beforeActiveDocs,
				"candidate_names_preview": namesPreview,
				"graph":                   graphStatsMap(graphPreview),
			})
			return
		}

		lifecycleStore, hasLifecycle := asAdminDocumentLifecycleStore(docStore)
		removedFiles := 0
		removedErrors := make([]string, 0)
		deletedEntries := make([]map[string]interface{}, 0)
		operatorID := resolveDocumentOperatorID(r, "kb:delete")
		traceID := resolveRequestTraceID(r)

		for _, row := range rows {
			deleteEpoch := row.DeleteEpoch
			if hasLifecycle && softDelete {
				tombRow, tombErr := lifecycleStore.TombstoneDocument(r.Context(), adminstore.DocumentTombstoneRequest{
					DocID:      row.DocID,
					KBID:       kb.ID,
					OperatorID: operatorID,
					TraceID:    traceID,
					SoftDelete: true,
				})
				if tombErr != nil {
					removedErrors = append(removedErrors, fmt.Sprintf("%s: tombstone: %v", row.Name, tombErr))
					logger.Warn("tombstone document during clear failed", "doc_id", row.DocID, "error", tombErr.Error())
					continue
				}
				deleteEpoch = tombRow.DeleteEpoch
			}

			filePath, pathScopeErr := resolveDocumentPhysicalPath(cfg, kb, row.RelativePath)
			fileExists := false
			if pathScopeErr == nil {
				if info, statErr := os.Stat(filePath); statErr == nil && !info.IsDir() {
					fileExists = true
				}
			}
			if fileExists && softDelete {
				meta, delErr := softDeleteDocumentFile(cfg, documentTrashInput{
					DocID:        row.DocID,
					KBID:         kb.ID,
					TenantID:     kb.TenantID,
					ProjectID:    kb.ProjectID,
					RelativePath: row.RelativePath,
					SHA256:       row.SHA256,
					DeleteEpoch:  deleteEpoch,
					Name:         row.Name,
					FilePath:     filePath,
					PurgeGraph:   purgeGraph,
					Operator:     currentOperator(r),
				})
				if delErr != nil {
					removedErrors = append(removedErrors, fmt.Sprintf("%s: %v", row.Name, delErr))
					logger.Warn("soft delete document during clear failed", "doc_id", row.DocID, "error", delErr.Error())
					continue
				}
				deletedEntries = append(deletedEntries, deletedMetaResponseMap(&meta))
				removedFiles++
			} else if fileExists {
				if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
					removedErrors = append(removedErrors, fmt.Sprintf("%s: %v", row.Name, err))
					logger.Warn("hard delete document during clear failed", "doc_id", row.DocID, "error", err.Error())
					continue
				}
				deleteDocumentObjectBestEffort(r.Context(), cfg, asAdminConfigStore(docStore), kb, row.RelativePath, logger)
				removedFiles++
			} else {
				if !softDelete {
					deleteDocumentObjectBestEffort(r.Context(), cfg, asAdminConfigStore(docStore), kb, row.RelativePath, logger)
				}
				removedFiles++
			}
			if !hasLifecycle || !softDelete {
				if err := docStore.DeleteDocumentRow(r.Context(), row.DocID, kb.ID); err != nil &&
					!errors.Is(err, adminstore.ErrDocumentNotFound) {
					removedErrors = append(removedErrors, fmt.Sprintf("%s: registry: %v", row.Name, err))
					logger.Warn("delete document registry row during clear failed", "doc_id", row.DocID, "error", err.Error())
				}
			}
		}

		var graphStats *graph.DocumentGraphStats
		if purgeGraph {
			stats, err := graphSvc.ClearDocumentGraph(r.Context(), kb.ID)
			if err != nil {
				logger.Error("clear document graph failed", "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "清空知识库失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			graphStats = &stats
		}

		var verification map[string]interface{}
		if verifyAfter {
			afterActiveDocs, err := registryDocumentTotal(r, docStore, kb.ID)
			if err != nil {
				logger.Error("count active documents after clear failed", "error", err.Error())
				WriteJSON(w, http.StatusServiceUnavailable, "清空知识库失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			var afterGraph *graph.DocumentGraphStats
			if purgeGraph {
				stats, err := graphSvc.GetDocumentGraphTotalsForKB(r.Context(), kb.ID)
				if err != nil {
					logger.Error("get document graph totals after clear failed", "error", err.Error())
					WriteJSON(w, http.StatusInternalServerError, "清空知识库失败", map[string]string{"error_code": "INTERNAL_ERROR"})
					return
				}
				afterGraph = &stats
			}
			deletedCount, err := countDeletedDocuments(logger, cfg, kb.ID)
			if err != nil {
				logger.Error("count deleted documents after clear failed", "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "清空知识库失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			verification = buildDocumentVerification(beforeActiveDocs, afterActiveDocs, deletedCount, beforeGraph, afterGraph)
		}

		WriteJSON(w, http.StatusOK, "知识库已清空", map[string]interface{}{
			"kb_id":              kb.ID,
			"dry_run":            false,
			"mode":               deleteModeName(softDelete),
			"removed_files":      removedFiles,
			"failed_files":       len(removedErrors),
			"errors_preview":     removedErrors[:minInt(len(removedErrors), documentDryRunPreviewLimit)],
			"soft_deleted_files": len(deletedEntries),
			"graph":              graphStatsMap(graphStats),
			"verification":       verification,
		})
	})
}

// buildNativeDocumentRestoreHandler POST /api/documents/{doc_id}/restore（kb:write，排他落盘 + size/SHA-256 校验）。
func buildNativeDocumentRestoreHandler(
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	docStore adminDocumentStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if !guard.allowRequest(w, r, "kb:write") {
			return
		}
		if docStore == nil {
			logger.Error("document registry store unavailable")
			WriteJSON(w, http.StatusServiceUnavailable, "文档数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		kb, ok := resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:write")
		if !ok {
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/restore") {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		docID := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/documents/"), "/restore"))
		if !isValidSingleDocID(docID) {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		verifyAfter := parseBoolQuery(r, "verify_after", true)
		record, err := findDeletedDocumentRecordByID(logger, cfg, docID)
		if err != nil {
			logger.Error("find deleted document failed", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
			return
		}
		if record == nil || record.Meta == nil || record.Meta.KBID != kb.ID {
			WriteJSON(w, http.StatusNotFound, "回收站中未找到该文档", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		meta := record.Meta

		trashPath := filepath.Clean(strings.TrimSpace(meta.TrashPath))
		if trashPath == "" {
			WriteJSON(w, http.StatusNotFound, "回收站文件已不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		if _, err := os.Stat(trashPath); err != nil {
			if os.IsNotExist(err) {
				WriteJSON(w, http.StatusNotFound, "回收站文件已不存在", map[string]string{"error_code": "NOT_FOUND"})
				return
			}
			logger.Error("stat trash file failed", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
			return
		}

		relativePath := strings.TrimSpace(meta.RelativePath)
		if relativePath == "" {
			relativePath = sanitizeDocumentRelativeName(meta.Name)
		}
		if _, scopeErr := resolveDocumentPhysicalPath(cfg, kb, relativePath); scopeErr != nil {
			writeScopeError(w, scopeErr)
			return
		}

		beforeActiveDocs, err := registryDocumentTotal(r, docStore, kb.ID)
		if err != nil {
			logger.Error("count active documents before restore failed", "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "恢复文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		shaHex, size, err := hashFileContents(trashPath)
		if err != nil {
			logger.Error("hash trash file failed", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
			return
		}

		lifecycleStore, hasLifecycle := asAdminDocumentLifecycleStore(docStore)
		if hasLifecycle {
			row, rowErr := docStore.GetDocument(r.Context(), docID)
			if errors.Is(rowErr, adminstore.ErrDocumentNotFound) || (rowErr == nil && row.KBID != kb.ID) {
				WriteJSON(w, http.StatusNotFound, "回收站中未找到该文档", map[string]string{"error_code": "NOT_FOUND"})
				return
			}
			if rowErr != nil {
				logger.Error("load tombstoned document for restore failed", "doc_id", docID, "error", rowErr.Error())
				WriteJSON(w, http.StatusServiceUnavailable, "恢复文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			if !isDocumentRowTombstoned(row) {
				WriteJSON(w, http.StatusConflict, "文档未处于已删除状态", map[string]string{"error_code": "DOCUMENT_NOT_DELETED"})
				return
			}
			if !strings.EqualFold(shaHex, strings.TrimSpace(row.SHA256)) || size != row.Size {
				logger.Warn("trash file integrity mismatch before restore", "doc_id", docID, "expected_size", row.Size, "actual_size", size)
				WriteJSON(w, http.StatusServiceUnavailable, "回收站文件完整性校验失败", map[string]string{"error_code": "DOCUMENT_INTEGRITY_ERROR"})
				return
			}

			kbRoot, rootErr := ensureKBDocumentRoot(cfg, kb)
			if rootErr != nil {
				writeScopeError(w, rootErr)
				return
			}

			finalRelative, exclusivelyCreatedRestorePath, matErr := materializeExclusiveDocumentFile(
				kbRoot, trashPath, relativePath, size, shaHex, ".restore-",
			)
			if matErr != nil {
				logger.Error("exclusive restore materialization failed", "doc_id", docID, "error", matErr.Error())
				WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}

			var mimeTypePtr *string
			if mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(finalRelative))); strings.TrimSpace(mimeType) != "" {
				mimeTypePtr = &mimeType
			}
			restoredRow, restErr := lifecycleStore.RestoreTombstonedDocument(r.Context(), adminstore.DocumentRestoreRequest{
				DocID:        docID,
				KBID:         kb.ID,
				Name:         filepath.Base(finalRelative),
				RelativePath: finalRelative,
				MimeType:     mimeTypePtr,
				Size:         size,
				SHA256:       shaHex,
				OperatorID:   resolveDocumentOperatorID(r, "kb:write"),
				TraceID:      resolveRequestTraceID(r),
			})
			if restErr != nil {
				if exclusivelyCreatedRestorePath != "" {
					_ = os.Remove(exclusivelyCreatedRestorePath)
				}
				if errors.Is(restErr, adminstore.ErrDocumentNotDeleted) {
					WriteJSON(w, http.StatusConflict, "文档未处于已删除状态", map[string]string{"error_code": "DOCUMENT_NOT_DELETED"})
					return
				}
				logger.Error("restore tombstoned document tx failed", "doc_id", docID, "error", restErr.Error())
				WriteJSON(w, http.StatusServiceUnavailable, "恢复文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}

			_ = os.Remove(trashPath)
			_ = os.Remove(record.MetaPath)

			var verification map[string]interface{}
			if verifyAfter {
				afterActiveDocs, err := registryDocumentTotal(r, docStore, kb.ID)
				if err != nil {
					logger.Error("count active documents after restore failed", "error", err.Error())
					WriteJSON(w, http.StatusServiceUnavailable, "恢复文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
					return
				}
				deletedCount, err := countDeletedDocuments(logger, cfg, kb.ID)
				if err != nil {
					logger.Error("count deleted documents after restore failed", "error", err.Error())
					WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
					return
				}
				verification = buildDocumentVerification(beforeActiveDocs, afterActiveDocs, deletedCount, nil, nil)
			}

			WriteJSON(w, http.StatusOK, "恢复完成", map[string]interface{}{
				"doc_id":          docID,
				"original_doc_id": docID,
				"kb_id":           kb.ID,
				"restored_name":   filepath.Base(finalRelative),
				"relative_path":   finalRelative,
				"version":         restoredRow.Version,
				"delete_epoch":    restoredRow.DeleteEpoch,
				"graph_restored":  false,
				"note":            "仅恢复文档文件，图谱需重新构建",
				"verification":    verification,
			})
			return
		}

		// Legacy non-lifecycle fallback for fakeAdminDocumentStore unit fixtures.
		kbRoot, rootErr := ensureKBDocumentRoot(cfg, kb)
		if rootErr != nil {
			writeScopeError(w, rootErr)
			return
		}
		finalRelative, createdTargetPath, matErr := materializeExclusiveDocumentFile(kbRoot, trashPath, relativePath, size, shaHex, ".restore-")
		if matErr != nil {
			logger.Error("legacy restore materialization failed", "doc_id", docID, "error", matErr.Error())
			WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
			return
		}

		if err := docStore.DeleteDocumentRow(r.Context(), docID, kb.ID); err != nil &&
			!errors.Is(err, adminstore.ErrDocumentNotFound) {
			if createdTargetPath != "" {
				_ = os.Remove(createdTargetPath)
			}
			logger.Error("clear stale registry row before restore failed", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
			return
		}
		var mimeTypePtr *string
		if mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(finalRelative))); strings.TrimSpace(mimeType) != "" {
			mimeTypePtr = &mimeType
		}
		operatorID := resolveDocumentOperatorID(r, "kb:write")
		if _, err := docStore.InsertDocument(r.Context(), adminstore.DocumentInsertRequest{
			DocID:        docID,
			KBID:         kb.ID,
			TenantID:     kb.TenantID,
			ProjectID:    kb.ProjectID,
			Name:         filepath.Base(finalRelative),
			RelativePath: finalRelative,
			SourceType:   adminstore.DocumentSourceTypeUpload,
			MimeType:     mimeTypePtr,
			Size:         size,
			SHA256:       shaHex,
			Version:      1,
			Status:       adminstore.DocumentStatusUploaded,
			CreatedBy:    operatorID,
			UpdatedBy:    operatorID,
		}); err != nil {
			if createdTargetPath != "" {
				_ = os.Remove(createdTargetPath)
			}
			logger.Error("reinsert document registry row failed", "doc_id", docID, "error", err.Error())
			WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
			return
		}

		_ = os.Remove(trashPath)
		_ = os.Remove(record.MetaPath)

		var verification map[string]interface{}
		if verifyAfter {
			afterActiveDocs, err := registryDocumentTotal(r, docStore, kb.ID)
			if err != nil {
				logger.Error("count active documents after restore failed", "error", err.Error())
				WriteJSON(w, http.StatusServiceUnavailable, "恢复文档失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			deletedCount, err := countDeletedDocuments(logger, cfg, kb.ID)
			if err != nil {
				logger.Error("count deleted documents after restore failed", "error", err.Error())
				WriteJSON(w, http.StatusInternalServerError, "恢复文档失败", map[string]string{"error_code": "INTERNAL_ERROR"})
				return
			}
			verification = buildDocumentVerification(beforeActiveDocs, afterActiveDocs, deletedCount, nil, nil)
		}

		WriteJSON(w, http.StatusOK, "恢复完成", map[string]interface{}{
			"doc_id":          docID,
			"original_doc_id": docID,
			"kb_id":           kb.ID,
			"restored_name":   filepath.Base(finalRelative),
			"relative_path":   finalRelative,
			"graph_restored":  false,
			"note":            "仅恢复文档文件，图谱需重新构建",
			"verification":    verification,
		})
	})
}

func listDeletedDocumentItems(logger *slog.Logger, cfg config.Config, kbID string) ([]map[string]interface{}, error) {
	trashDir, err := ensureTrashDir(cfg)
	if err != nil {
		return nil, err
	}
	metaFiles, err := collectDeletedMetaFiles(trashDir)
	if err != nil {
		return nil, err
	}

	nowMS := time.Now().UnixMilli()
	items := make([]map[string]interface{}, 0, len(metaFiles))
	for _, metaPath := range metaFiles {
		meta, err := loadDeletedDocumentMeta(metaPath)
		if err != nil {
			logger.Warn("load deleted document meta failed", "meta_path", metaPath, "error", err.Error())
			continue
		}
		if meta.DocID == "" {
			continue
		}
		if strings.TrimSpace(kbID) != "" && meta.KBID != kbID {
			continue
		}
		if meta.ExpiresAt > 0 && meta.ExpiresAt <= nowMS {
			cleanupExpiredDeletedItem(logger, metaPath, meta.TrashPath)
			continue
		}
		if strings.TrimSpace(meta.TrashPath) == "" {
			continue
		}
		if _, err := os.Stat(meta.TrashPath); err != nil {
			if os.IsNotExist(err) {
				_ = os.Remove(metaPath)
				continue
			}
			return nil, err
		}

		var remainingMS interface{}
		if meta.ExpiresAt > 0 {
			remaining := meta.ExpiresAt - nowMS
			if remaining < 0 {
				remaining = 0
			}
			remainingMS = remaining
		}

		entry := map[string]interface{}{
			"doc_id":        meta.DocID,
			"kb_id":         meta.KBID,
			"name":          firstNonEmpty(meta.Name, filepath.Base(meta.TrashPath)),
			"ext":           firstNonEmpty(meta.Ext, strings.ToLower(filepath.Ext(meta.TrashPath))),
			"size":          meta.Size,
			"relative_path": meta.RelativePath,
			"deleted_at":    meta.DeletedAt,
			"expires_at":    meta.ExpiresAt,
			"remaining_ms":  remainingMS,
			"purge_graph":   deletedMetaPurgeGraph(meta),
			"operator":      meta.Operator,
		}
		if meta.DeleteEpoch > 0 {
			entry["delete_epoch"] = meta.DeleteEpoch
		}
		items = append(items, entry)
	}

	sort.Slice(items, func(i, j int) bool {
		left, _ := items[i]["deleted_at"].(int64)
		right, _ := items[j]["deleted_at"].(int64)
		return left > right
	})
	return items, nil
}

func ensureTrashDir(cfg config.Config) (string, error) {
	primary, err := ensureDir(cfg.DocumentStoragePath)
	if err != nil {
		return "", err
	}
	trashDir := filepath.Join(primary, documentsSoftDeleteDirName)
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return "", err
	}
	return trashDir, nil
}

func ensureDir(path string) (string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(path))
	if err := os.MkdirAll(cleaned, 0o755); err != nil {
		return "", err
	}
	return cleaned, nil
}

func collectDeletedMetaFiles(trashDir string) ([]string, error) {
	files := make([]string, 0)
	err := filepath.WalkDir(trashDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), documentsSoftDeleteMetaExt) {
			files = append(files, filepath.Clean(path))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func loadDeletedDocumentMeta(metaPath string) (*deletedDocumentMeta, error) {
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, err
	}
	var meta deletedDocumentMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, err
	}
	if meta.TrashPath != "" {
		meta.TrashPath = filepath.Clean(meta.TrashPath)
	}
	if meta.OriginalPath != "" {
		meta.OriginalPath = filepath.Clean(meta.OriginalPath)
	}
	return &meta, nil
}

func cleanupExpiredDeletedItem(logger *slog.Logger, metaPath string, trashPath string) {
	if strings.TrimSpace(trashPath) != "" {
		if err := os.Remove(trashPath); err != nil && !os.IsNotExist(err) {
			logger.Warn("remove expired trash file failed", "trash_path", trashPath, "error", err.Error())
		}
	}
	if err := os.Remove(metaPath); err != nil && !os.IsNotExist(err) {
		logger.Warn("remove expired trash meta failed", "meta_path", metaPath, "error", err.Error())
	}
}

func firstNonEmpty(value string, fallback string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed != "" {
		return trimmed
	}
	return fallback
}

func deletedMetaPurgeGraph(meta *deletedDocumentMeta) bool {
	if meta == nil || meta.PurgeGraph == nil {
		return true
	}
	return *meta.PurgeGraph
}

func deletedMetaResponseMap(meta *deletedDocumentMeta) map[string]interface{} {
	if meta == nil {
		return nil
	}
	item := map[string]interface{}{
		"doc_id":        meta.DocID,
		"kb_id":         meta.KBID,
		"name":          firstNonEmpty(meta.Name, filepath.Base(meta.TrashPath)),
		"ext":           firstNonEmpty(meta.Ext, strings.ToLower(filepath.Ext(meta.TrashPath))),
		"size":          meta.Size,
		"relative_path": meta.RelativePath,
		"deleted_at":    meta.DeletedAt,
		"expires_at":    meta.ExpiresAt,
		"purge_graph":   deletedMetaPurgeGraph(meta),
		"operator":      meta.Operator,
	}
	if meta.DeleteEpoch > 0 {
		item["delete_epoch"] = meta.DeleteEpoch
	}
	if strings.TrimSpace(meta.SHA256) != "" {
		item["sha256"] = meta.SHA256
	}
	return item
}

func renameDocumentWithStamp(filename string, stamp int64) string {
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	return stem + "_" + strconv.FormatInt(stamp, 10) + ext
}

func renameDocumentWithStampIndex(filename string, stamp int64, idx int) string {
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	return stem + "_" + strconv.FormatInt(stamp, 10) + "_" + strconv.Itoa(idx) + ext
}

func parseBoolQuery(r *http.Request, key string, fallback bool) bool {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func registryDocumentTotal(r *http.Request, docStore adminDocumentStore, kbID string) (int, error) {
	result, err := docStore.ListDocumentsByKB(r.Context(), adminstore.DocumentListQuery{KBID: kbID, Page: 1, PageSize: 1})
	if err != nil {
		return 0, err
	}
	return result.Total, nil
}

func listAllRegistryRows(r *http.Request, docStore adminDocumentStore, kbID string) ([]adminstore.DocumentRegistryItem, error) {
	rows := make([]adminstore.DocumentRegistryItem, 0)
	page := 1
	for {
		result, err := docStore.ListDocumentsByKB(r.Context(), adminstore.DocumentListQuery{
			KBID:     kbID,
			Page:     page,
			PageSize: 500,
		})
		if err != nil {
			return nil, err
		}
		for _, item := range result.Items {
			if !isDocumentRowTombstoned(item) {
				rows = append(rows, item)
			}
		}
		if len(result.Items) == 0 || len(rows) >= result.Total {
			break
		}
		page++
	}
	return rows, nil
}

func countDeletedDocuments(logger *slog.Logger, cfg config.Config, kbID string) (int, error) {
	items, err := listDeletedDocumentItems(logger, cfg, kbID)
	if err != nil {
		return 0, err
	}
	return len(items), nil
}

func findDeletedDocumentRecordByID(logger *slog.Logger, cfg config.Config, docID string) (*deletedDocumentRecord, error) {
	trashDir, err := ensureTrashDir(cfg)
	if err != nil {
		return nil, err
	}
	metaFiles, err := collectDeletedMetaFiles(trashDir)
	if err != nil {
		return nil, err
	}
	nowMS := time.Now().UnixMilli()
	for _, metaPath := range metaFiles {
		meta, err := loadDeletedDocumentMeta(metaPath)
		if err != nil {
			logger.Warn("load deleted document meta failed", "meta_path", metaPath, "error", err.Error())
			continue
		}
		if meta == nil || strings.TrimSpace(meta.DocID) != docID {
			continue
		}
		if meta.ExpiresAt > 0 && meta.ExpiresAt <= nowMS {
			cleanupExpiredDeletedItem(logger, metaPath, meta.TrashPath)
			continue
		}
		return &deletedDocumentRecord{Meta: meta, MetaPath: metaPath}, nil
	}
	return nil, nil
}

func softDeleteDocumentFile(cfg config.Config, input documentTrashInput) (deletedDocumentMeta, error) {
	info, err := os.Stat(input.FilePath)
	if err != nil {
		return deletedDocumentMeta{}, err
	}
	trashDir, err := ensureTrashDir(cfg)
	if err != nil {
		return deletedDocumentMeta{}, err
	}
	deletedAt := time.Now().UnixMilli()
	expiresAt := deletedAt + int64(softDeleteRetentionDays())*24*60*60*1000
	suffix := strings.ToLower(filepath.Ext(input.FilePath))
	trashPath := filepath.Join(trashDir, fmt.Sprintf("%s_%d%s", input.DocID, deletedAt, suffix))
	for idx := 1; ; idx++ {
		if _, err := os.Stat(trashPath); os.IsNotExist(err) {
			break
		}
		trashPath = filepath.Join(trashDir, fmt.Sprintf("%s_%d_%d%s", input.DocID, deletedAt, idx, suffix))
	}
	metaPath := trashPath + documentsSoftDeleteMetaExt
	if err := os.Rename(input.FilePath, trashPath); err != nil {
		return deletedDocumentMeta{}, err
	}

	meta := deletedDocumentMeta{
		DocID:        input.DocID,
		KBID:         input.KBID,
		TenantID:     input.TenantID,
		ProjectID:    input.ProjectID,
		RelativePath: input.RelativePath,
		SHA256:       input.SHA256,
		DeleteEpoch:  input.DeleteEpoch,
		Name:         firstNonEmpty(input.Name, filepath.Base(input.FilePath)),
		Ext:          suffix,
		Size:         info.Size(),
		OriginalPath: filepath.Clean(input.FilePath),
		TrashPath:    filepath.Clean(trashPath),
		DeletedAt:    deletedAt,
		ExpiresAt:    expiresAt,
		PurgeGraph:   boolPtr(input.PurgeGraph),
	}
	if strings.TrimSpace(input.Operator) != "" {
		meta.Operator = input.Operator
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		_ = os.Rename(trashPath, input.FilePath)
		return deletedDocumentMeta{}, err
	}
	if err := os.WriteFile(metaPath, raw, 0o644); err != nil {
		_ = os.Rename(trashPath, input.FilePath)
		return deletedDocumentMeta{}, err
	}
	return meta, nil
}

func softDeleteRetentionDays() int {
	raw := strings.TrimSpace(os.Getenv("DOC_SOFT_DELETE_RETENTION_DAYS"))
	if raw == "" {
		return defaultSoftDeleteRetention
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return defaultSoftDeleteRetention
	}
	return value
}

func hashFileContents(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hasher := sha256.New()
	size, err := io.Copy(hasher, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), size, nil
}

func buildDocumentVerification(
	beforeActiveDocs int,
	afterActiveDocs int,
	deletedDocuments int,
	beforeGraph *graph.DocumentGraphStats,
	afterGraph *graph.DocumentGraphStats,
) map[string]interface{} {
	checks := map[string]interface{}{
		"active_documents_non_increase": afterActiveDocs <= beforeActiveDocs,
		"active_documents_delta":        afterActiveDocs - beforeActiveDocs,
	}
	if beforeGraph != nil && afterGraph != nil {
		checks["graph_documents_non_increase"] = afterGraph.Documents <= beforeGraph.Documents
		checks["graph_documents_delta"] = afterGraph.Documents - beforeGraph.Documents
		checks["graph_chunks_non_increase"] = afterGraph.Chunks <= beforeGraph.Chunks
		checks["graph_chunks_delta"] = afterGraph.Chunks - beforeGraph.Chunks
		checks["graph_relations_non_increase"] = afterGraph.Relations <= beforeGraph.Relations
		checks["graph_relations_delta"] = afterGraph.Relations - beforeGraph.Relations
	}
	return map[string]interface{}{
		"before": map[string]interface{}{
			"active_documents": beforeActiveDocs,
			"graph":            graphStatsMap(beforeGraph),
		},
		"after": map[string]interface{}{
			"active_documents":  afterActiveDocs,
			"deleted_documents": deletedDocuments,
			"graph":             graphStatsMap(afterGraph),
		},
		"checks": checks,
	}
}

func graphStatsMap(stats *graph.DocumentGraphStats) map[string]interface{} {
	if stats == nil {
		return nil
	}
	result := map[string]interface{}{
		"documents":       stats.Documents,
		"chunks":          stats.Chunks,
		"relations":       stats.Relations,
		"orphan_entities": stats.OrphanEntities,
	}
	if stats.Entities > 0 {
		result["entities"] = stats.Entities
	}
	return result
}

func hasGraphChanges(stats *graph.DocumentGraphStats) bool {
	if stats == nil {
		return false
	}
	return stats.Documents > 0 || stats.Chunks > 0 || stats.Relations > 0 || stats.OrphanEntities > 0
}

func currentOperator(r *http.Request) string {
	if r == nil {
		return ""
	}
	if value := strings.TrimSpace(r.Header.Get("x-auth-user-email")); value != "" {
		return value
	}
	return strings.TrimSpace(r.Header.Get("x-auth-user-name"))
}

func deleteModeName(softDelete bool) string {
	if softDelete {
		return "soft_delete"
	}
	return "hard_delete"
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}

func maxInt64(left int64, right int64) int64 {
	if left > right {
		return left
	}
	return right
}

func minInt(left int, right int) int {
	if left < right {
		return left
	}
	return right
}

func boolPtr(value bool) *bool {
	v := value
	return &v
}
