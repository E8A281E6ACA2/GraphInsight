package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/orchestrator"
)

func makeStage19TestJWT(secret string, uid int64, subject string, av int64) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claimsMap := map[string]interface{}{
		"sub":          subject,
		"uid":          uid,
		"av":           av,
		"exp":          time.Now().UTC().Add(time.Hour).Unix(),
	}
	claimsBytes, _ := json.Marshal(claimsMap)
	payload := base64.RawURLEncoding.EncodeToString(claimsBytes)
	signing := header + "." + payload
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(signing))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signing + "." + sig
}

type stage19MockKeyEntry struct {
	rec      adminstore.ScopedAPIKeyRecord
	hash     string
	expired  bool
}

type stage19MockStore struct {
	mu              sync.Mutex
	ownerAuthVer    int64
	ownerActive     bool
	ownerAllowed    bool
	keysByUID       map[string]*stage19MockKeyEntry
	keysByHash      map[string]string
	widgets         map[string]adminstore.EmbedWidgetConfigRecord
	auditEvents     []adminstore.BusinessAuditRequest
	rejectionAudits []adminstore.AuditEventRequest
	snapshotCalls   int
	closedSnaps     int
	enableSnap      bool
}

func newStage19MockStore(enableSnap bool) *stage19MockStore {
	return &stage19MockStore{
		ownerAuthVer: 1,
		ownerActive:  true,
		ownerAllowed: true,
		keysByUID:    make(map[string]*stage19MockKeyEntry),
		keysByHash:   make(map[string]string),
		widgets:      make(map[string]adminstore.EmbedWidgetConfigRecord),
		enableSnap:   enableSnap,
	}
}

func (s *stage19MockStore) NewRequestRedactor(secrets ...string) *adminstore.AuditRedactor {
	return (&adminstore.Client{}).NewRequestRedactor(secrets...)
}
func (s *stage19MockStore) ListModelConfigs(_ context.Context, _ string) ([]adminstore.ModelConfigItem, error) {
	return nil, nil
}
func (s *stage19MockStore) GetModelConfig(_ context.Context, _ string) (adminstore.ModelConfigItem, error) {
	return adminstore.ModelConfigItem{}, nil
}
func (s *stage19MockStore) GetModelConfigProbeTarget(_ context.Context, _ string) (adminstore.ModelConfigProbeTarget, error) {
	return adminstore.ModelConfigProbeTarget{}, nil
}
func (s *stage19MockStore) CreateModelConfigWithAudit(_ context.Context, _ adminstore.ModelConfigCreateRequest, _ adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error) {
	return adminstore.ModelConfigItem{}, nil
}
func (s *stage19MockStore) UpdateModelConfigWithAudit(_ context.Context, _ string, _ adminstore.ModelConfigUpdateRequest, _ adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error) {
	return adminstore.ModelConfigItem{}, nil
}
func (s *stage19MockStore) DeleteModelConfigWithAudit(_ context.Context, _ string, _ adminstore.ModelAuditContext) error {
	return nil
}
func (s *stage19MockStore) RecordModelConfigTestWithAudit(_ context.Context, _ string, _ adminstore.ModelTestResultUpdate, _ adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error) {
	return adminstore.ModelConfigItem{}, nil
}

func (s *stage19MockStore) CheckOpsWriteAllowed(_ context.Context) error { return nil }

func (s *stage19MockStore) RecordBusinessAudit(_ context.Context, req adminstore.BusinessAuditRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auditEvents = append(s.auditEvents, req)
	return nil
}

func (s *stage19MockStore) RecordRejectionAudit(_ context.Context, req adminstore.AuditEventRequest) adminstore.RejectionAuditOutcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejectionAudits = append(s.rejectionAudits, req)
	return adminstore.RejectionAuditOutcome{State: "persisted"}
}

func (s *stage19MockStore) CheckPermission(_ context.Context, subject string, _ string, _ map[string]string) (authz.CheckResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return authz.CheckResult{
		Allowed:     s.ownerAllowed,
		UserID:      1,
		User:        subject,
		Email:       subject + "@example.com",
		AuthVersion: s.ownerAuthVer,
		Reason:      "mock_allow",
	}, nil
}

func (s *stage19MockStore) CheckPermissionWithAuthVersion(_ context.Context, subject string, _ string, _ map[string]string, check adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownerActive || (check.HasAuthVersion && check.AuthVersion != s.ownerAuthVer) {
		return authz.CheckResult{}, authz.ErrTokenRevoked
	}
	return authz.CheckResult{
		Allowed:     s.ownerAllowed,
		UserID:      1,
		User:        subject,
		Email:       subject + "@example.com",
		AuthVersion: s.ownerAuthVer,
		Reason:      "mock_allow",
	}, nil
}

func (s *stage19MockStore) AuthorizedKBIDs(_ context.Context, _ string, _ ...string) ([]string, bool, error) {
	return nil, true, nil
}

func (s *stage19MockStore) AuthorizedKBIDsWithAuthVersion(_ context.Context, _ string, check adminstore.AuthVersionCheck, _ ...string) ([]string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownerActive || (check.HasAuthVersion && check.AuthVersion != s.ownerAuthVer) {
		return nil, false, authz.ErrTokenRevoked
	}
	return nil, true, nil
}

func (s *stage19MockStore) AuthorizeGlobalConfig(ctx context.Context, subject string, perm string, scopeValid func() bool) adminstore.ConfigGlobalAuthzResult {
	return s.AuthorizeGlobalConfigWithAuthVersion(ctx, subject, perm, scopeValid, adminstore.AuthVersionCheck{})
}

func (s *stage19MockStore) AuthorizeGlobalConfigWithAuthVersion(_ context.Context, _ string, _ string, scopeValid func() bool, check adminstore.AuthVersionCheck) adminstore.ConfigGlobalAuthzResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownerActive || (check.HasAuthVersion && check.AuthVersion != s.ownerAuthVer) {
		return adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzIdentityRejected}
	}
	if scopeValid != nil && !scopeValid() {
		return adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzInvalidScope, UserID: 1}
	}
	if !s.ownerAllowed {
		return adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzDenied, UserID: 1}
	}
	return adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 1}
}

func (s *stage19MockStore) CreateScopedAPIKey(_ context.Context, input adminstore.CreateScopedAPIKeyInput) (adminstore.ScopedAPIKeyRecord, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	plaintext, prefix, hash, err := adminstore.GenerateScopedAPIKeySecret()
	if err != nil {
		return adminstore.ScopedAPIKeyRecord{}, "", err
	}
	uid := input.KeyUID
	if uid == "" {
		uid = "ak-" + prefix[8:]
	}
	rpm := input.RateLimitRPM
	if rpm == 0 {
		rpm = 60
	}
	perms := input.Permissions
	if len(perms) == 0 {
		perms = []string{"qa:ask", "graph:read"}
	}
	av := input.AuthVersion
	if av < 1 {
		av = s.ownerAuthVer
	}
	var expStr *string
	expired := false
	if input.ExpiresAt != nil {
		v := input.ExpiresAt.UTC().Format(time.RFC3339)
		expStr = &v
		expired = !input.ExpiresAt.After(time.Now().UTC())
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rec := adminstore.ScopedAPIKeyRecord{
		ID:           int64(len(s.keysByUID) + 1),
		KeyUID:       uid,
		Name:         input.Name,
		Description:  input.Description,
		KeyPrefix:    prefix,
		OwnerUserID:  input.OwnerUserID,
		OwnerSubject: input.OwnerSubject,
		AuthVersion:  av,
		KBIDs:        append([]string(nil), input.KBIDs...),
		AgentUID:     input.AgentUID,
		Permissions:  append([]string(nil), perms...),
		RateLimitRPM: rpm,
		ExpiresAt:    expStr,
		CreatedBy:    input.CreatedBy,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.keysByUID[uid] = &stage19MockKeyEntry{rec: rec, hash: hash, expired: expired}
	s.keysByHash[hash] = uid
	return rec, plaintext, nil
}

func (s *stage19MockStore) ListScopedAPIKeys(_ context.Context) ([]adminstore.ScopedAPIKeyRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]adminstore.ScopedAPIKeyRecord, 0, len(s.keysByUID))
	for _, item := range s.keysByUID {
		out = append(out, item.rec)
	}
	return out, nil
}

func (s *stage19MockStore) GetScopedAPIKey(_ context.Context, keyUID string) (adminstore.ScopedAPIKeyRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.keysByUID[keyUID]
	if !ok {
		return adminstore.ScopedAPIKeyRecord{}, adminstore.ErrAPIKeyNotFound
	}
	return item.rec, nil
}

func (s *stage19MockStore) RevokeScopedAPIKey(_ context.Context, keyUID string, actorID *int) (adminstore.ScopedAPIKeyRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.keysByUID[keyUID]
	if !ok {
		return adminstore.ScopedAPIKeyRecord{}, adminstore.ErrAPIKeyNotFound
	}
	now := time.Now().UTC().Format(time.RFC3339)
	item.rec.RevokedAt = &now
	item.rec.RevokedBy = actorID
	item.rec.UpdatedAt = now
	return item.rec, nil
}

func (s *stage19MockStore) authEntryToPrincipal(entry *stage19MockKeyEntry) (adminstore.AuthenticatedAPIKey, error) {
	if entry.rec.RevokedAt != nil {
		return adminstore.AuthenticatedAPIKey{}, adminstore.ErrAPIKeyRevoked
	}
	if entry.expired {
		return adminstore.AuthenticatedAPIKey{}, adminstore.ErrAPIKeyExpired
	}
	if !s.ownerActive || entry.rec.AuthVersion != s.ownerAuthVer {
		return adminstore.AuthenticatedAPIKey{}, authz.ErrTokenRevoked
	}
	return adminstore.AuthenticatedAPIKey{
		KeyUID:       entry.rec.KeyUID,
		Name:         entry.rec.Name,
		OwnerUserID:  entry.rec.OwnerUserID,
		OwnerSubject: entry.rec.OwnerSubject,
		OwnerEmail:   entry.rec.OwnerSubject + "@example.com",
		AuthVersion:  entry.rec.AuthVersion,
		KBIDs:        append([]string(nil), entry.rec.KBIDs...),
		Permissions:  append([]string(nil), entry.rec.Permissions...),
		RateLimitRPM: entry.rec.RateLimitRPM,
	}, nil
}

func (s *stage19MockStore) AuthenticateAPIKey(_ context.Context, plaintextToken string) (adminstore.AuthenticatedAPIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasPrefix(strings.TrimSpace(plaintextToken), "gi_live_") {
		return adminstore.AuthenticatedAPIKey{}, adminstore.ErrInvalidAPIKey
	}
	hash := adminstore.HashAPIKeyToken(plaintextToken)
	uid, ok := s.keysByHash[hash]
	if !ok {
		return adminstore.AuthenticatedAPIKey{}, adminstore.ErrInvalidAPIKey
	}
	return s.authEntryToPrincipal(s.keysByUID[uid])
}

func (s *stage19MockStore) AuthenticateAPIKeyByUID(_ context.Context, keyUID string) (adminstore.AuthenticatedAPIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.keysByUID[keyUID]
	if !ok {
		return adminstore.AuthenticatedAPIKey{}, adminstore.ErrInvalidAPIKey
	}
	return s.authEntryToPrincipal(entry)
}

func (s *stage19MockStore) RecordAPIKeyUsage(_ context.Context, keyUID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.keysByUID[keyUID]; ok {
		entry.rec.TotalRequests++
	}
	return nil
}

func (s *stage19MockStore) CreateEmbedWidgetConfig(_ context.Context, input adminstore.EmbedWidgetCreateInput) (adminstore.EmbedWidgetConfigRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	uid := input.WidgetUID
	if uid == "" {
		uid = "ew-" + input.Slug
	}
	enabled := true
	if input.IsEnabled != nil {
		enabled = *input.IsEnabled
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rec := adminstore.EmbedWidgetConfigRecord{
		ID:             int64(len(s.widgets) + 1),
		WidgetUID:      uid,
		Name:           input.Name,
		Slug:           input.Slug,
		APIKeyUID:      input.APIKeyUID,
		KBID:           input.KBID,
		AgentUID:       input.AgentUID,
		Title:          input.Title,
		WelcomeMessage: input.WelcomeMessage,
		ThemeMode:      input.ThemeMode,
		PrimaryColor:   input.PrimaryColor,
		AllowedOrigins: append([]string(nil), input.AllowedOrigins...),
		IsEnabled:      enabled,
		CreatedBy:      input.CreatedBy,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if rec.Title == "" {
		rec.Title = "GraphInsight 问答助手"
	}
	if rec.ThemeMode == "" {
		rec.ThemeMode = "light"
	}
	if rec.PrimaryColor == "" {
		rec.PrimaryColor = "#2563EB"
	}
	s.widgets[uid] = rec
	return rec, nil
}

func (s *stage19MockStore) ListEmbedWidgetConfigs(_ context.Context) ([]adminstore.EmbedWidgetConfigRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]adminstore.EmbedWidgetConfigRecord, 0, len(s.widgets))
	for _, w := range s.widgets {
		if w.DeletedAt == nil {
			out = append(out, w)
		}
	}
	return out, nil
}

func (s *stage19MockStore) GetEmbedWidgetConfig(_ context.Context, widgetUID string) (adminstore.EmbedWidgetConfigRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.widgets[widgetUID]
	if !ok || w.DeletedAt != nil {
		return adminstore.EmbedWidgetConfigRecord{}, adminstore.ErrEmbedWidgetNotFound
	}
	return w, nil
}

func (s *stage19MockStore) UpdateEmbedWidgetConfig(_ context.Context, widgetUID string, input adminstore.EmbedWidgetUpdateInput) (adminstore.EmbedWidgetConfigRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.widgets[widgetUID]
	if !ok || w.DeletedAt != nil {
		return adminstore.EmbedWidgetConfigRecord{}, adminstore.ErrEmbedWidgetNotFound
	}
	if input.HasAllowedOrigins {
		w.AllowedOrigins = append([]string(nil), input.AllowedOrigins...)
	}
	if input.Title != nil {
		w.Title = *input.Title
	}
	if input.IsEnabled != nil {
		w.IsEnabled = *input.IsEnabled
	}
	w.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.widgets[widgetUID] = w
	return w, nil
}

func (s *stage19MockStore) SoftDeleteEmbedWidgetConfig(_ context.Context, widgetUID string, _ *int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.widgets[widgetUID]
	if !ok || w.DeletedAt != nil {
		return adminstore.ErrEmbedWidgetNotFound
	}
	now := time.Now().UTC().Format(time.RFC3339)
	w.DeletedAt = &now
	w.IsEnabled = false
	s.widgets[widgetUID] = w
	return nil
}

type stage19SnapStore struct {
	*stage19MockStore
}

func (s *stage19SnapStore) OpenReadSnapshot(_ context.Context, req adminstore.ReadSnapshotRequest) (adminstore.ReadSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshotCalls++
	return adminstore.ReadSnapshot{
		SnapshotID: "snap-stage19-001",
		KBIDs:      req.KBIDs,
		PinIDs:     []string{"101"},
	}, nil
}

func (s *stage19SnapStore) VerifyReadSnapshotActive(_ context.Context, _ adminstore.ReadSnapshot) error {
	return nil
}

func (s *stage19SnapStore) CloseReadSnapshot(_ context.Context, _ adminstore.ReadSnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closedSnaps++
	return nil
}

func TestStage19APIKeysPlaygroundAndEmbedRoutes(t *testing.T) {
	const jwtSecret = "stage19-test-secret-0123456789abcdef"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"code":200,"message":"ok","data":{"answer":"GraphInsight answer","sources":[]}}`)
	}))
	defer upstream.Close()

	orchClient, err := orchestrator.New(config.Config{
		PythonBackendBaseURL: upstream.URL,
		InternalServiceSecret: "internal-tok",
		AdminSecretKey:       jwtSecret,
	})
	if err != nil {
		t.Fatalf("orchestrator.New failed: %v", err)
	}

	baseStore := newStage19MockStore(true)
	snapStore := &stage19SnapStore{stage19MockStore: baseStore}
	cfg := config.Config{
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
		AuthVersionEnforce:     true,
		AdminSecretKey:         jwtSecret,
		InternalServiceSecret:  "internal-tok",
	}
	guard := newBusinessPermissionGuard(cfg, logger, snapStore)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, "healthy", map[string]string{"status": "healthy"})
	})
	mux.HandleFunc("/api/docqa", guard.wrap("qa:ask", buildNativeDocQAHandler(logger, guard, orchClient, nil, newOrchestratorMetrics(), nil, nil, false)))
	apiKeysHandler := buildAdminAPIKeysHandler(cfg, logger, snapStore, snapStore, snapStore, snapStore, mux)
	mux.HandleFunc("/api/v1/admin/api-keys", apiKeysHandler)
	mux.HandleFunc("/api/v1/admin/api-keys/", apiKeysHandler)
	embedAdminHandler := buildAdminEmbedWidgetsHandler(cfg, logger, snapStore, snapStore, snapStore, snapStore)
	mux.HandleFunc("/api/v1/admin/embed/widgets", embedAdminHandler)
	mux.HandleFunc("/api/v1/admin/embed/widgets/", embedAdminHandler)
	mux.HandleFunc("/api/v1/embed/widgets/", buildPublicEmbedAPIHandler(logger, guard, snapStore, orchClient, nil, nil, false))
	mux.HandleFunc("/embed/", buildPublicEmbedShellHandler(snapStore))

	adminJWT := makeStage19TestJWT(jwtSecret, 1, "admin", 1)

	// 1. Create scoped API key -> copy-once plaintext revealed, absent from list & audit ledger
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/api-keys", strings.NewReader(`{
		"name":"partner-key",
		"kb_ids":["kb-alpha"],
		"permissions":["qa:ask","graph:read"],
		"rate_limit_rpm":2
	}`))
	createReq.Header.Set("Authorization", "Bearer "+adminJWT)
	createRec := httptest.NewRecorder()
	mux.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create api key expected 201, got %d body=%s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Data struct {
			APIKey       adminstore.ScopedAPIKeyRecord `json:"api_key"`
			PlaintextKey string                        `json:"plaintext_key"`
		} `json:"data"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	plaintext := createResp.Data.PlaintextKey
	keyUID := createResp.Data.APIKey.KeyUID
	if !strings.HasPrefix(plaintext, "gi_live_") {
		t.Fatalf("expected plaintext gi_live_ key once, got %q", plaintext)
	}

	// List API keys must never contain plaintext or key_hash
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/api-keys", nil)
	listReq.Header.Set("Authorization", "Bearer "+adminJWT)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || strings.Contains(listRec.Body.String(), plaintext) || strings.Contains(listRec.Body.String(), "key_hash") {
		t.Fatalf("list leaked secret or failed: code=%d body=%s", listRec.Code, listRec.Body.String())
	}

	// 2. Scoped DocQA with X-API-Key: in-scope 200 + ReadSnapshot verified & closed; out-of-scope 403 API_KEY_SCOPE_DENIED
	okQA := httptest.NewRequest(http.MethodPost, "/api/docqa", strings.NewReader(`{"question":"hello","kb_id":"kb-alpha"}`))
	okQA.Header.Set("X-API-Key", plaintext)
	okQARec := httptest.NewRecorder()
	mux.ServeHTTP(okQARec, okQA)
	if okQARec.Code != http.StatusOK || okQARec.Header().Get("X-Read-Snapshot-ID") == "" {
		t.Fatalf("expected in-scope docqa 200 with snapshot header, got %d headers=%v body=%s", okQARec.Code, okQARec.Header(), okQARec.Body.String())
	}
	if snapStore.snapshotCalls != 1 || snapStore.closedSnaps != 1 {
		t.Fatalf("expected ReadSnapshot open+close=1/1, got %d/%d", snapStore.snapshotCalls, snapStore.closedSnaps)
	}

	deniedQA := httptest.NewRequest(http.MethodPost, "/api/docqa", strings.NewReader(`{"question":"hack","kb_id":"kb-secret"}`))
	deniedQA.Header.Set("Authorization", "Bearer "+plaintext)
	deniedQARec := httptest.NewRecorder()
	mux.ServeHTTP(deniedQARec, deniedQA)
	if deniedQARec.Code != http.StatusForbidden || !strings.Contains(deniedQARec.Body.String(), "API_KEY_SCOPE_DENIED") {
		t.Fatalf("expected 403 API_KEY_SCOPE_DENIED, got %d body=%s", deniedQARec.Code, deniedQARec.Body.String())
	}

	// 3. Rate limit RPM=2 -> 3rd call hits 429 RATE_LIMITED
	rateReq := httptest.NewRequest(http.MethodPost, "/api/docqa", strings.NewReader(`{"question":"q3","kb_id":"kb-alpha"}`))
	rateReq.Header.Set("X-API-Key", plaintext)
	rateRec := httptest.NewRecorder()
	mux.ServeHTTP(rateRec, rateReq)
	if rateRec.Code != http.StatusTooManyRequests || !strings.Contains(rateRec.Body.String(), "RATE_LIMITED") || rateRec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 RATE_LIMITED, got %d headers=%v body=%s", rateRec.Code, rateRec.Header(), rateRec.Body.String())
	}

	// 4. Playground SSRF block & safe execution with scrubbed audit log
	ssrfReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/api-keys/playground", strings.NewReader(`{"method":"GET","path":"/api/v1/admin/users","api_key":"`+plaintext+`"}`))
	ssrfReq.Header.Set("Authorization", "Bearer "+adminJWT)
	ssrfRec := httptest.NewRecorder()
	mux.ServeHTTP(ssrfRec, ssrfReq)
	if ssrfRec.Code != http.StatusBadRequest || !strings.Contains(ssrfRec.Body.String(), "INVALID_PLAYGROUND_PATH") {
		t.Fatalf("expected 400 INVALID_PLAYGROUND_PATH, got %d body=%s", ssrfRec.Code, ssrfRec.Body.String())
	}

	pgReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/api-keys/playground", strings.NewReader(`{"method":"GET","path":"/api/health","api_key":"`+plaintext+`"}`))
	pgReq.Header.Set("Authorization", "Bearer "+adminJWT)
	pgRec := httptest.NewRecorder()
	mux.ServeHTTP(pgRec, pgReq)
	if pgRec.Code != http.StatusOK || !strings.Contains(pgRec.Body.String(), `"status_code":200`) {
		t.Fatalf("expected playground /api/health 200, got %d body=%s", pgRec.Code, pgRec.Body.String())
	}
	auditDump, _ := json.Marshal(snapStore.auditEvents)
	if strings.Contains(string(auditDump), plaintext) {
		t.Fatalf("plaintext key leaked into audit events: %s", string(auditDump))
	}

	// 5. Embed widget CRUD (reject bad origin, accept normalized origin) + Public /config, /chat, /embed/{uid}
	widKeyRec, _, err := snapStore.CreateScopedAPIKey(context.Background(), adminstore.CreateScopedAPIKeyInput{
		Name: "widget-key", OwnerUserID: 1, OwnerSubject: "admin", AuthVersion: 1,
		KBIDs: []string{"kb-alpha"}, Permissions: []string{"qa:ask", "graph:read"}, RateLimitRPM: 30,
	})
	if err != nil {
		t.Fatalf("create widget api key failed: %v", err)
	}
	widgetKeyUID := widKeyRec.KeyUID
	badWidReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/embed/widgets", strings.NewReader(`{
		"name":"bad","slug":"bad","api_key_uid":"`+widgetKeyUID+`","kb_id":"kb-alpha",
		"allowed_origins":["https://*.example.com"]
	}`))
	badWidReq.Header.Set("Authorization", "Bearer "+adminJWT)
	badWidRec := httptest.NewRecorder()
	mux.ServeHTTP(badWidRec, badWidReq)
	if badWidRec.Code != http.StatusBadRequest || !strings.Contains(badWidRec.Body.String(), "INVALID_ORIGIN") {
		t.Fatalf("expected 400 INVALID_ORIGIN, got %d body=%s", badWidRec.Code, badWidRec.Body.String())
	}

	okWidReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/embed/widgets", strings.NewReader(`{
		"name":"Help Portal","slug":"help-portal","api_key_uid":"`+widgetKeyUID+`","kb_id":"kb-alpha",
		"title":"Partner Helper","welcome_message":"Hi!","theme_mode":"light","primary_color":"#0F5132",
		"allowed_origins":["https://Portal.Example.COM:443/"]
	}`))
	okWidReq.Header.Set("Authorization", "Bearer "+adminJWT)
	okWidRec := httptest.NewRecorder()
	mux.ServeHTTP(okWidRec, okWidReq)
	if okWidRec.Code != http.StatusCreated {
		t.Fatalf("create embed widget expected 201, got %d body=%s", okWidRec.Code, okWidRec.Body.String())
	}
	var widResp struct {
		Data struct {
			Widget adminstore.EmbedWidgetConfigRecord `json:"widget"`
		} `json:"data"`
	}
	_ = json.Unmarshal(okWidRec.Body.Bytes(), &widResp)
	widgetUID := widResp.Data.Widget.WidgetUID

	// Public /config: allowed origin 200 + no internal leakage; evil origin 403 EMBED_ORIGIN_DENIED
	cfgReq := httptest.NewRequest(http.MethodGet, "/api/v1/embed/widgets/"+widgetUID+"/config", nil)
	cfgReq.Header.Set("Origin", "https://portal.example.com")
	cfgRec := httptest.NewRecorder()
	mux.ServeHTTP(cfgRec, cfgReq)
	if cfgRec.Code != http.StatusOK {
		t.Fatalf("public config expected 200, got %d body=%s", cfgRec.Code, cfgRec.Body.String())
	}
	if csp := cfgRec.Header().Get("Content-Security-Policy"); csp != "frame-ancestors 'self' https://portal.example.com" {
		t.Fatalf("unexpected CSP header: %q", csp)
	}
	if cfgRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing X-Content-Type-Options: nosniff")
	}
	if strings.Contains(cfgRec.Body.String(), "api_key_uid") || strings.Contains(cfgRec.Body.String(), "allowed_origins") || strings.Contains(cfgRec.Body.String(), "owner_user_id") {
		t.Fatalf("public config leaked internal fields: %s", cfgRec.Body.String())
	}

	evilCfgReq := httptest.NewRequest(http.MethodGet, "/api/v1/embed/widgets/"+widgetUID+"/config", nil)
	evilCfgReq.Header.Set("Origin", "https://evil.example.com")
	evilCfgRec := httptest.NewRecorder()
	mux.ServeHTTP(evilCfgRec, evilCfgReq)
	if evilCfgRec.Code != http.StatusForbidden || !strings.Contains(evilCfgRec.Body.String(), "EMBED_ORIGIN_DENIED") {
		t.Fatalf("expected 403 EMBED_ORIGIN_DENIED, got %d body=%s", evilCfgRec.Code, evilCfgRec.Body.String())
	}

	// Public /chat with allowed Origin -> 200, wrong Origin -> 403 EMBED_ORIGIN_DENIED
	chatOK := httptest.NewRequest(http.MethodPost, "/api/v1/embed/widgets/"+widgetUID+"/chat", strings.NewReader(`{"question":"What is GraphInsight?"}`))
	chatOK.Header.Set("Origin", "https://portal.example.com")
	chatOKRec := httptest.NewRecorder()
	mux.ServeHTTP(chatOKRec, chatOK)
	if chatOKRec.Code != http.StatusOK || !strings.Contains(chatOKRec.Body.String(), "GraphInsight answer") {
		t.Fatalf("public chat expected 200, got %d body=%s", chatOKRec.Code, chatOKRec.Body.String())
	}
	chatEvil := httptest.NewRequest(http.MethodPost, "/api/v1/embed/widgets/"+widgetUID+"/chat", strings.NewReader(`{"question":"hack"}`))
	chatEvil.Header.Set("Origin", "https://evil.example.com")
	chatEvilRec := httptest.NewRecorder()
	mux.ServeHTTP(chatEvilRec, chatEvil)
	if chatEvilRec.Code != http.StatusForbidden || !strings.Contains(chatEvilRec.Body.String(), "EMBED_ORIGIN_DENIED") {
		t.Fatalf("public chat evil origin expected 403 EMBED_ORIGIN_DENIED, got %d body=%s", chatEvilRec.Code, chatEvilRec.Body.String())
	}

	// Empty allowed_origins widget -> fail closed 403 EMBED_ORIGIN_DENIED with frame-ancestors 'none'
	emptyWidReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/embed/widgets", strings.NewReader(`{
		"name":"Closed Widget","slug":"closed-widget","api_key_uid":"`+keyUID+`","kb_id":"kb-alpha",
		"allowed_origins":[]
	}`))
	emptyWidReq.Header.Set("Authorization", "Bearer "+adminJWT)
	emptyWidRec := httptest.NewRecorder()
	mux.ServeHTTP(emptyWidRec, emptyWidReq)
	if emptyWidRec.Code == http.StatusCreated {
		var ewResp struct {
			Data struct {
				Widget adminstore.EmbedWidgetConfigRecord `json:"widget"`
			} `json:"data"`
		}
		_ = json.Unmarshal(emptyWidRec.Body.Bytes(), &ewResp)
		closedChat := httptest.NewRequest(http.MethodPost, "/api/v1/embed/widgets/"+ewResp.Data.Widget.WidgetUID+"/chat", strings.NewReader(`{"question":"hi"}`))
		closedChat.Header.Set("Origin", "https://portal.example.com")
		closedChatRec := httptest.NewRecorder()
		mux.ServeHTTP(closedChatRec, closedChat)
		if closedChatRec.Code != http.StatusForbidden || closedChatRec.Header().Get("Content-Security-Policy") != "frame-ancestors 'none'" {
			t.Fatalf("empty allowlist widget expected 403 + frame-ancestors 'none', got %d csp=%q", closedChatRec.Code, closedChatRec.Header().Get("Content-Security-Policy"))
		}
	}

	// Public HTML /embed/{uid}
	shellReq := httptest.NewRequest(http.MethodGet, "/embed/"+widgetUID, nil)
	shellRec := httptest.NewRecorder()
	mux.ServeHTTP(shellRec, shellReq)
	if shellRec.Code != http.StatusOK || shellRec.Header().Get("Content-Security-Policy") != "frame-ancestors 'self' https://portal.example.com" || shellRec.Header().Get("X-Frame-Options") == "ALLOWALL" {
		t.Fatalf("unexpected /embed shell response: code=%d headers=%v", shellRec.Code, shellRec.Header())
	}

	// Revoke key -> immediate 401 API_KEY_REVOKED
	revReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/api-keys/"+keyUID+"/revoke", nil)
	revReq.Header.Set("Authorization", "Bearer "+adminJWT)
	revRec := httptest.NewRecorder()
	mux.ServeHTTP(revRec, revReq)
	if revRec.Code != http.StatusOK {
		t.Fatalf("revoke expected 200, got %d body=%s", revRec.Code, revRec.Body.String())
	}
	afterRevQA := httptest.NewRequest(http.MethodPost, "/api/docqa", strings.NewReader(`{"question":"after-revoke","kb_id":"kb-alpha"}`))
	afterRevQA.Header.Set("X-API-Key", plaintext)
	afterRevQARec := httptest.NewRecorder()
	mux.ServeHTTP(afterRevQARec, afterRevQA)
	if afterRevQARec.Code != http.StatusUnauthorized || !strings.Contains(afterRevQARec.Body.String(), "API_KEY_REVOKED") {
		t.Fatalf("expected 401 API_KEY_REVOKED after revoke, got %d body=%s", afterRevQARec.Code, afterRevQARec.Body.String())
	}

	// Missing permission -> 403 API_KEY_PERMISSION_DENIED
	_, tokReadOnly, _ := snapStore.CreateScopedAPIKey(context.Background(), adminstore.CreateScopedAPIKeyInput{
		Name: "ro-key", OwnerUserID: 1, OwnerSubject: "admin", AuthVersion: 1,
		KBIDs: []string{"kb-alpha"}, Permissions: []string{"graph:read"}, RateLimitRPM: 10,
	})
	roReq := httptest.NewRequest(http.MethodPost, "/api/docqa", strings.NewReader(`{"question":"q","kb_id":"kb-alpha"}`))
	roReq.Header.Set("X-API-Key", tokReadOnly)
	roRec := httptest.NewRecorder()
	mux.ServeHTTP(roRec, roReq)
	if roRec.Code != http.StatusForbidden || !strings.Contains(roRec.Body.String(), "API_KEY_PERMISSION_DENIED") {
		t.Fatalf("expected 403 API_KEY_PERMISSION_DENIED, got %d body=%s", roRec.Code, roRec.Body.String())
	}

	// Expired key -> 401 API_KEY_EXPIRED
	past := time.Now().UTC().Add(-time.Hour)
	_, tokExpired, _ := snapStore.CreateScopedAPIKey(context.Background(), adminstore.CreateScopedAPIKeyInput{
		Name: "exp-key", OwnerUserID: 1, OwnerSubject: "admin", AuthVersion: 1,
		KBIDs: []string{"kb-alpha"}, Permissions: []string{"qa:ask"}, RateLimitRPM: 10, ExpiresAt: &past,
	})
	expReq := httptest.NewRequest(http.MethodPost, "/api/docqa", strings.NewReader(`{"question":"q","kb_id":"kb-alpha"}`))
	expReq.Header.Set("X-API-Key", tokExpired)
	expRec := httptest.NewRecorder()
	mux.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusUnauthorized || !strings.Contains(expRec.Body.String(), "API_KEY_EXPIRED") {
		t.Fatalf("expected 401 API_KEY_EXPIRED, got %d body=%s", expRec.Code, expRec.Body.String())
	}

	// Owner auth_version bump -> 401 TOKEN_REVOKED
	_, tokAV, _ := snapStore.CreateScopedAPIKey(context.Background(), adminstore.CreateScopedAPIKeyInput{
		Name: "av-key", OwnerUserID: 1, OwnerSubject: "admin", AuthVersion: 1,
		KBIDs: []string{"kb-alpha"}, Permissions: []string{"qa:ask"}, RateLimitRPM: 10,
	})
	snapStore.mu.Lock()
	snapStore.ownerAuthVer = 2
	snapStore.mu.Unlock()
	avReq := httptest.NewRequest(http.MethodPost, "/api/docqa", strings.NewReader(`{"question":"q","kb_id":"kb-alpha"}`))
	avReq.Header.Set("X-API-Key", tokAV)
	avRec := httptest.NewRecorder()
	mux.ServeHTTP(avRec, avReq)
	if avRec.Code != http.StatusUnauthorized || !strings.Contains(avRec.Body.String(), "TOKEN_REVOKED") {
		t.Fatalf("expected 401 TOKEN_REVOKED on owner auth_version bump, got %d body=%s", avRec.Code, avRec.Body.String())
	}

	// Gracefully works with nil snapshot store (ADV-19A-03)
	nilSnapGuard := newBusinessPermissionGuard(cfg, logger, baseStore)
	k2, tok2, _ := baseStore.CreateScopedAPIKey(context.Background(), adminstore.CreateScopedAPIKeyInput{
		Name:         "nil-snap-key",
		OwnerUserID:  1,
		OwnerSubject: "admin",
		AuthVersion:  2,
		KBIDs:        []string{"kb-alpha"},
		Permissions:  []string{"qa:ask"},
		RateLimitRPM: 10,
	})
	_ = k2
	nilSnapMux := http.NewServeMux()
	nilSnapMux.HandleFunc("/api/docqa", nilSnapGuard.wrap("qa:ask", buildNativeDocQAHandler(logger, nilSnapGuard, orchClient, nil, newOrchestratorMetrics(), nil, nil, false)))
	nsReq := httptest.NewRequest(http.MethodPost, "/api/docqa", strings.NewReader(`{"question":"no snap","kb_id":"kb-alpha"}`))
	nsReq.Header.Set("X-API-Key", tok2)
	nsRec := httptest.NewRecorder()
	nilSnapMux.ServeHTTP(nsRec, nsReq)
	if nsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with nil snapshot store (ADV-19A-03), got %d body=%s", nsRec.Code, nsRec.Body.String())
	}
}
