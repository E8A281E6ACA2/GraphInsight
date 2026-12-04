package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type parserMockStore struct {
	*stage19SnapStore
	writeFreeze bool
	engines     map[string]adminstore.ParserEngineRecord
	secrets     map[string]string
	seq         int
}

func newParserMockStore() *parserMockStore {
	s := &parserMockStore{
		stage19SnapStore: &stage19SnapStore{stage19MockStore: newStage19MockStore(true)},
		engines:          make(map[string]adminstore.ParserEngineRecord),
		secrets:          make(map[string]string),
	}
	now := time.Now().UTC().Format(time.RFC3339)
	s.engines["builtin-native-default"] = adminstore.ParserEngineRecord{
		ID:                  1,
		EngineUID:           "builtin-native-default",
		Name:                "GraphInsight Builtin Native",
		Provider:            "native",
		DeploymentMode:      "builtin",
		SupportedExtensions: []string{"pdf", "docx", "md", "txt"},
		FallbackPolicy:      "fallback_native",
		TimeoutSeconds:      120,
		ExtraConfig:         map[string]interface{}{},
		IsBuiltin:           true,
		IsDefault:           true,
		IsEnabled:           true,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	return s
}

func (m *parserMockStore) CheckOpsWriteAllowed(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeFreeze {
		return adminstore.ErrOpsWriteFrozen
	}
	return nil
}

func (m *parserMockStore) ListParserEngines(_ context.Context) ([]adminstore.ParserEngineRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]adminstore.ParserEngineRecord, 0, len(m.engines))
	for _, e := range m.engines {
		out = append(out, e)
	}
	return out, nil
}

func (m *parserMockStore) GetParserEngine(_ context.Context, uid string) (adminstore.ParserEngineRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.engines[uid]
	if !ok {
		return adminstore.ParserEngineRecord{}, adminstore.ErrParserEngineNotFound
	}
	return e, nil
}

func (m *parserMockStore) GetParserEngineWithSecret(_ context.Context, uid, adminSecretKey string) (adminstore.ParserEngineRecord, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.engines[uid]
	if !ok {
		return adminstore.ParserEngineRecord{}, "", adminstore.ErrParserEngineNotFound
	}
	enc := m.secrets[uid]
	if enc == "" {
		return e, "", nil
	}
	plain, err := adminstore.DecryptModelAPIKey(adminSecretKey, enc)
	return e, plain, err
}

func (m *parserMockStore) CreateParserEngine(_ context.Context, in adminstore.CreateParserEngineInput, adminSecretKey string) (adminstore.ParserEngineRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	uid := in.EngineUID
	if uid == "" {
		uid = "pe_" + string(rune('a'+m.seq))
	}
	masked := ""
	hasKey := false
	if strings.TrimSpace(in.APIKey) != "" {
		enc, err := adminstore.EncryptModelAPIKey(adminSecretKey, in.APIKey)
		if err != nil {
			return adminstore.ParserEngineRecord{}, err
		}
		m.secrets[uid] = enc
		masked = adminstore.MaskModelAPIKey(in.APIKey)
		hasKey = true
	}
	fb := in.FallbackPolicy
	if fb == "" {
		fb = "fallback_native"
	}
	to := in.TimeoutSeconds
	if to == 0 {
		to = 120
	}
	ep := in.EndpointPath
	if ep == "" {
		ep = "/file_parse"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rec := adminstore.ParserEngineRecord{
		ID:                  int64(m.seq + 1),
		EngineUID:           uid,
		Name:                in.Name,
		Provider:            in.Provider,
		DeploymentMode:      in.DeploymentMode,
		BaseURL:             strings.TrimRight(in.BaseURL, "/"),
		EndpointPath:        ep,
		HasAPIKey:           hasKey,
		APIKeyMasked:        masked,
		SupportedExtensions: []string{"pdf"},
		FallbackPolicy:      fb,
		TimeoutSeconds:      to,
		ExtraConfig:         map[string]interface{}{},
		IsEnabled:           true,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	m.engines[uid] = rec
	return rec, nil
}

func (m *parserMockStore) UpdateParserEngine(_ context.Context, uid string, in adminstore.UpdateParserEngineInput, adminSecretKey string) (adminstore.ParserEngineRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.engines[uid]
	if !ok {
		return adminstore.ParserEngineRecord{}, adminstore.ErrParserEngineNotFound
	}
	if in.Name != nil {
		e.Name = *in.Name
	}
	if in.FallbackPolicy != nil {
		e.FallbackPolicy = *in.FallbackPolicy
	}
	if in.ClearAPIKey {
		delete(m.secrets, uid)
		e.HasAPIKey = false
		e.APIKeyMasked = ""
	} else if in.APIKey != nil && strings.TrimSpace(*in.APIKey) != "" {
		enc, _ := adminstore.EncryptModelAPIKey(adminSecretKey, *in.APIKey)
		m.secrets[uid] = enc
		e.HasAPIKey = true
		e.APIKeyMasked = adminstore.MaskModelAPIKey(*in.APIKey)
	}
	m.engines[uid] = e
	return e, nil
}

func (m *parserMockStore) SetDefaultParserEngine(_ context.Context, uid string) (adminstore.ParserEngineRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	target, ok := m.engines[uid]
	if !ok {
		return adminstore.ParserEngineRecord{}, adminstore.ErrParserEngineNotFound
	}
	for k, e := range m.engines {
		e.IsDefault = false
		m.engines[k] = e
	}
	target.IsDefault = true
	target.IsEnabled = true
	m.engines[uid] = target
	return target, nil
}

func (m *parserMockStore) SoftDeleteParserEngine(_ context.Context, uid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.engines[uid]
	if !ok {
		return adminstore.ErrParserEngineNotFound
	}
	if e.IsBuiltin {
		return adminstore.ErrBuiltinEngineProtected
	}
	delete(m.engines, uid)
	return nil
}

func (m *parserMockStore) UpdateParserEngineHealth(_ context.Context, uid, status, version, healthErr string) (adminstore.ParserEngineRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.engines[uid]
	if !ok {
		return adminstore.ParserEngineRecord{}, adminstore.ErrParserEngineNotFound
	}
	e.LastHealthStatus = &status
	e.LastHealthVersion = &version
	e.LastHealthError = &healthErr
	m.engines[uid] = e
	return e, nil
}

func TestStage23ParsersSSRFModesCompareFallbackAndGuards(t *testing.T) {
	const jwtSecret = "stage23-parser-test-secret"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newParserMockStore()
	cfg := config.Config{
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		AdminSecretKey:             jwtSecret,
		OpsWriteFreezeCheckEnabled: true,
	}

	mux := http.NewServeMux()
	h := buildAdminParsersHandler(cfg, logger, store, store, store, store)
	mux.HandleFunc("/api/v1/admin/parsers", h)
	mux.HandleFunc("/api/v1/admin/parsers/", h)
	guarded := OpsWriteFreezeGuard(cfg, store, logger, mux)
	adminJWT := makeStage19TestJWT(jwtSecret, 1, "admin", 1)

	// 1. Scoped header X-KB-ID must be rejected with 400 INVALID_SCOPE
	reqScope := httptest.NewRequest(http.MethodGet, "/api/v1/admin/parsers", nil)
	reqScope.Header.Set("Authorization", "Bearer "+adminJWT)
	reqScope.Header.Set("X-KB-ID", "kb-1")
	recScope := httptest.NewRecorder()
	guarded.ServeHTTP(recScope, reqScope)
	if recScope.Code != http.StatusBadRequest || !strings.Contains(recScope.Body.String(), "INVALID_SCOPE") {
		t.Fatalf("expected 400 INVALID_SCOPE, got %d body=%s", recScope.Code, recScope.Body.String())
	}

	// 2. Builtin deletion blocked with 409 CANNOT_DELETE_BUILTIN_ENGINE
	reqDelBuiltin := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/parsers/builtin-native-default", nil)
	reqDelBuiltin.Header.Set("Authorization", "Bearer "+adminJWT)
	recDelBuiltin := httptest.NewRecorder()
	guarded.ServeHTTP(recDelBuiltin, reqDelBuiltin)
	if recDelBuiltin.Code != http.StatusConflict || !strings.Contains(recDelBuiltin.Body.String(), "CANNOT_DELETE_BUILTIN_ENGINE") {
		t.Fatalf("expected 409 CANNOT_DELETE_BUILTIN_ENGINE, got %d body=%s", recDelBuiltin.Code, recDelBuiltin.Body.String())
	}

	// 3. SSRF Mode Enforcement:
	// - cloud_api MUST reject 127.0.0.1 and 169.254.169.254 and [fd00:ec2::254]
	for _, badCloudURL := range []string{
		"http://127.0.0.1:8009",
		"http://169.254.169.254/latest",
		"http://[fe80::1]:8009",
		"http://[fd00:ec2::254]/latest",
	} {
		reqSSRF := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers", strings.NewReader(`{
			"name":"Bad Cloud","provider":"mineru","deployment_mode":"cloud_api","base_url":"`+badCloudURL+`"
		}`))
		reqSSRF.Header.Set("Authorization", "Bearer "+adminJWT)
		recSSRF := httptest.NewRecorder()
		guarded.ServeHTTP(recSSRF, reqSSRF)
		if recSSRF.Code != http.StatusBadRequest || !strings.Contains(recSSRF.Body.String(), "SSRF_BLOCKED") {
			t.Fatalf("expected 400 SSRF_BLOCKED for cloud_api %s, got %d body=%s", badCloudURL, recSSRF.Code, recSSRF.Body.String())
		}
	}
	// - local_self_hosted MUST still hard-block link-local 169.254.169.254 & fe80 & fd00:ec2::254
	for _, badLocalURL := range []string{
		"http://169.254.169.254/latest",
		"http://[fe80::1]:8009",
		"http://[fd00:ec2::254]/latest",
	} {
		reqSSRF := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers", strings.NewReader(`{
			"name":"Bad Local","provider":"mineru","deployment_mode":"local_self_hosted","base_url":"`+badLocalURL+`"
		}`))
		reqSSRF.Header.Set("Authorization", "Bearer "+adminJWT)
		recSSRF := httptest.NewRecorder()
		guarded.ServeHTTP(recSSRF, reqSSRF)
		if recSSRF.Code != http.StatusBadRequest || !strings.Contains(recSSRF.Body.String(), "SSRF_BLOCKED") {
			t.Fatalf("expected 400 SSRF_BLOCKED for local_self_hosted %s, got %d body=%s", badLocalURL, recSSRF.Code, recSSRF.Body.String())
		}
	}

	// 4. Local self-hosted MinerU mock server (127.0.0.1) succeeds on probe & compare!
	mineruSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("X-Parser-Version", "mineru-1.3.0")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		if r.URL.Path == "/file_parse" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"markdown":"# Parsed by MinerU\n\nStructured table and equation output."}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mineruSrv.Close()

	rawSecret := "sk_mineru_local_secret_987654"
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers", strings.NewReader(`{
		"engine_uid":"pe-mineru-local","name":"Local MinerU","provider":"mineru",
		"deployment_mode":"local_self_hosted","base_url":"`+mineruSrv.URL+`",
		"api_key":"`+rawSecret+`","fallback_policy":"fallback_native"
	}`))
	reqCreate.Header.Set("Authorization", "Bearer "+adminJWT)
	recCreate := httptest.NewRecorder()
	guarded.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 create local mineru, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}
	if strings.Contains(recCreate.Body.String(), rawSecret) {
		t.Fatalf("response leaked plaintext api_key")
	}

	// Probe succeeds on local_self_hosted 127.0.0.1
	reqProbe := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers/pe-mineru-local/probe", nil)
	reqProbe.Header.Set("Authorization", "Bearer "+adminJWT)
	recProbe := httptest.NewRecorder()
	guarded.ServeHTTP(recProbe, reqProbe)
	if recProbe.Code != http.StatusOK || !strings.Contains(recProbe.Body.String(), `"healthy"`) {
		t.Fatalf("expected 200 healthy probe, got %d body=%s", recProbe.Code, recProbe.Body.String())
	}

	// Compare returns both baseline and MinerU markdown
	reqCmp := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers/compare", strings.NewReader(`{
		"filename":"paper.pdf","sample_text":"Hello GraphInsight","engine_uid":"pe-mineru-local"
	}`))
	reqCmp.Header.Set("Authorization", "Bearer "+adminJWT)
	recCmp := httptest.NewRecorder()
	guarded.ServeHTTP(recCmp, reqCmp)
	if recCmp.Code != http.StatusOK || !strings.Contains(recCmp.Body.String(), "Parsed by MinerU") {
		t.Fatalf("expected 200 compare with MinerU output, got %d body=%s", recCmp.Code, recCmp.Body.String())
	}

	// 5. Fallback vs strict_fail when remote MinerU stops
	mineruSrv.Close()
	reqCmpFallback := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers/compare", strings.NewReader(`{
		"filename":"paper.pdf","sample_text":"Hello GraphInsight","engine_uid":"pe-mineru-local"
	}`))
	reqCmpFallback.Header.Set("Authorization", "Bearer "+adminJWT)
	recCmpFallback := httptest.NewRecorder()
	guarded.ServeHTTP(recCmpFallback, reqCmpFallback)
	if recCmpFallback.Code != http.StatusOK || !strings.Contains(recCmpFallback.Body.String(), `"fallback_applied":true`) {
		t.Fatalf("expected 200 fallback_applied:true, got %d body=%s", recCmpFallback.Code, recCmpFallback.Body.String())
	}

	// Switch to strict_fail -> compare returns 502 PARSER_COMPARE_FAILED
	reqStrict := httptest.NewRequest(http.MethodPut, "/api/v1/admin/parsers/pe-mineru-local", strings.NewReader(`{"fallback_policy":"strict_fail"}`))
	reqStrict.Header.Set("Authorization", "Bearer "+adminJWT)
	recStrict := httptest.NewRecorder()
	guarded.ServeHTTP(recStrict, reqStrict)
	if recStrict.Code != http.StatusOK {
		t.Fatalf("expected 200 update strict_fail, got %d", recStrict.Code)
	}

	reqCmpStrict := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers/compare", strings.NewReader(`{
		"filename":"paper.pdf","sample_text":"Hello GraphInsight","engine_uid":"pe-mineru-local"
	}`))
	reqCmpStrict.Header.Set("Authorization", "Bearer "+adminJWT)
	recCmpStrict := httptest.NewRecorder()
	guarded.ServeHTTP(recCmpStrict, reqCmpStrict)
	if recCmpStrict.Code != http.StatusBadGateway || !strings.Contains(recCmpStrict.Body.String(), "PARSER_COMPARE_FAILED") {
		t.Fatalf("expected 502 PARSER_COMPARE_FAILED, got %d body=%s", recCmpStrict.Code, recCmpStrict.Body.String())
	}

	// 6. Deploy guide + OpsWriteFreezeGuard
	reqGuide := httptest.NewRequest(http.MethodGet, "/api/v1/admin/parsers/deploy-guide", nil)
	reqGuide.Header.Set("Authorization", "Bearer "+adminJWT)
	recGuide := httptest.NewRecorder()
	guarded.ServeHTTP(recGuide, reqGuide)
	if recGuide.Code != http.StatusOK || !strings.Contains(recGuide.Body.String(), "8009") {
		t.Fatalf("expected 200 deploy guide, got %d body=%s", recGuide.Code, recGuide.Body.String())
	}

	store.writeFreeze = true
	reqFrozen := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers/pe-mineru-local/set-default", nil)
	reqFrozen.Header.Set("Authorization", "Bearer "+adminJWT)
	recFrozen := httptest.NewRecorder()
	guarded.ServeHTTP(recFrozen, reqFrozen)
	if recFrozen.Code != http.StatusServiceUnavailable || !strings.Contains(recFrozen.Body.String(), "WRITE_FROZEN") {
		t.Fatalf("expected 503 WRITE_FROZEN, got %d body=%s", recFrozen.Code, recFrozen.Body.String())
	}
	_ = json.Marshal
}

func TestPhase2ParserMatrixProbeAllMarkItDownAndPaddleOCRVL(t *testing.T) {
	const jwtSecret = "phase2-parser-matrix-secret"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newParserMockStore()
	cfg := config.Config{
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		AdminSecretKey:             jwtSecret,
		OpsWriteFreezeCheckEnabled: true,
	}

	mux := http.NewServeMux()
	h := buildAdminParsersHandler(cfg, logger, store, store, store, store)
	mux.HandleFunc("/api/v1/admin/parsers", h)
	mux.HandleFunc("/api/v1/admin/parsers/", h)
	guarded := OpsWriteFreezeGuard(cfg, store, logger, mux)
	adminJWT := makeStage19TestJWT(jwtSecret, 1, "admin", 1)

	// 1. Builtin MarkItDown engine creation, probe, and CSV compare
	reqMD := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers", strings.NewReader(`{
		"engine_uid":"pe-markitdown","name":"MarkItDown Lite","provider":"markitdown","deployment_mode":"builtin",
		"supported_extensions":["md","html","csv","txt"]
	}`))
	reqMD.Header.Set("Authorization", "Bearer "+adminJWT)
	recMD := httptest.NewRecorder()
	guarded.ServeHTTP(recMD, reqMD)
	if recMD.Code != http.StatusCreated {
		t.Fatalf("expected 201 for markitdown builtin, got %d body=%s", recMD.Code, recMD.Body.String())
	}

	reqCmpCSV := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers/compare", strings.NewReader(`{
		"filename":"data.csv","sample_text":"name,score\nAlice,95","engine_uid":"pe-markitdown"
	}`))
	reqCmpCSV.Header.Set("Authorization", "Bearer "+adminJWT)
	recCmpCSV := httptest.NewRecorder()
	guarded.ServeHTTP(recCmpCSV, reqCmpCSV)
	if recCmpCSV.Code != http.StatusOK || !strings.Contains(recCmpCSV.Body.String(), "| name | score |") {
		t.Fatalf("expected markdown table in markitdown compare, got %d body=%s", recCmpCSV.Code, recCmpCSV.Body.String())
	}

	// 2. Local PaddleOCR-VL mock server (returns 404 on /health, 405 on HEAD /layout-parsing -> healthy, POST /layout-parsing -> markdown)
	paddleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Path == "/layout-parsing" && r.Method == http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/layout-parsing" && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"result":{"layoutParsingResults":[{"markdown":{"text":"# PaddleOCR-VL Output"}}]}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer paddleSrv.Close()

	reqPaddle := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers", strings.NewReader(`{
		"engine_uid":"pe-paddle-local","name":"PaddleOCR-VL Local","provider":"paddleocr_vl",
		"deployment_mode":"local_self_hosted","base_url":"`+paddleSrv.URL+`","endpoint_path":"/layout-parsing"
	}`))
	reqPaddle.Header.Set("Authorization", "Bearer "+adminJWT)
	recPaddle := httptest.NewRecorder()
	guarded.ServeHTTP(recPaddle, reqPaddle)
	if recPaddle.Code != http.StatusCreated {
		t.Fatalf("expected 201 for paddleocr_vl, got %d body=%s", recPaddle.Code, recPaddle.Body.String())
	}

	// 3. Batch probe-all marks builtin + paddleocr_vl available
	reqAll := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers/probe-all", nil)
	reqAll.Header.Set("Authorization", "Bearer "+adminJWT)
	recAll := httptest.NewRecorder()
	guarded.ServeHTTP(recAll, reqAll)
	if recAll.Code != http.StatusOK || !strings.Contains(recAll.Body.String(), `"available":3`) {
		t.Fatalf("expected probe-all 3 available, got %d body=%s", recAll.Code, recAll.Body.String())
	}

	// 4. Compare using PaddleOCR-VL payload format
	reqCmpPaddle := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers/compare", strings.NewReader(`{
		"filename":"doc.pdf","sample_text":"hello","engine_uid":"pe-paddle-local"
	}`))
	reqCmpPaddle.Header.Set("Authorization", "Bearer "+adminJWT)
	recCmpPaddle := httptest.NewRecorder()
	guarded.ServeHTTP(recCmpPaddle, reqCmpPaddle)
	if recCmpPaddle.Code != http.StatusOK || !strings.Contains(recCmpPaddle.Body.String(), "PaddleOCR-VL Output") {
		t.Fatalf("expected PaddleOCR-VL Output in compare, got %d body=%s", recCmpPaddle.Code, recCmpPaddle.Body.String())
	}

	// 5. Deploy guide includes paddleocr_vl and markitdown
	reqGuide := httptest.NewRequest(http.MethodGet, "/api/v1/admin/parsers/deploy-guide", nil)
	reqGuide.Header.Set("Authorization", "Bearer "+adminJWT)
	recGuide := httptest.NewRecorder()
	guarded.ServeHTTP(recGuide, reqGuide)
	if recGuide.Code != http.StatusOK || !strings.Contains(recGuide.Body.String(), "paddleocr_vl") || !strings.Contains(recGuide.Body.String(), "markitdown") {
		t.Fatalf("expected paddleocr_vl and markitdown in deploy-guide, got %d body=%s", recGuide.Code, recGuide.Body.String())
	}
}
