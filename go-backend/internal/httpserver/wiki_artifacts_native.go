package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const stage21JSONBodyLimit = 512 * 1024

type stage21WikiStore interface {
	ListWikiPages(ctx context.Context, kbID string) ([]adminstore.WikiPageRecord, error)
	GetWikiPage(ctx context.Context, kbID string, pageUID string) (adminstore.WikiPageRecord, error)
	UpsertWikiPage(ctx context.Context, input adminstore.UpsertWikiPageInput) (adminstore.WikiPageRecord, error)
	SoftDeleteWikiPage(ctx context.Context, kbID string, pageUID string, actorID *int) error
	CompileWikiSnapshot(ctx context.Context, input adminstore.CompileWikiInput) ([]adminstore.WikiPageRecord, error)
	MarkWikiPagesStaleForDoc(ctx context.Context, kbID string, docID string, reason string) (int, error)
}

type stage21ArtifactStore interface {
	CreateArtifact(ctx context.Context, input adminstore.CreateArtifactInput) (adminstore.GeneratedArtifactRecord, error)
	ListArtifacts(ctx context.Context, filter adminstore.ArtifactFilter) ([]adminstore.GeneratedArtifactRecord, error)
	GetArtifact(ctx context.Context, artifactUID string) (adminstore.GeneratedArtifactRecord, error)
	UpdateArtifact(ctx context.Context, artifactUID string, input adminstore.UpdateArtifactInput) (adminstore.GeneratedArtifactRecord, error)
	SoftDeleteArtifact(ctx context.Context, artifactUID string) error
}

type stage21AutomationStore interface {
	CreateAutomation(ctx context.Context, input adminstore.CreateAutomationInput) (adminstore.AIAutomationRecord, error)
	ListAutomations(ctx context.Context, kbID string) ([]adminstore.AIAutomationRecord, error)
	GetAutomation(ctx context.Context, automationUID string) (adminstore.AIAutomationRecord, error)
	UpdateAutomation(ctx context.Context, automationUID string, input adminstore.UpdateAutomationInput) (adminstore.AIAutomationRecord, error)
	SoftDeleteAutomation(ctx context.Context, automationUID string) error
	AcquireAutomationLease(ctx context.Context, automationUID string, workerID string, ttl time.Duration) (int64, error)
	ReleaseAutomationLease(ctx context.Context, automationUID string, workerID string, epoch int64) error
	CreateAutomationRun(ctx context.Context, input adminstore.CreateAutomationRunInput) (adminstore.AutomationRunRecord, string, error)
	ListAutomationRuns(ctx context.Context, automationUID string) ([]adminstore.AutomationRunRecord, error)
	GetAutomationRun(ctx context.Context, runUID string) (adminstore.AutomationRunRecord, error)
	ListPendingApprovalRuns(ctx context.Context, kbID string) ([]adminstore.AutomationRunRecord, error)
	ResolveAutomationRunApproval(ctx context.Context, runUID string, approve bool, actorID int, reason string) (adminstore.AutomationRunRecord, error)
}

type stage21OpsStatusStore interface {
	GetOpsProtocolStatus(ctx context.Context) (adminstore.OpsProtocolStatus, error)
}

type stage21LiveAuthStore interface {
	VerifyPrincipalLiveAuth(ctx context.Context, principalID int, expectedAuthVersion *int64) error
}

var (
	_ stage21WikiStore       = (*adminstore.Client)(nil)
	_ stage21ArtifactStore   = (*adminstore.Client)(nil)
	_ stage21AutomationStore = (*adminstore.Client)(nil)
	_ stage21OpsStatusStore  = (*adminstore.Client)(nil)
)

func asStage21WikiStore(store interface{}) stage21WikiStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(stage21WikiStore)
	return typed
}

func asStage21ArtifactStore(store interface{}) stage21ArtifactStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(stage21ArtifactStore)
	return typed
}

func asStage21AutomationStore(store interface{}) stage21AutomationStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(stage21AutomationStore)
	return typed
}

func asStage21OpsStatusStore(store interface{}) stage21OpsStatusStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(stage21OpsStatusStore)
	return typed
}

func decodeStage21JSON(r *http.Request, dst interface{}) error {
	if r == nil || r.Body == nil {
		return errors.New("request body is required")
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if ct != "" && !strings.HasPrefix(ct, "application/json") {
		return errors.New("content-type must be application/json")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, stage21JSONBodyLimit+1))
	if err != nil {
		return err
	}
	if len(raw) > stage21JSONBodyLimit {
		return errors.New("request body exceeds size limit")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return errors.New("request body is empty")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data after JSON body")
	}
	return nil
}

func decodeStage21OptionalJSON(r *http.Request, dst interface{}) error {
	if r == nil || r.Body == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, stage21JSONBodyLimit+1))
	if err != nil {
		return err
	}
	if len(raw) > stage21JSONBodyLimit {
		return errors.New("request body exceeds size limit")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data after JSON body")
	}
	return nil
}

type stage21Caller struct {
	UserID  int
	Subject string
	IsAdmin bool
}

func resolveStage21Caller(
	w http.ResponseWriter,
	r *http.Request,
	guard businessPermissionGuard,
	rawStore interface{},
	actionOnReject string,
	resourceType string,
) (stage21Caller, bool) {
	opID, opAV, _, ok := resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)
	subject := strings.TrimSpace(r.Header.Get("x-auth-user-name"))
	if !ok || opID == nil || *opID < 1 {
		guard.emitRejectionAudit(r, "qa:ask", actionOnReject, resourceType, "rejected", "UNAUTHORIZED", "missing_or_invalid_caller_attribution", opID, subject, opAV, nil)
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "缺少有效认证信息", map[string]string{"error_code": "UNAUTHORIZED"})
		return stage21Caller{}, false
	}
	if liveStore, okLive := rawStore.(stage21LiveAuthStore); okLive && liveStore != nil {
		if err := liveStore.VerifyPrincipalLiveAuth(r.Context(), *opID, opAV); err != nil {
			if errors.Is(err, adminstore.ErrAuthVersionRevoked) {
				guard.emitRejectionAudit(r, "qa:ask", actionOnReject, resourceType, "rejected", "TOKEN_REVOKED", "principal_auth_version_revoked", opID, subject, opAV, nil)
				w.Header().Set("WWW-Authenticate", "Bearer")
				WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
				return stage21Caller{}, false
			}
			WriteJSON(w, http.StatusServiceUnavailable, "认证服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
			return stage21Caller{}, false
		}
	}
	isAdmin := false
	role := strings.ToLower(strings.TrimSpace(r.Header.Get("x-auth-user-role")))
	if role == "admin" || role == "super_admin" {
		isAdmin = true
	}
	if guard.adminStore != nil && subject != "" {
		if res, err := guard.adminStore.CheckPermission(r.Context(), subject, "config:write", nil); err == nil && res.Allowed {
			isAdmin = true
		}
	}
	return stage21Caller{
		UserID:  *opID,
		Subject: subject,
		IsAdmin: isAdmin,
	}, true
}

func emitStage21Audit(r *http.Request, rawStore interface{}, caller stage21Caller, action, resourceType, resourceID, status string, errMsg *string, details map[string]interface{}, secrets ...string) {
	actorID := caller.UserID
	subject := caller.Subject
	actor := modelAuthContext{
		UserID: actorID,
	}
	actor.Claims.Subject = subject
	actor.AuditMeta = adminstore.ModelAuditContext{
		ActorID:   &actorID,
		Subject:   &subject,
		TraceID:   optionalString(strings.TrimSpace(r.Header.Get(traceHeader))),
		IPAddress: optionalString(firstRemoteAddr(r)),
		UserAgent: optionalString(r.UserAgent()),
	}
	emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, action, resourceType, resourceID, status, errMsg, details, secrets...)
}

func writeStage21StoreError(w http.ResponseWriter, err error) {
	var valErr *adminstore.Stage21ValidationError
	switch {
	case errors.As(err, &valErr) && valErr != nil:
		WriteJSON(w, http.StatusBadRequest, valErr.Message, map[string]string{"error_code": valErr.Code})
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统处于写入冻结状态", map[string]string{"error_code": "WRITE_FROZEN"})
	case errors.Is(err, adminstore.ErrWikiPageNotFound):
		WriteJSON(w, http.StatusNotFound, "Wiki 页面不存在", map[string]string{"error_code": "WIKI_PAGE_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrWikiPageConflict):
		WriteJSON(w, http.StatusConflict, "Wiki 页面 slug 已存在", map[string]string{"error_code": "WIKI_PAGE_CONFLICT"})
	case errors.Is(err, adminstore.ErrArtifactNotFound):
		WriteJSON(w, http.StatusNotFound, "产物不存在", map[string]string{"error_code": "ARTIFACT_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrAutomationNotFound):
		WriteJSON(w, http.StatusNotFound, "自动化任务不存在", map[string]string{"error_code": "AUTOMATION_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrAutomationConflict):
		WriteJSON(w, http.StatusConflict, "自动化任务标识冲突", map[string]string{"error_code": "AUTOMATION_CONFLICT"})
	case errors.Is(err, adminstore.ErrAutomationRunNotFound):
		WriteJSON(w, http.StatusNotFound, "执行记录不存在", map[string]string{"error_code": "AUTOMATION_RUN_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrLeaseHeld):
		WriteJSON(w, http.StatusConflict, "自动化租约已被其他执行器持有", map[string]string{"error_code": "LEASE_HELD"})
	case errors.Is(err, adminstore.ErrApprovalConflict):
		WriteJSON(w, http.StatusConflict, "该审批请求已处理或状态冲突", map[string]string{"error_code": "APPROVAL_CONFLICT"})
	default:
		WriteJSON(w, http.StatusInternalServerError, "操作失败", map[string]string{"error_code": "INTERNAL_ERROR"})
	}
}

func parseWikiRoutePath(rawPath string) (kbID string, tail string, ok bool) {
	if !strings.HasPrefix(rawPath, "/api/v1/kbs/") {
		return "", "", false
	}
	rest := strings.TrimPrefix(rawPath, "/api/v1/kbs/")
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return "", "", false
	}
	kbID = strings.TrimSpace(rest[:slash])
	sub := strings.TrimRight(rest[slash:], "/")
	if kbID == "" || strings.Contains(kbID, "..") || strings.Contains(kbID, `\`) {
		return "", "", false
	}
	if sub != "/wiki" && !strings.HasPrefix(sub, "/wiki/") {
		return "", "", false
	}
	tail = strings.TrimPrefix(sub, "/wiki")
	tail = strings.TrimPrefix(tail, "/")
	if strings.Contains(tail, "/") || strings.Contains(tail, "..") || strings.Contains(tail, `\`) {
		return "", "", false
	}
	return kbID, tail, true
}

func authorizeWikiKBScope(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore adminKBStore,
	logStore adminLogStore,
	kbID string,
	perm string,
) bool {
	if _, ok := EnforceAPIKeyKBScope(r, []string{kbID}); !ok {
		WriteJSON(w, http.StatusForbidden, "API Key 无权访问该知识库", map[string]string{"error_code": "API_KEY_SCOPE_DENIED"})
		return false
	}
	if kbStore == nil {
		return true
	}
	item, err := kbStore.GetKnowledgeBase(r.Context(), kbID)
	if errors.Is(err, adminstore.ErrKBNotFound) {
		WriteJSON(w, http.StatusNotFound, "知识库不存在", map[string]string{"error_code": "KB_NOT_FOUND"})
		return false
	}
	if err != nil {
		logger.Error("wiki kb lookup failed", "kb_id", kbID, "error", err.Error())
		WriteJSON(w, http.StatusServiceUnavailable, "知识库服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return false
	}
	if scopeErr := ensureKBRequestScopeMatches(r, item); scopeErr != nil {
		writeScopeError(w, scopeErr)
		return false
	}
	if !guard.checkPermissionWithScope(r, perm, kbScopeMap(item)) {
		writeKBAccessDenied(w, r, logger, logStore, perm, item)
		return false
	}
	return true
}

type wikiUpsertPayload struct {
	PageUID       string                   `json:"page_uid,omitempty"`
	Slug          string                   `json:"slug"`
	Title         string                   `json:"title"`
	Summary       string                   `json:"summary,omitempty"`
	ContentMD     string                   `json:"content_md"`
	ParentPageUID *string                  `json:"parent_page_uid,omitempty"`
	SourceDocIDs  []string                 `json:"source_doc_ids,omitempty"`
	SourceEpochs  map[string]int64         `json:"source_epochs,omitempty"`
	GraphEntities []string                 `json:"graph_entities,omitempty"`
	Citations     []adminstore.WikiCitation `json:"citations,omitempty"`
}

type wikiCompilePayload struct {
	Pages []adminstore.CompileWikiPageDraft `json:"pages,omitempty"`
}

type wikiMarkStalePayload struct {
	DocID  string `json:"doc_id"`
	Reason string `json:"reason,omitempty"`
}

func buildStage21WikiHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	store stage21WikiStore,
	kbStore adminKBStore,
	docStore adminDocumentStore,
	logStore adminLogStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		kbID, tail, ok := parseWikiRoutePath(r.URL.Path)
		if !ok {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "Wiki 存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		if r.Method == http.MethodGet {
			guard.wrap("kb:read", func(w http.ResponseWriter, r *http.Request) {
				if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, kbID, "kb:read") {
					return
				}
				snap, snapStore, snapOK := openMCPSnapshotIfConfigured(w, r, logger, guard, kbID)
				if !snapOK {
					return
				}
				defer closeGraphRouteReadSnapshot(logger, snapStore, snap)

				if tail == "" {
					items, err := store.ListWikiPages(r.Context(), kbID)
					if err != nil {
						writeStage21StoreError(w, err)
						return
					}
					WriteJSON(w, http.StatusOK, "获取 Wiki 页面列表成功", map[string]interface{}{
						"kb_id":            kbID,
						"read_snapshot_id": snap.SnapshotID,
						"items":            items,
					})
					return
				}
				rec, err := store.GetWikiPage(r.Context(), kbID, tail)
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取 Wiki 页面详情成功", map[string]interface{}{
					"kb_id":            kbID,
					"read_snapshot_id": snap.SnapshotID,
					"page":             rec,
				})
			})(w, r)
			return
		}

		guard.wrap("kb:write", func(w http.ResponseWriter, r *http.Request) {
			if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, kbID, "kb:write") {
				return
			}
			caller, okCaller := resolveStage21Caller(w, r, guard, rawStore, "wiki_write_rejected", "wiki_page")
			if !okCaller {
				return
			}
			actorID := caller.UserID

			switch {
			case tail == "" && r.Method == http.MethodPost:
				var payload wikiUpsertPayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				rec, err := store.UpsertWikiPage(r.Context(), adminstore.UpsertWikiPageInput{
					PageUID:       payload.PageUID,
					KBID:          kbID,
					Slug:          payload.Slug,
					Title:         payload.Title,
					Summary:       payload.Summary,
					ContentMD:     payload.ContentMD,
					ParentPageUID: payload.ParentPageUID,
					SourceDocIDs:  payload.SourceDocIDs,
					SourceEpochs:  payload.SourceEpochs,
					GraphEntities: payload.GraphEntities,
					Citations:     payload.Citations,
					ActorID:       &actorID,
				})
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "wiki_page_upserted", "wiki_page", rec.PageUID, "success", nil, map[string]interface{}{"kb_id": kbID, "slug": rec.Slug, "version": rec.Version})
				WriteJSON(w, http.StatusCreated, "保存 Wiki 页面成功", map[string]interface{}{"page": rec})
			case tail == "compile" && r.Method == http.MethodPost:
				var payload wikiCompilePayload
				if err := decodeStage21OptionalJSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				snap, snapStore, snapOK := openMCPSnapshotIfConfigured(w, r, logger, guard, kbID)
				if !snapOK {
					return
				}
				defer closeGraphRouteReadSnapshot(logger, snapStore, snap)

				drafts := payload.Pages
				if len(drafts) == 0 && docStore != nil {
					docRes, dErr := docStore.ListDocumentsByKB(r.Context(), adminstore.DocumentListQuery{KBID: kbID, Page: 1, PageSize: 200})
					if dErr == nil {
						activeIDs := make([]string, 0, len(docRes.Items))
						cites := make([]adminstore.WikiCitation, 0, len(docRes.Items))
						var md strings.Builder
						md.WriteString(fmt.Sprintf("# %s 知识概览\n\n基于当前有效文档自动汇编。\n\n", kbID))
						for _, d := range docRes.Items {
							if d.DeletedAt != nil {
								continue
							}
							activeIDs = append(activeIDs, d.DocID)
							cites = append(cites, adminstore.WikiCitation{DocID: d.DocID, Title: d.Name})
							md.WriteString(fmt.Sprintf("- **%s** (`%s`, delete_epoch=%d)\n", d.Name, d.DocID, d.DeleteEpoch))
						}
						drafts = []adminstore.CompileWikiPageDraft{{
							Slug:         "overview",
							Title:        "知识库总览",
							Summary:      fmt.Sprintf("汇编自 %d 份活跃文档", len(activeIDs)),
							ContentMD:    md.String(),
							SourceDocIDs: activeIDs,
							Citations:    cites,
						}}
					}
				}
				pages, err := store.CompileWikiSnapshot(r.Context(), adminstore.CompileWikiInput{
					KBID:           kbID,
					ReadSnapshotID: snap.SnapshotID,
					Pages:          drafts,
					ActorID:        &actorID,
				})
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "wiki_compiled", "wiki_page", kbID, "success", nil, map[string]interface{}{"kb_id": kbID, "compiled_count": len(pages), "read_snapshot_id": snap.SnapshotID})
				WriteJSON(w, http.StatusOK, "编译 Wiki 知识快照成功", map[string]interface{}{
					"kb_id":            kbID,
					"read_snapshot_id": snap.SnapshotID,
					"items":            pages,
				})
			case tail == "mark-stale" && r.Method == http.MethodPost:
				var payload wikiMarkStalePayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				affected, err := store.MarkWikiPagesStaleForDoc(r.Context(), kbID, payload.DocID, payload.Reason)
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "wiki_marked_stale", "wiki_page", kbID, "success", nil, map[string]interface{}{"kb_id": kbID, "doc_id": payload.DocID, "affected": affected})
				WriteJSON(w, http.StatusOK, "已标记相关 Wiki 页面待刷新", map[string]interface{}{"kb_id": kbID, "doc_id": payload.DocID, "affected": affected})
			case tail != "" && tail != "compile" && tail != "mark-stale" && r.Method == http.MethodPut:
				var payload wikiUpsertPayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				rec, err := store.UpsertWikiPage(r.Context(), adminstore.UpsertWikiPageInput{
					PageUID:       tail,
					KBID:          kbID,
					Slug:          payload.Slug,
					Title:         payload.Title,
					Summary:       payload.Summary,
					ContentMD:     payload.ContentMD,
					ParentPageUID: payload.ParentPageUID,
					SourceDocIDs:  payload.SourceDocIDs,
					SourceEpochs:  payload.SourceEpochs,
					GraphEntities: payload.GraphEntities,
					Citations:     payload.Citations,
					ActorID:       &actorID,
				})
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "wiki_page_updated", "wiki_page", rec.PageUID, "success", nil, map[string]interface{}{"kb_id": kbID, "version": rec.Version})
				WriteJSON(w, http.StatusOK, "更新 Wiki 页面成功", map[string]interface{}{"page": rec})
			case tail != "" && tail != "compile" && tail != "mark-stale" && r.Method == http.MethodDelete:
				if err := store.SoftDeleteWikiPage(r.Context(), kbID, tail, &actorID); err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "wiki_page_deleted", "wiki_page", tail, "success", nil, map[string]interface{}{"kb_id": kbID})
				WriteJSON(w, http.StatusOK, "删除 Wiki 页面成功", map[string]interface{}{"page_uid": tail, "deleted": true})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
		})(w, r)
	})
}

type artifactCreatePayload struct {
	KBID         *string                `json:"kb_id,omitempty"`
	SessionUID   *string                `json:"session_uid,omitempty"`
	Title        string                 `json:"title"`
	ArtifactType string                 `json:"artifact_type"`
	MimeType     string                 `json:"mime_type,omitempty"`
	ContentText  string                 `json:"content_text"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

type artifactUpdatePayload struct {
	Title       *string                `json:"title,omitempty"`
	ContentText *string                `json:"content_text,omitempty"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

func canAccessArtifact(caller stage21Caller, rec adminstore.GeneratedArtifactRecord) bool {
	if caller.IsAdmin {
		return true
	}
	return rec.OwnerUserID != nil && *rec.OwnerUserID == caller.UserID
}

func buildStage21ArtifactsHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	store stage21ArtifactStore,
	kbStore adminKBStore,
	logStore adminLogStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", guard.wrap("qa:ask", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "产物存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		caller, okCaller := resolveStage21Caller(w, r, guard, rawStore, "artifact_access_rejected", "generated_artifact")
		if !okCaller {
			return
		}

		trimmed := strings.TrimRight(r.URL.Path, "/")
		if trimmed == "/api/v1/artifacts" {
			switch r.Method {
			case http.MethodGet:
				q := r.URL.Query()
				kbFilter := strings.TrimSpace(q.Get("kb_id"))
				if kbFilter != "" && !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, kbFilter, "kb:read") {
					return
				}
				filter := adminstore.ArtifactFilter{
					ArtifactType: strings.TrimSpace(q.Get("artifact_type")),
					KBID:         kbFilter,
				}
				if !caller.IsAdmin {
					uid := caller.UserID
					filter.OwnerUserID = &uid
				}
				items, err := store.ListArtifacts(r.Context(), filter)
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取产物列表成功", map[string]interface{}{"items": items})
			case http.MethodPost:
				var payload artifactCreatePayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				if payload.KBID != nil && strings.TrimSpace(*payload.KBID) != "" {
					if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, strings.TrimSpace(*payload.KBID), "kb:read") {
						return
					}
				}
				ownerID := caller.UserID
				rec, err := store.CreateArtifact(r.Context(), adminstore.CreateArtifactInput{
					KBID:         payload.KBID,
					SessionUID:   payload.SessionUID,
					Title:        payload.Title,
					ArtifactType: payload.ArtifactType,
					MimeType:     payload.MimeType,
					ContentText:  payload.ContentText,
					Metadata:     payload.Metadata,
					OwnerUserID:  &ownerID,
				})
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "artifact_created", "generated_artifact", rec.ArtifactUID, "success", nil, map[string]interface{}{"artifact_type": rec.ArtifactType, "version": rec.Version})
				WriteJSON(w, http.StatusCreated, "创建产物成功", map[string]interface{}{"artifact": rec})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return
		}

		uid := strings.TrimPrefix(trimmed, "/api/v1/artifacts/")
		if uid == "" || strings.Contains(uid, "/") || strings.Contains(uid, "..") || strings.Contains(uid, `\`) {
			WriteJSON(w, http.StatusNotFound, "产物不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		existing, err := store.GetArtifact(r.Context(), uid)
		if err != nil {
			writeStage21StoreError(w, err)
			return
		}
		if !canAccessArtifact(caller, existing) {
			WriteJSON(w, http.StatusForbidden, "无权访问该产物", map[string]string{"error_code": "ARTIFACT_FORBIDDEN"})
			return
		}

		switch r.Method {
		case http.MethodGet:
			WriteJSON(w, http.StatusOK, "获取产物详情成功", map[string]interface{}{"artifact": existing})
		case http.MethodPut:
			var payload artifactUpdatePayload
			if err := decodeStage21JSON(r, &payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			updated, err := store.UpdateArtifact(r.Context(), uid, adminstore.UpdateArtifactInput{
				Title:       payload.Title,
				ContentText: payload.ContentText,
				Metadata:    payload.Metadata,
				HasMetadata: payload.Metadata != nil,
			})
			if err != nil {
				writeStage21StoreError(w, err)
				return
			}
			emitStage21Audit(r, rawStore, caller, "artifact_updated", "generated_artifact", updated.ArtifactUID, "success", nil, map[string]interface{}{"version": updated.Version})
			WriteJSON(w, http.StatusOK, "更新产物成功", map[string]interface{}{"artifact": updated})
		case http.MethodDelete:
			if err := store.SoftDeleteArtifact(r.Context(), uid); err != nil {
				writeStage21StoreError(w, err)
				return
			}
			emitStage21Audit(r, rawStore, caller, "artifact_deleted", "generated_artifact", uid, "success", nil, nil)
			WriteJSON(w, http.StatusOK, "删除产物成功", map[string]interface{}{"artifact_uid": uid, "deleted": true})
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
		}
	}))
}

type automationCreatePayload struct {
	Name                 string  `json:"name"`
	Description          string  `json:"description,omitempty"`
	KBID                 string  `json:"kb_id"`
	AgentUID             *string `json:"agent_uid,omitempty"`
	PromptTemplate       string  `json:"prompt_template"`
	ScheduleType         string  `json:"schedule_type"`
	ScheduleExpr         string  `json:"schedule_expr,omitempty"`
	IsEnabled            *bool   `json:"is_enabled,omitempty"`
	HasWriteActions      bool    `json:"has_write_actions"`
	RequiresHITLApproval *bool   `json:"requires_hitl_approval,omitempty"`
}

type automationUpdatePayload struct {
	Name                 *string `json:"name,omitempty"`
	Description          *string `json:"description,omitempty"`
	AgentUID             *string `json:"agent_uid,omitempty"`
	ClearAgentUID        bool    `json:"clear_agent_uid,omitempty"`
	PromptTemplate       *string `json:"prompt_template,omitempty"`
	ScheduleType         *string `json:"schedule_type,omitempty"`
	ScheduleExpr         *string `json:"schedule_expr,omitempty"`
	IsEnabled            *bool   `json:"is_enabled,omitempty"`
	HasWriteActions      *bool   `json:"has_write_actions,omitempty"`
	RequiresHITLApproval *bool   `json:"requires_hitl_approval,omitempty"`
}

type automationTriggerPayload struct {
	WorkerID      string                 `json:"worker_id,omitempty"`
	TriggerSource string                 `json:"trigger_source,omitempty"`
	ActionPayload map[string]interface{} `json:"action_payload,omitempty"`
}

type automationResolvePayload struct {
	Reason string `json:"reason,omitempty"`
}

// ExecuteScheduledAutomationTrigger runs a scheduled or manual automation dispatch with dual write-freeze
// check, fenced lease acquisition, optional ReadSnapshot binding, and HITL pending_approval gating.
func ExecuteScheduledAutomationTrigger(
	ctx context.Context,
	logger *slog.Logger,
	store stage21AutomationStore,
	opsStore stage21OpsStatusStore,
	rawStore interface{},
	automationUID string,
	workerID string,
	triggerSource string,
	actionPayload map[string]interface{},
) (adminstore.AutomationRunRecord, string, error) {
	if store == nil {
		return adminstore.AutomationRunRecord{}, "", errors.New("automation store is unavailable")
	}
	auto, err := store.GetAutomation(ctx, automationUID)
	if err != nil {
		return adminstore.AutomationRunRecord{}, "", err
	}
	if strings.TrimSpace(workerID) == "" {
		workerID = "scheduler-worker"
	}
	if strings.TrimSpace(triggerSource) == "" {
		triggerSource = "schedule"
	}
	if opsStore != nil {
		opsStatus, opsErr := opsStore.GetOpsProtocolStatus(ctx)
		if opsErr == nil && opsStatus.WriteFreeze {
			now := time.Now().UTC()
			freezeMsg := "automation dispatch skipped due to ops write_freeze"
			run, _, cErr := store.CreateAutomationRun(ctx, adminstore.CreateAutomationRunInput{
				AutomationUID: auto.AutomationUID,
				KBID:          auto.KBID,
				Status:        "skipped_write_freeze",
				FencingEpoch:  auto.LeaseEpoch,
				TriggerSource: triggerSource,
				ActionPayload: actionPayload,
				OutputSummary: "因系统写冻结保护而跳过执行",
				ErrorMessage:  &freezeMsg,
				FinishedAt:    &now,
			})
			if cErr != nil {
				return adminstore.AutomationRunRecord{
					AutomationUID: auto.AutomationUID,
					KBID:          auto.KBID,
					Status:        "skipped_write_freeze",
					FencingEpoch:  auto.LeaseEpoch,
					TriggerSource: triggerSource,
					ErrorMessage:  &freezeMsg,
				}, "", nil
			}
			return run, "", nil
		}
	}

	epoch, err := store.AcquireAutomationLease(ctx, auto.AutomationUID, workerID, 60*time.Second)
	if err != nil {
		return adminstore.AutomationRunRecord{}, "", err
	}
	defer func() {
		if rErr := store.ReleaseAutomationLease(ctx, auto.AutomationUID, workerID, epoch); rErr != nil && logger != nil {
			logger.Warn("release automation lease failed", "automation_uid", auto.AutomationUID, "error", rErr.Error())
		}
	}()

	var snapPtr *string
	if snapStore := asAdminReadSnapshotStore(rawStore); snapStore != nil && strings.TrimSpace(auto.KBID) != "" {
		if snap, sErr := snapStore.OpenReadSnapshot(ctx, adminstore.ReadSnapshotRequest{KBIDs: []string{auto.KBID}, ReaderID: "stage21-automation"}); sErr == nil {
			if strings.TrimSpace(snap.SnapshotID) != "" {
				sID := snap.SnapshotID
				snapPtr = &sID
			}
			defer func() {
				_ = snapStore.CloseReadSnapshot(ctx, snap)
			}()
		}
	}

	status := "completed"
	summary := fmt.Sprintf("自动化任务 %s 已按只读快照完成分析", auto.Name)
	var finishedAt *time.Time
	now := time.Now().UTC()
	if auto.RequiresHITLApproval || auto.HasWriteActions {
		status = "pending_approval"
		summary = fmt.Sprintf("自动化任务 %s 生成待人工审批操作，等待确认", auto.Name)
	} else {
		finishedAt = &now
	}

	return store.CreateAutomationRun(ctx, adminstore.CreateAutomationRunInput{
		AutomationUID:  auto.AutomationUID,
		KBID:           auto.KBID,
		Status:         status,
		FencingEpoch:   epoch,
		ReadSnapshotID: snapPtr,
		TriggerSource:  triggerSource,
		ActionPayload:  actionPayload,
		OutputSummary:  summary,
		FinishedAt:     finishedAt,
	})
}

func buildStage21AutomationsHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	store stage21AutomationStore,
	opsStore stage21OpsStatusStore,
	kbStore adminKBStore,
	logStore adminLogStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "自动化存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		trimmed := strings.TrimRight(r.URL.Path, "/")
		if r.Method == http.MethodGet {
			guard.wrap("qa:ask", func(w http.ResponseWriter, r *http.Request) {
				if trimmed == "/api/v1/automations" {
					kbID := strings.TrimSpace(r.URL.Query().Get("kb_id"))
					if kbID != "" && !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, kbID, "kb:read") {
						return
					}
					items, err := store.ListAutomations(r.Context(), kbID)
					if err != nil {
						writeStage21StoreError(w, err)
						return
					}
					WriteJSON(w, http.StatusOK, "获取自动化列表成功", map[string]interface{}{"items": items})
					return
				}
				if trimmed == "/api/v1/automations/runs/pending" {
					kbID := strings.TrimSpace(r.URL.Query().Get("kb_id"))
					if kbID != "" && !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, kbID, "kb:read") {
						return
					}
					items, err := store.ListPendingApprovalRuns(r.Context(), kbID)
					if err != nil {
						writeStage21StoreError(w, err)
						return
					}
					WriteJSON(w, http.StatusOK, "获取待审批任务列表成功", map[string]interface{}{"items": items})
					return
				}
				rest := strings.TrimPrefix(trimmed, "/api/v1/automations/")
				if strings.HasSuffix(rest, "/runs") {
					uid := strings.TrimSuffix(rest, "/runs")
					auto, err := store.GetAutomation(r.Context(), uid)
					if err != nil {
						writeStage21StoreError(w, err)
						return
					}
					if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, auto.KBID, "kb:read") {
						return
					}
					runs, err := store.ListAutomationRuns(r.Context(), uid)
					if err != nil {
						writeStage21StoreError(w, err)
						return
					}
					WriteJSON(w, http.StatusOK, "获取执行历史成功", map[string]interface{}{"items": runs})
					return
				}
				if rest == "" || strings.Contains(rest, "/") {
					WriteJSON(w, http.StatusNotFound, "自动化任务不存在", map[string]string{"error_code": "NOT_FOUND"})
					return
				}
				auto, err := store.GetAutomation(r.Context(), rest)
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, auto.KBID, "kb:read") {
					return
				}
				WriteJSON(w, http.StatusOK, "获取自动化详情成功", map[string]interface{}{"automation": auto})
			})(w, r)
			return
		}

		guard.wrap("config:write", func(w http.ResponseWriter, r *http.Request) {
			caller, okCaller := resolveStage21Caller(w, r, guard, rawStore, "automation_write_rejected", "ai_automation")
			if !okCaller {
				return
			}
			if trimmed == "/api/v1/automations" && r.Method == http.MethodPost {
				var payload automationCreatePayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, payload.KBID, "kb:write") {
					return
				}
				ownerID := caller.UserID
				rec, err := store.CreateAutomation(r.Context(), adminstore.CreateAutomationInput{
					Name:                 payload.Name,
					Description:          payload.Description,
					KBID:                 payload.KBID,
					AgentUID:             payload.AgentUID,
					PromptTemplate:       payload.PromptTemplate,
					ScheduleType:         payload.ScheduleType,
					ScheduleExpr:         payload.ScheduleExpr,
					IsEnabled:            payload.IsEnabled,
					HasWriteActions:      payload.HasWriteActions,
					RequiresHITLApproval: payload.RequiresHITLApproval,
					OwnerUserID:          &ownerID,
				})
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "automation_created", "ai_automation", rec.AutomationUID, "success", nil, map[string]interface{}{"kb_id": rec.KBID, "schedule_type": rec.ScheduleType})
				WriteJSON(w, http.StatusCreated, "创建自动化任务成功", map[string]interface{}{"automation": rec})
				return
			}

			rest := strings.TrimPrefix(trimmed, "/api/v1/automations/")
			if strings.HasPrefix(rest, "runs/") && r.Method == http.MethodPost {
				runParts := strings.Split(strings.TrimPrefix(rest, "runs/"), "/")
				if len(runParts) == 2 && (runParts[1] == "approve" || runParts[1] == "reject") {
					runUID := runParts[0]
					approve := runParts[1] == "approve"
					var payload automationResolvePayload
					if err := decodeStage21OptionalJSON(r, &payload); err != nil {
						WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
						return
					}
					existingRun, gErr := store.GetAutomationRun(r.Context(), runUID)
					if gErr != nil {
						writeStage21StoreError(w, gErr)
						return
					}
					if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, existingRun.KBID, "kb:write") {
						return
					}
					resolved, err := store.ResolveAutomationRunApproval(r.Context(), runUID, approve, caller.UserID, payload.Reason)
					if err != nil {
						writeStage21StoreError(w, err)
						return
					}
					act := "automation_run_rejected"
					if approve {
						act = "automation_run_approved"
					}
					emitStage21Audit(r, rawStore, caller, act, "automation_run", resolved.RunUID, "success", nil, map[string]interface{}{"kb_id": resolved.KBID, "fencing_epoch": resolved.FencingEpoch})
					WriteJSON(w, http.StatusOK, "审批状态已更新", map[string]interface{}{"run": resolved})
					return
				}
			}

			if strings.HasSuffix(rest, "/trigger") && r.Method == http.MethodPost {
				uid := strings.TrimSuffix(rest, "/trigger")
				auto, gErr := store.GetAutomation(r.Context(), uid)
				if gErr != nil {
					writeStage21StoreError(w, gErr)
					return
				}
				if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, auto.KBID, "kb:write") {
					return
				}
				var payload automationTriggerPayload
				if err := decodeStage21OptionalJSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				trig := payload.TriggerSource
				if strings.TrimSpace(trig) == "" {
					trig = "manual"
				}
				run, approvalToken, err := ExecuteScheduledAutomationTrigger(r.Context(), logger, store, opsStore, rawStore, uid, payload.WorkerID, trig, payload.ActionPayload)
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "automation_triggered", "automation_run", run.RunUID, "success", nil, map[string]interface{}{"automation_uid": uid, "status": run.Status, "fencing_epoch": run.FencingEpoch}, approvalToken)
				resp := map[string]interface{}{"run": run}
				if approvalToken != "" {
					resp["approval_token"] = approvalToken
				}
				WriteJSON(w, http.StatusOK, "已触发自动化任务", resp)
				return
			}

			if rest == "" || strings.Contains(rest, "/") {
				WriteJSON(w, http.StatusNotFound, "自动化任务不存在", map[string]string{"error_code": "NOT_FOUND"})
				return
			}
			existing, gErr := store.GetAutomation(r.Context(), rest)
			if gErr != nil {
				writeStage21StoreError(w, gErr)
				return
			}
			if !authorizeWikiKBScope(w, r, logger, guard, kbStore, logStore, existing.KBID, "kb:write") {
				return
			}
			switch r.Method {
			case http.MethodPut:
				var payload automationUpdatePayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				updated, err := store.UpdateAutomation(r.Context(), rest, adminstore.UpdateAutomationInput{
					Name:                 payload.Name,
					Description:          payload.Description,
					AgentUID:             payload.AgentUID,
					ClearAgentUID:        payload.ClearAgentUID,
					PromptTemplate:       payload.PromptTemplate,
					ScheduleType:         payload.ScheduleType,
					ScheduleExpr:         payload.ScheduleExpr,
					IsEnabled:            payload.IsEnabled,
					HasWriteActions:      payload.HasWriteActions,
					RequiresHITLApproval: payload.RequiresHITLApproval,
				})
				if err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "automation_updated", "ai_automation", updated.AutomationUID, "success", nil, map[string]interface{}{"kb_id": updated.KBID})
				WriteJSON(w, http.StatusOK, "更新自动化任务成功", map[string]interface{}{"automation": updated})
			case http.MethodDelete:
				if err := store.SoftDeleteAutomation(r.Context(), rest); err != nil {
					writeStage21StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "automation_deleted", "ai_automation", rest, "success", nil, map[string]interface{}{"kb_id": existing.KBID})
				WriteJSON(w, http.StatusOK, "删除自动化任务成功", map[string]interface{}{"automation_uid": rest, "deleted": true})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
		})(w, r)
	})
}

func registerNativeStage21Routes(
	mux *http.ServeMux,
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	rawStore interface{},
) {
	if mux == nil {
		return
	}
	stage21Mux := http.NewServeMux()
	kbStore := asAdminKBStore(rawStore)
	docStore := asAdminDocumentStore(rawStore)
	logStore := asAdminLogStore(rawStore)

	stage21Mux.HandleFunc("/api/v1/kbs/", buildStage21WikiHandler(logger, guard, asStage21WikiStore(rawStore), kbStore, docStore, logStore, rawStore))
	artifactsHandler := buildStage21ArtifactsHandler(logger, guard, asStage21ArtifactStore(rawStore), kbStore, logStore, rawStore)
	stage21Mux.HandleFunc("/api/v1/artifacts", artifactsHandler)
	stage21Mux.HandleFunc("/api/v1/artifacts/", artifactsHandler)
	automationsHandler := buildStage21AutomationsHandler(logger, guard, asStage21AutomationStore(rawStore), asStage21OpsStatusStore(rawStore), kbStore, logStore, rawStore)
	stage21Mux.HandleFunc("/api/v1/automations", automationsHandler)
	stage21Mux.HandleFunc("/api/v1/automations/", automationsHandler)

	guarded := OpsWriteFreezeGuard(cfg, rawStore, logger, stage21Mux)
	mux.Handle("/api/v1/kbs/", guarded)
	mux.Handle("/api/v1/artifacts", guarded)
	mux.Handle("/api/v1/artifacts/", guarded)
	mux.Handle("/api/v1/automations", guarded)
	mux.Handle("/api/v1/automations/", guarded)
}
