package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"graphinsight/go-backend/internal/adminstore"
)

type docQAGenerationStore interface {
	VerifyPrincipalLiveAuth(ctx context.Context, principalID int, expectedAuthVersion *int64) error
	CreateOrGetGeneration(ctx context.Context, req adminstore.CreateGenerationRequest) (adminstore.CreateGenerationResult, error)
	GetGeneration(ctx context.Context, generationID string) (adminstore.DocQAGeneration, error)
	CancelGeneration(ctx context.Context, req adminstore.CancelGenerationRequest) (adminstore.DocQAGeneration, error)
	CheckStreamReplayAfterCursor(ctx context.Context, req adminstore.ReplayCheckRequest) (adminstore.ReplayCheckResult, error)
	FetchGenerationStreamSlice(ctx context.Context, streamID string, afterSeq int) (adminstore.DocQAGeneration, []adminstore.DocQAStreamEvent, bool, error)
	TerminateRevokedGeneration(ctx context.Context, principalID int, generationID string, quarantineAfterSeq *int) ([]string, error)
}

var _ docQAGenerationStore = (*adminstore.Client)(nil)

func asAdminDocQAGenerationStore(store interface{}) docQAGenerationStore {
	typed, _ := store.(docQAGenerationStore)
	return typed
}

type generationStreamHub struct {
	mu            sync.Mutex
	subs          map[string]map[chan struct{}]struct{}
	drainCh       chan struct{}
	drainOnce     sync.Once
	draining      atomic.Bool
	activeStreams int
	allDoneCh     chan struct{}
	allDoneOnce   sync.Once
}

func newGenerationStreamHub() *generationStreamHub {
	return &generationStreamHub{
		subs:    make(map[string]map[chan struct{}]struct{}),
		drainCh: make(chan struct{}),
	}
}

func (h *generationStreamHub) IsDraining() bool {
	if h == nil {
		return false
	}
	return h.draining.Load()
}

func (h *generationStreamHub) BeginDrain() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.draining.Store(true)
	h.mu.Unlock()
	h.closeDrainSignal()
}

func (h *generationStreamHub) DrainSignal() <-chan struct{} {
	if h == nil {
		return nil
	}
	return h.drainCh
}

func (h *generationStreamHub) closeDrainSignal() {
	if h == nil {
		return
	}
	h.drainOnce.Do(func() {
		close(h.drainCh)
	})
}

func (h *generationStreamHub) TrackStream() (func(), bool) {
	if h == nil {
		return func() {}, true
	}
	h.mu.Lock()
	if h.draining.Load() {
		h.mu.Unlock()
		return nil, false
	}
	h.activeStreams++
	h.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			h.mu.Lock()
			h.activeStreams--
			if h.draining.Load() && h.activeStreams <= 0 && h.allDoneCh != nil {
				ch := h.allDoneCh
				h.allDoneOnce.Do(func() { close(ch) })
			}
			h.mu.Unlock()
		})
	}, true
}

func (h *generationStreamHub) Drain(ctx context.Context) bool {
	if h == nil {
		return true
	}
	h.mu.Lock()
	h.draining.Store(true)
	if h.activeStreams <= 0 {
		h.mu.Unlock()
		h.closeDrainSignal()
		return true
	}
	if h.allDoneCh == nil {
		h.allDoneCh = make(chan struct{})
	}
	allDone := h.allDoneCh
	h.mu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-allDone:
		h.closeDrainSignal()
		return true
	case <-ctx.Done():
		h.closeDrainSignal()
		grace := time.NewTimer(150 * time.Millisecond)
		defer grace.Stop()
		select {
		case <-allDone:
		case <-grace.C:
		}
		return false
	}
}

func (h *generationStreamHub) Subscribe(streamID string) (chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.subs[streamID] == nil {
		h.subs[streamID] = make(map[chan struct{}]struct{})
	}
	h.subs[streamID][ch] = struct{}{}
	h.mu.Unlock()

	unsub := func() {
		h.mu.Lock()
		if set := h.subs[streamID]; set != nil {
			delete(set, ch)
			if len(set) == 0 {
				delete(h.subs, streamID)
			}
		}
		h.mu.Unlock()
	}
	return ch, unsub
}

func (h *generationStreamHub) Notify(streamID string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	set := h.subs[streamID]
	targets := make([]chan struct{}, 0, len(set))
	for ch := range set {
		targets = append(targets, ch)
	}
	h.mu.Unlock()
	for _, ch := range targets {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

type GenerationSSEOptions struct {
	MaxQueueSize int
	PollInterval time.Duration
	PermitTTL    time.Duration
	NowFn        func() time.Time
}

func defaultGenerationSSEOptions(opts ...GenerationSSEOptions) GenerationSSEOptions {
	cfg := GenerationSSEOptions{
		MaxQueueSize: 64,
		PollInterval: 50 * time.Millisecond,
		PermitTTL:    10 * time.Minute,
		NowFn:        time.Now,
	}
	if len(opts) > 0 {
		o := opts[0]
		if o.MaxQueueSize > 0 {
			cfg.MaxQueueSize = o.MaxQueueSize
		}
		if o.PollInterval > 0 {
			cfg.PollInterval = o.PollInterval
		}
		if o.PermitTTL > 0 {
			cfg.PermitTTL = o.PermitTTL
		}
		if o.NowFn != nil {
			cfg.NowFn = o.NowFn
		}
	}
	return cfg
}

type createGenerationPayload struct {
	Question            string                   `json:"question"`
	KBID                *string                  `json:"kb_id,omitempty"`
	KBIDs               []string                 `json:"kb_ids,omitempty"`
	TopK                *int                     `json:"top_k,omitempty"`
	ReasoningProfile    string                   `json:"reasoning_profile,omitempty"`
	ConversationHistory []map[string]interface{} `json:"conversation_history,omitempty"`
	IdempotencyKey      string                   `json:"idempotency_key,omitempty"`
	Regenerate          bool                     `json:"regenerate,omitempty"`
	ParentGenerationID  string                   `json:"parent_generation_id,omitempty"`
	TenantID            string                   `json:"tenant_id,omitempty"`
	ProjectID           string                   `json:"project_id,omitempty"`
}

func registerNativeDocQAGenerationRoutes(
	mux *http.ServeMux,
	logger *slog.Logger,
	guard businessPermissionGuard,
	genStore docQAGenerationStore,
	kbStore adminKBStore,
	logStore adminLogStore,
	hub *generationStreamHub,
	opts ...GenerationSSEOptions,
) {
	if hub == nil {
		hub = newGenerationStreamHub()
	}
	sseOpts := defaultGenerationSSEOptions(opts...)
	mux.HandleFunc("/api/v1/docqa/generations", guard.wrap("qa:ask", buildDocQAGenerationsCollectionHandlerWithHub(logger, guard, genStore, logStore, hub)))
	itemHandler := guard.wrap("qa:ask", buildDocQAGenerationItemRouter(logger, guard, genStore, kbStore, hub, sseOpts))
	mux.HandleFunc("/api/v1/docqa/generations/", buildDocQAGenerationItemEntrypoint(guard, genStore, hub, itemHandler))
}

func resolveLiveCaller(w http.ResponseWriter, r *http.Request, guard businessPermissionGuard, genStore docQAGenerationStore) (int, *int64, bool) {
	if genStore == nil {
		WriteJSON(w, http.StatusServiceUnavailable, "生成状态服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return 0, nil, false
	}
	opID, opAV, _, ok := resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)
	if !ok || opID == nil || *opID < 1 {
		guard.emitRejectionAudit(r, "qa:ask", "generation_caller_rejected", "docqa_generation", "rejected", "TOKEN_REVOKED", "missing_or_invalid_caller_attribution", opID, r.Header.Get("x-auth-user-name"), opAV, nil)
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
		return 0, nil, false
	}
	if err := genStore.VerifyPrincipalLiveAuth(r.Context(), *opID, opAV); err != nil {
		if errors.Is(err, adminstore.ErrAuthVersionRevoked) {
			guard.emitRejectionAudit(r, "qa:ask", "generation_caller_rejected", "docqa_generation", "rejected", "TOKEN_REVOKED", "principal_auth_version_revoked", opID, r.Header.Get("x-auth-user-name"), opAV, nil)
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
			return 0, nil, false
		}
		guard.emitRejectionAudit(r, "qa:ask", "generation_caller_rejected", "docqa_generation", "rejected", "AUTHZ_UNAVAILABLE", "live_auth_verify_error", opID, r.Header.Get("x-auth-user-name"), opAV, nil)
		WriteJSON(w, http.StatusServiceUnavailable, "认证服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
		return 0, nil, false
	}
	return *opID, opAV, true
}

func extractOptionalKBHint(r *http.Request) (string, bool) {
	hdr := strings.TrimSpace(r.Header.Get("X-KB-ID"))
	qry := strings.TrimSpace(r.URL.Query().Get("kb_id"))
	if hdr != "" && qry != "" && hdr != qry {
		return "", false
	}
	if hdr != "" {
		return hdr, true
	}
	return qry, true
}

func writeGenerationStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, adminstore.ErrAuthVersionRevoked):
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
	case errors.Is(err, adminstore.ErrGenerationIdempotencyConflict):
		WriteJSON(w, http.StatusConflict, "幂等键与已有请求参数冲突", map[string]string{"error_code": "IDEMPOTENCY_CONFLICT"})
	case errors.Is(err, adminstore.ErrGenerationNotFound):
		WriteJSON(w, http.StatusNotFound, "生成任务不存在", map[string]string{"error_code": "NOT_FOUND"})
	case errors.Is(err, adminstore.ErrGenerationForbidden):
		WriteJSON(w, http.StatusForbidden, "无权访问其他主体的生成任务", map[string]string{"error_code": "FORBIDDEN"})
	case errors.Is(err, adminstore.ErrGenerationCrossScope):
		WriteJSON(w, http.StatusBadRequest, "知识库作用域冲突", map[string]string{"error_code": "KB_CROSS_SCOPE"})
	case errors.Is(err, adminstore.ErrGenerationScopeInvalid):
		WriteJSON(w, http.StatusBadRequest, "知识库作用域非法", map[string]string{"error_code": "SCOPE_INVALID"})
	case errors.Is(err, adminstore.ErrStreamExpired):
		WriteJSON(w, http.StatusGone, "流重放窗口已过期", map[string]string{"error_code": "STREAM_EXPIRED"})
	case errors.Is(err, adminstore.ErrInvalidLastSeq):
		WriteJSON(w, http.StatusBadRequest, "无效的 last_seq 游标", map[string]string{"error_code": "INVALID_LAST_SEQ"})
	default:
		WriteJSON(w, http.StatusInternalServerError, "生成状态服务内部错误", map[string]string{"error_code": "INTERNAL_ERROR"})
	}
}

func buildDocQAGenerationsCollectionHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	genStore docQAGenerationStore,
	logStore adminLogStore,
) http.HandlerFunc {
	return buildDocQAGenerationsCollectionHandlerWithHub(logger, guard, genStore, logStore, nil)
}

func buildDocQAGenerationsCollectionHandlerWithHub(
	logger *slog.Logger,
	guard businessPermissionGuard,
	genStore docQAGenerationStore,
	logStore adminLogStore,
	hub *generationStreamHub,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if hub != nil && hub.IsDraining() {
			guard.emitRejectionAudit(r, "qa:ask", "generation_drain_rejected", "docqa_generation", "rejected", "SERVER_DRAINING", "server_draining", optionalIntHeader(r, "x-auth-user-id"), r.Header.Get("x-auth-user-name"), nil, nil)
			WriteJSON(w, http.StatusServiceUnavailable, "服务正在优雅排空中，请稍后重试", map[string]string{"error_code": "SERVER_DRAINING"})
			return
		}
		callerID, callerAV, ok := resolveLiveCaller(w, r, guard, genStore)
		if !ok {
			return
		}
		rawBody, err := io.ReadAll(r.Body)
		if err != nil {
			WriteJSON(w, http.StatusBadRequest, "无效请求体", map[string]string{"error_code": "INVALID_REQUEST"})
			return
		}
		var payload createGenerationPayload
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
			return
		}
		if strings.TrimSpace(payload.Question) == "" {
			WriteJSON(w, http.StatusBadRequest, "问题不能为空", map[string]string{"error_code": "INVALID_BODY"})
			return
		}

		bodyKB := ""
		if payload.KBID != nil {
			bodyKB = *payload.KBID
		}
		target, scopeErr := resolveQARequestScope(r, bodyKB, payload.KBIDs)
		target, scopeErr, apiScopeOK := enforceAPIKeyQARequestScope(w, r, guard, "qa:ask", target, scopeErr)
		if !apiScopeOK {
			return
		}
		if scopeErr != nil {
			writeQAScopeRejectionAudit(r, logger, logStore, "qa:ask", scopeErr)
			writeScopeError(w, scopeErr)
			return
		}
		effectiveKBIDs, authOK := guard.authorizeQAEffectiveKBIDs(w, r, logStore, "qa:ask", target)
		if !authOK {
			return
		}
		if len(effectiveKBIDs) != 1 {
			WriteJSON(w, http.StatusBadRequest, "单次生成必须仅指定一个 kb_id", map[string]string{"error_code": "SCOPE_INVALID"})
			return
		}
		snap, snapStore, snapOK := openAPIKeyReadSnapshotIfConfigured(w, r, logger, guard, effectiveKBIDs[0])
		if !snapOK {
			return
		}
		if snapStore != nil {
			defer closeGraphRouteReadSnapshot(logger, snapStore, snap)
		}

		topK := 5
		if payload.TopK != nil && *payload.TopK > 0 {
			topK = *payload.TopK
		}
		idemKey := payload.IdempotencyKey
		if strings.TrimSpace(idemKey) == "" {
			idemKey = r.Header.Get("Idempotency-Key")
		}
		res, err := genStore.CreateOrGetGeneration(r.Context(), adminstore.CreateGenerationRequest{
			PrincipalID:        callerID,
			ExpectedAuthVer:    callerAV,
			RequireAuthVersion: guard.cfg.AuthVersionEnforce,
			KBID:               effectiveKBIDs[0],
			TenantID:           payload.TenantID,
			ProjectID:          payload.ProjectID,
			Question:           payload.Question,
			TopK:               topK,
			ReasoningProfile:   payload.ReasoningProfile,
			History:            payload.ConversationHistory,
			IdempotencyKey:     idemKey,
			Regenerate:         payload.Regenerate,
			ParentGenerationID: payload.ParentGenerationID,
			TraceID:            w.Header().Get(traceHeader),
		})
		if err != nil {
			writeGenerationStoreError(w, err)
			return
		}
		status := http.StatusCreated
		if res.Replayed {
			status = http.StatusOK
		}
		WriteJSON(w, status, "创建生成任务成功", map[string]interface{}{
			"generation":    res.Generation,
			"generation_id": res.Generation.GenerationID,
			"stream_id":     res.Generation.StreamID,
			"attempt":       res.Generation.Attempt,
			"is_regenerate": res.Generation.IsRegenerate,
			"state":         res.Generation.State,
			"replayed":      res.Replayed,
		})
	})
}

func authorizeExistingGenerationRead(
	w http.ResponseWriter,
	r *http.Request,
	guard businessPermissionGuard,
	genStore docQAGenerationStore,
	kbStore adminKBStore,
	callerID int,
	genID string,
) (adminstore.DocQAGeneration, string, bool) {
	gen, err := genStore.GetGeneration(r.Context(), genID)
	if err != nil {
		writeGenerationStoreError(w, err)
		return adminstore.DocQAGeneration{}, "", false
	}
	if gen.PrincipalID != callerID {
		cid := callerID
		guard.emitRejectionAudit(r, "qa:ask", "generation_access_rejected", "docqa_generation", "rejected", "FORBIDDEN", "principal_mismatch", &cid, r.Header.Get("x-auth-user-name"), nil, map[string]string{"x-kb-id": gen.KBID})
		WriteJSON(w, http.StatusForbidden, "无权访问其他主体的生成任务", map[string]string{"error_code": "FORBIDDEN"})
		return adminstore.DocQAGeneration{}, "", false
	}
	hintKB, hintOK := extractOptionalKBHint(r)
	if !hintOK || (hintKB != "" && hintKB != gen.KBID) {
		cid := callerID
		guard.emitRejectionAudit(r, "qa:ask", "generation_access_rejected", "docqa_generation", "rejected", "KB_CROSS_SCOPE", "kb_hint_mismatch", &cid, r.Header.Get("x-auth-user-name"), nil, map[string]string{"x-kb-id": gen.KBID})
		WriteJSON(w, http.StatusBadRequest, "X-KB-ID 与生成所属知识库冲突", map[string]string{"error_code": "KB_CROSS_SCOPE"})
		return adminstore.DocQAGeneration{}, "", false
	}
	scopeMap := map[string]string{"x-kb-id": gen.KBID}
	if kbStore != nil {
		if item, kbErr := kbStore.GetKnowledgeBase(r.Context(), gen.KBID); kbErr == nil {
			scopeMap = kbScopeMap(item)
		}
	}
	if !guard.checkPermissionWithScope(r, "qa:ask", scopeMap) {
		WriteJSON(w, http.StatusForbidden, "缺少该知识库的问答权限", map[string]string{"error_code": "KB_ACCESS_DENIED"})
		return adminstore.DocQAGeneration{}, "", false
	}
	return gen, hintKB, true
}

func buildDocQAGenerationItemEntrypoint(
	guard businessPermissionGuard,
	genStore docQAGenerationStore,
	hub *generationStreamHub,
	itemHandler http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || genStore == nil {
			itemHandler(w, r)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/docqa/generations/")
		if !strings.HasSuffix(rest, ":cancel") {
			itemHandler(w, r)
			return
		}
		genID := strings.TrimSuffix(rest, ":cancel")
		if genID == "" || strings.Contains(genID, "/") {
			itemHandler(w, r)
			return
		}
		token, hasToken := extractBearerToken(r.Header.Get("Authorization"))
		if !hasToken {
			itemHandler(w, r)
			return
		}
		claims, vErr := newAdminJWTVerifier(guard.cfg.AdminSecretKey).verify(token)
		if vErr != nil || !claims.HasUID || claims.UID < 1 {
			itemHandler(w, r)
			return
		}
		hintKB, hintOK := extractOptionalKBHint(r)
		if !hintOK {
			itemHandler(w, r)
			return
		}
		var expectedAV *int64
		if claims.HasAuthVersion {
			av := claims.AuthVersion
			expectedAV = &av
		}
		updated, err := genStore.CancelGeneration(r.Context(), adminstore.CancelGenerationRequest{
			GenerationID:         genID,
			CallerPrincipalID:    int(claims.UID),
			ExpectedAuthVer:      expectedAV,
			RequireAuthVersion:   guard.cfg.AuthVersionEnforce,
			ExpectedKBID:         hintKB,
			TerminateRevokedOnly: true,
		})
		if errors.Is(err, adminstore.ErrAuthVersionRevoked) {
			if updated.StreamID != "" {
				hub.Notify(updated.StreamID)
			}
			cid := int(claims.UID)
			guard.emitRejectionAudit(r, "qa:ask", "generation_cancel_rejected", "docqa_generation", "rejected", "TOKEN_REVOKED", "revoked_cancel_entrypoint", &cid, claims.Subject, expectedAV, map[string]string{"x-kb-id": hintKB})
			withRouteOwner("go-native", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("WWW-Authenticate", "Bearer")
				WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
			})(w, r)
			return
		}
		if err == nil ||
			errors.Is(err, adminstore.ErrGenerationNotFound) ||
			errors.Is(err, adminstore.ErrGenerationForbidden) ||
			errors.Is(err, adminstore.ErrGenerationCrossScope) {
			itemHandler(w, r)
			return
		}
		withRouteOwner("go-native", func(w http.ResponseWriter, _ *http.Request) {
			WriteJSON(w, http.StatusServiceUnavailable, "认证服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
		})(w, r)
	}
}

func terminateRevokedCancelInRouter(
	w http.ResponseWriter,
	r *http.Request,
	guard businessPermissionGuard,
	genStore docQAGenerationStore,
	hub *generationStreamHub,
	genID string,
	callerID int,
	callerAV *int64,
) {
	if hintKB, hintOK := extractOptionalKBHint(r); hintOK && genStore != nil {
		updated, cErr := genStore.CancelGeneration(r.Context(), adminstore.CancelGenerationRequest{
			GenerationID:         genID,
			CallerPrincipalID:    callerID,
			ExpectedAuthVer:      callerAV,
			RequireAuthVersion:   guard.cfg.AuthVersionEnforce,
			ExpectedKBID:         hintKB,
			TerminateRevokedOnly: true,
		})
		if errors.Is(cErr, adminstore.ErrAuthVersionRevoked) && updated.StreamID != "" {
			hub.Notify(updated.StreamID)
		}
	}
	cid := callerID
	guard.emitRejectionAudit(r, "qa:ask", "generation_cancel_rejected", "docqa_generation", "rejected", "TOKEN_REVOKED", "revoked_cancel_router", &cid, r.Header.Get("x-auth-user-name"), callerAV, nil)
	w.Header().Set("WWW-Authenticate", "Bearer")
	WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
}

func buildDocQAGenerationItemRouter(
	logger *slog.Logger,
	guard businessPermissionGuard,
	genStore docQAGenerationStore,
	kbStore adminKBStore,
	hub *generationStreamHub,
	sseOpts GenerationSSEOptions,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/docqa/generations/")
		if rest == "" {
			WriteJSON(w, http.StatusNotFound, "生成任务不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		// Handle concurrent revocation right after guard.wrap on POST /{id}:cancel (`BLOCKER-10D-02`)
		if r.Method == http.MethodPost && strings.HasSuffix(rest, ":cancel") {
			genID := strings.TrimSuffix(rest, ":cancel")
			if genID == "" || strings.Contains(genID, "/") {
				WriteJSON(w, http.StatusNotFound, "生成任务不存在", map[string]string{"error_code": "NOT_FOUND"})
				return
			}
			if opID, opAV, _, ok := resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce); ok && opID != nil && *opID >= 1 && genStore != nil {
				if lErr := genStore.VerifyPrincipalLiveAuth(r.Context(), *opID, opAV); errors.Is(lErr, adminstore.ErrAuthVersionRevoked) {
					terminateRevokedCancelInRouter(w, r, guard, genStore, hub, genID, *opID, opAV)
					return
				}
			}
		}

		// 1. Live Principal Auth FIRST on all item routes (`BLOCKER-10A-01`)
		callerID, callerAV, ok := resolveLiveCaller(w, r, guard, genStore)
		if !ok {
			return
		}

		if strings.HasSuffix(rest, ":cancel") {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			genID := strings.TrimSuffix(rest, ":cancel")
			if genID == "" || strings.Contains(genID, "/") {
				WriteJSON(w, http.StatusNotFound, "生成任务不存在", map[string]string{"error_code": "NOT_FOUND"})
				return
			}
			gen, hintKB, authOK := authorizeExistingGenerationRead(w, r, guard, genStore, kbStore, callerID, genID)
			if !authOK {
				return
			}
			_ = gen
			updated, err := genStore.CancelGeneration(r.Context(), adminstore.CancelGenerationRequest{
				GenerationID:       genID,
				CallerPrincipalID:  callerID,
				ExpectedAuthVer:    callerAV,
				RequireAuthVersion: guard.cfg.AuthVersionEnforce,
				ExpectedKBID:       hintKB,
			})
			if err != nil {
				if errors.Is(err, adminstore.ErrAuthVersionRevoked) && updated.StreamID != "" {
					hub.Notify(updated.StreamID)
				}
				writeGenerationStoreError(w, err)
				return
			}
			hub.Notify(updated.StreamID)
			WriteJSON(w, http.StatusOK, "取消操作已生效", map[string]interface{}{"generation": updated})
			return
		}

		if strings.HasSuffix(rest, "/events") {
			if r.Method != http.MethodGet {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			genID := strings.TrimSuffix(rest, "/events")
			if genID == "" || strings.Contains(genID, "/") {
				WriteJSON(w, http.StatusNotFound, "生成任务不存在", map[string]string{"error_code": "NOT_FOUND"})
				return
			}
			handleDocQAGenerationEventsSSE(w, r, logger, guard, genStore, kbStore, hub, sseOpts, callerID, callerAV, genID)
			return
		}

		if strings.Contains(rest, "/") {
			WriteJSON(w, http.StatusNotFound, "接口不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		gen, _, authOK := authorizeExistingGenerationRead(w, r, guard, genStore, kbStore, callerID, rest)
		if !authOK {
			return
		}
		WriteJSON(w, http.StatusOK, "获取生成状态成功", map[string]interface{}{"generation": gen})
	})
}

type sseOutboundFrame struct {
	seq      int
	kind     string
	event    string
	dataJSON string
	isError  bool
}

func isTerminalStateStr(state string) bool {
	return state == "completed" || state == "failed" || state == "cancelled"
}

func formatSSEBytes(evName string, seq int, dataJSON string) []byte {
	var b strings.Builder
	if seq > 0 {
		fmt.Fprintf(&b, "id: %d\n", seq)
	}
	fmt.Fprintf(&b, "event: %s\n", evName)
	fmt.Fprintf(&b, "data: %s\n\n", dataJSON)
	return []byte(b.String())
}

func resolveHTTPFlusher(w http.ResponseWriter) (http.Flusher, bool) {
	for cur := w; cur != nil; {
		if flusher, ok := cur.(http.Flusher); ok {
			return flusher, true
		}
		unwrapper, ok := cur.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		cur = unwrapper.Unwrap()
	}
	return nil, false
}

func handleDocQAGenerationEventsSSE(
	w http.ResponseWriter,
	r *http.Request,
	_ *slog.Logger,
	guard businessPermissionGuard,
	genStore docQAGenerationStore,
	kbStore adminKBStore,
	hub *generationStreamHub,
	sseOpts GenerationSSEOptions,
	callerID int,
	callerAV *int64,
	genID string,
) {
	// 2. Syntactic last_seq Parse BEFORE touching docqa_generations (`BLOCKER-10A-01`)
	lastSeq := 0
	if r.URL.Query().Has("last_seq") {
		rawSeq := strings.TrimSpace(r.URL.Query().Get("last_seq"))
		if rawSeq == "" {
			WriteJSON(w, http.StatusBadRequest, "last_seq 不能为空", map[string]string{"error_code": "INVALID_LAST_SEQ"})
			return
		}
		parsed, err := strconv.Atoi(rawSeq)
		if err != nil || parsed < 0 {
			WriteJSON(w, http.StatusBadRequest, "无效的 last_seq 游标", map[string]string{"error_code": "INVALID_LAST_SEQ"})
			return
		}
		lastSeq = parsed
	}

	// 3. Existence, Ownership & Scope (`BLOCKER-10A-01`)
	gen, hintKB, authOK := authorizeExistingGenerationRead(w, r, guard, genStore, kbStore, callerID, genID)
	if !authOK {
		return
	}

	// 4 & 5. Retention/Truncation (`410`) -> Upper-bound high_water_seq (`400`)
	replayRes, err := genStore.CheckStreamReplayAfterCursor(r.Context(), adminstore.ReplayCheckRequest{
		GenerationID:       gen.GenerationID,
		CallerPrincipalID:  callerID,
		ExpectedAuthVer:    callerAV,
		RequireAuthVersion: guard.cfg.AuthVersionEnforce,
		ExpectedKBID:       hintKB,
		LastSeq:            lastSeq,
	})
	if err != nil {
		writeGenerationStoreError(w, err)
		return
	}
	if isTerminalStateStr(replayRes.Generation.State) && !replayRes.HasTerminalEv {
		WriteJSON(w, http.StatusInternalServerError, "终态流缺少持久化终态事件", map[string]string{"error_code": "STREAM_INTEGRITY_ERROR"})
		return
	}

	flusher, ok := resolveHTTPFlusher(w)
	if !ok {
		WriteJSON(w, http.StatusInternalServerError, "当前响应器不支持流式输出", map[string]string{"error_code": "STREAM_UNSUPPORTED"})
		return
	}

	avVal := int64(1)
	if callerAV != nil {
		avVal = *callerAV
	}
	nowFn := sseOpts.NowFn
	if nowFn == nil {
		nowFn = time.Now
	}
	permit := adminstore.IssueSenderPermitAt(callerID, avVal, gen.GenerationID, gen.GenerationEpoch, nowFn(), sseOpts.PermitTTL, "")

	untrackStream, allowed := hub.TrackStream()
	if !allowed {
		guard.emitRejectionAudit(r, "qa:ask", "generation_stream_drain_rejected", "docqa_generation", "rejected", "SERVER_DRAINING", "server_draining", &callerID, r.Header.Get("x-auth-user-name"), callerAV, map[string]string{"x-kb-id": gen.KBID})
		WriteJSON(w, http.StatusServiceUnavailable, "服务正在优雅排空中，流式连接暂不可用", map[string]string{"error_code": "SERVER_DRAINING"})
		return
	}
	defer untrackStream()

	// Register wakeup FIRST before entering DB rescan (`BLOCKER-10A-04`)
	wakeCh, unsub := hub.Subscribe(gen.StreamID)
	defer unsub()

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	streamCtx, cancelStream := context.WithCancel(r.Context())
	defer cancelStream()

	var deliveredMu sync.Mutex
	deliveredCursor := lastSeq
	getDeliveredCursor := func() int {
		deliveredMu.Lock()
		defer deliveredMu.Unlock()
		return deliveredCursor
	}
	markDelivered := func(seq int) {
		if seq <= 0 {
			return
		}
		deliveredMu.Lock()
		if seq > deliveredCursor {
			deliveredCursor = seq
		}
		deliveredMu.Unlock()
	}

	// Persist DB termination on revocation and emit ONLY the persisted `kind='failed'` row (`BLOCKER-10D-01`).
	// Fail closed (`ok=false`) if DB persistence or stream slice lookup fails, or if completed before revocation.
	fetchPersistedRevocationFrame := func(afterSeq int) (sseOutboundFrame, bool) {
		if _, tErr := genStore.TerminateRevokedGeneration(context.Background(), callerID, gen.GenerationID, &afterSeq); tErr != nil {
			return sseOutboundFrame{}, false
		}
		_, revEvents, _, fErr := genStore.FetchGenerationStreamSlice(context.Background(), gen.StreamID, afterSeq)
		if fErr != nil {
			return sseOutboundFrame{}, false
		}
		for _, ev := range revEvents {
			if ev.Seq > afterSeq && ev.Kind == "failed" {
				return sseOutboundFrame{
					seq:      ev.Seq,
					kind:     ev.Kind,
					event:    ev.Kind,
					dataJSON: ev.PayloadJSON,
				}, true
			}
		}
		return sseOutboundFrame{}, false
	}

	frameCh := make(chan sseOutboundFrame, sseOpts.MaxQueueSize)
	doneCh := make(chan struct{})

	go func() {
		defer close(doneCh)
		defer close(frameCh)

		scanCursor := lastSeq
		enqueue := func(frame sseOutboundFrame) bool {
			select {
			case <-streamCtx.Done():
				return false
			default:
			}
			select {
			case <-streamCtx.Done():
				return false
			case frameCh <- frame:
				return true
			default:
				cancelStream()
				return false
			}
		}

		rescan := func() (done bool) {
			if err := permit.Check(nowFn()); err != nil {
				cancelStream()
				return true
			}
			if err := genStore.VerifyPrincipalLiveAuth(streamCtx, callerID, callerAV); err != nil {
				if errors.Is(err, adminstore.ErrAuthVersionRevoked) {
					if revFrame, ok := fetchPersistedRevocationFrame(getDeliveredCursor()); ok {
						enqueue(revFrame)
					}
				}
				return true
			}
			curGen, events, hasTerm, fErr := genStore.FetchGenerationStreamSlice(streamCtx, gen.StreamID, scanCursor)
			if fErr != nil {
				return true
			}
			deliveredTerminal := false
			for _, ev := range events {
				if ev.Seq <= scanCursor {
					continue
				}
				scanCursor = ev.Seq
				if !enqueue(sseOutboundFrame{
					seq:      ev.Seq,
					kind:     ev.Kind,
					event:    ev.Kind,
					dataJSON: ev.PayloadJSON,
				}) {
					return true
				}
				if ev.Kind == "completed" || ev.Kind == "failed" || ev.Kind == "cancelled" {
					deliveredTerminal = true
				}
			}
			if deliveredTerminal {
				return true
			}
			if isTerminalStateStr(curGen.State) {
				if !hasTerm {
					enqueue(sseOutboundFrame{
						event:    "error",
						dataJSON: `{"error_code":"STREAM_INTEGRITY_ERROR","message":"terminal state missing terminal event"}`,
						isError:  true,
					})
				}
				return true
			}
			return false
		}

		// Immediate rescan right after Subscribe() catches missed notifications (`seq 6` after initial `H=5`)
		if rescan() {
			return
		}
		ticker := time.NewTicker(sseOpts.PollInterval)
		defer ticker.Stop()

		drainCh := hub.DrainSignal()
		for {
			select {
			case <-streamCtx.Done():
				return
			case <-drainCh:
				cancelStream()
				return
			case <-wakeCh:
				if rescan() {
					return
				}
			case <-ticker.C:
				if rescan() {
					return
				}
			}
		}
	}()

	for frame := range frameCh {
		if streamCtx.Err() != nil {
			break
		}
		if err := permit.Check(nowFn()); err != nil {
			cancelStream()
			break
		}
		if !frame.isError && (frame.kind == "text_delta" || frame.kind == "citation" || frame.kind == "started") {
			if err := genStore.VerifyPrincipalLiveAuth(r.Context(), callerID, callerAV); err != nil {
				cancelStream()
				if errors.Is(err, adminstore.ErrAuthVersionRevoked) {
					if revFrame, ok := fetchPersistedRevocationFrame(getDeliveredCursor()); ok {
						if _, wErr := w.Write(formatSSEBytes(revFrame.event, revFrame.seq, revFrame.dataJSON)); wErr == nil {
							flusher.Flush()
							markDelivered(revFrame.seq)
						}
					}
				}
				break
			}
		}
		if _, wErr := w.Write(formatSSEBytes(frame.event, frame.seq, frame.dataJSON)); wErr != nil {
			cancelStream()
			break
		}
		flusher.Flush()
		markDelivered(frame.seq)
	}
	<-doneCh
}
