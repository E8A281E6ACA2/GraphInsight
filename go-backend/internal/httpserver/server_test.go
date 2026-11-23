package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"graphinsight/go-backend/internal/config"
)

func TestShutdownWithBudgetsHTTPTimeoutContinuesGenerationDrainAndClosesDepsLast(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := newGenerationStreamHub()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	httpHoldRelease := make(chan struct{})
	httpReqEntered := make(chan struct{})
	var closeOrder atomic.Int32
	var step atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/slow-http", func(w http.ResponseWriter, r *http.Request) {
		close(httpReqEntered)
		<-httpHoldRelease
		w.WriteHeader(http.StatusOK)
	})

	srv := &Server{
		cfg: config.Config{
			HTTPDrainTimeoutSeconds:       1,
			GenerationDrainTimeoutSeconds: 2,
		},
		logger:        logger,
		generationHub: hub,
		httpServer: &http.Server{
			Handler: mux,
		},
		closeHook: func() {
			closeOrder.Store(step.Add(1))
		},
	}

	go func() {
		_ = srv.httpServer.Serve(ln)
	}()

	// Hold an active HTTP connection so Step 2 (httpTimeout=40ms) hits DeadlineExceeded.
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		resp, reqErr := http.Get("http://" + ln.Addr().String() + "/slow-http")
		if reqErr == nil && resp != nil {
			resp.Body.Close()
		}
	}()
	<-httpReqEntered

	// Track an active SSE generation stream that completes at 120ms (after httpTimeout=40ms, inside genTimeout=600ms).
	untrack, ok := hub.TrackStream()
	if !ok {
		t.Fatalf("expected active stream tracking before drain")
	}
	var genFinishedOrder atomic.Int32
	go func() {
		time.Sleep(120 * time.Millisecond)
		genFinishedOrder.Store(step.Add(1))
		untrack()
	}()

	shutdownErr := srv.ShutdownWithBudgets(40*time.Millisecond, 600*time.Millisecond)
	close(httpHoldRelease)
	<-clientDone

	if !srv.IsDraining() {
		t.Fatalf("expected server IsDraining() == true")
	}
	if !errors.Is(shutdownErr, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded from stalled HTTP drain step, got %v", shutdownErr)
	}
	if genFinishedOrder.Load() != 1 {
		t.Fatalf("expected generation drain to complete before dependency close (order=1), got %d", genFinishedOrder.Load())
	}
	if closeOrder.Load() != 2 {
		t.Fatalf("expected dependency closeHook strictly LAST (order=2), got %d", closeOrder.Load())
	}
}

func TestShutdownWithBudgetsGenerationTimeoutClosesDrainSignalAndUnblocksSSE(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := newGenerationStreamHub()
	untrack, ok := hub.TrackStream()
	if !ok {
		t.Fatalf("TrackStream failed")
	}
	sseExited := make(chan struct{})
	go func() {
		defer close(sseExited)
		defer untrack()
		<-hub.DrainSignal()
	}()

	var closedLast atomic.Bool
	srv := &Server{
		cfg:           config.Config{},
		logger:        logger,
		generationHub: hub,
		closeHook: func() {
			select {
			case <-sseExited:
				closedLast.Store(true)
			default:
				closedLast.Store(false)
			}
		},
	}

	_ = srv.ShutdownWithBudgets(30*time.Millisecond, 60*time.Millisecond)
	select {
	case <-sseExited:
	case <-time.After(time.Second):
		t.Fatalf("expected SSE goroutine to exit via hub.DrainSignal()")
	}
	if !closedLast.Load() {
		t.Fatalf("expected dependencies to close strictly after SSE drainCh exit")
	}
}

func TestOpsWriteFreezeGuardLayeringAndExemptRoutes(t *testing.T) {
	spillPath := filepath.Join(t.TempDir(), "ops-guard-spill.jsonl")
	cfg := config.Config{
		AllowedOrigins:             []string{"http://localhost:5173"},
		AdminSecretKey:             "test-secret",
		OpsWriteFreezeCheckEnabled: true,
		AuditRejectionSpillPath:    spillPath,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	mux := http.NewServeMux()
	for _, p := range []string{
		"/health",
		"/api/query",
		"/api/expand",
		"/api/docqa",
		"/api/docqa/deep-research",
		"/api/nl2cypher",
		"/api/v1/admin/qa/retrieval-diagnostics",
		"/api/v1/admin/monitor/alerts/check",
		"/api/v1/internal/delegation/verify",
		"/api/v1/admin/auth/login",
		"/api/v1/admin/auth/logout",
		"/api/v1/admin/auth/register",
		"/api/v1/admin/audit/events/replay",
		"/api/v1/admin/jobs",
		"/api/v1/admin/config/retrieval/mode",
	} {
		route := p
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			WriteJSON(w, http.StatusOK, "reached", map[string]string{"path": route})
		})
	}

	// Exact server.go layering (ADV-12A-V2-01)
	handler := OpsWriteFreezeGuard(cfg, nil, logger, mux)
	handler = CORS(cfg.AllowedOrigins, handler)
	handler = RequestLogging(logger, handler, newAPIMetrics(100))
	handler = Recovery(logger, handler)
	handler = Trace(handler)
	handler = RetrievalModeTraceGuard(handler, nil)

	// 1. Blocked non-exempt writes fail closed 503 WRITE_FREEZE_UNAVAILABLE when adminStore == nil,
	// preserving X-Trace-Id, CORS, and durable spill rejection audit.
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/admin/auth/register"},
		{http.MethodPost, "/api/v1/admin/jobs"},
		{http.MethodPut, "/api/v1/admin/config/retrieval/mode"},
		{http.MethodPost, "/api/query/../admin/users"},
		{http.MethodPost, "/api/v1/admin/auth/%6cogin"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
		req.Header.Set("Origin", "http://localhost:5173")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s %s expected 503, got %d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
			t.Fatalf("%s %s missing CORS header on 503", tc.method, tc.path)
		}
		if strings.TrimSpace(rec.Header().Get(traceHeader)) == "" {
			t.Fatalf("%s %s missing X-Trace-Id header on 503", tc.method, tc.path)
		}
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		data, _ := body["data"].(map[string]interface{})
		if data["error_code"] != "WRITE_FREEZE_UNAVAILABLE" {
			t.Fatalf("%s %s expected WRITE_FREEZE_UNAVAILABLE, got %v", tc.method, tc.path, data["error_code"])
		}
	}

	rawSpill, err := os.ReadFile(spillPath)
	if err != nil || !strings.Contains(string(rawSpill), "ops_write_freeze_rejected") {
		t.Fatalf("expected spill rejection audit entry, err=%v raw=%s", err, string(rawSpill))
	}

	// 2. Real exempt query/auth/monitor/delegation/replay POSTs + GET/HEAD/OPTIONS + /health pass through
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/health"},
		{http.MethodGet, "/api/v1/admin/jobs"},
		{http.MethodPost, "/api/query"},
		{http.MethodPost, "/api/expand"},
		{http.MethodPost, "/api/docqa"},
		{http.MethodPost, "/api/docqa/deep-research"},
		{http.MethodPost, "/api/nl2cypher"},
		{http.MethodPost, "/api/v1/admin/qa/retrieval-diagnostics"},
		{http.MethodPost, "/api/v1/admin/monitor/alerts/check"},
		{http.MethodPost, "/api/v1/internal/delegation/verify"},
		{http.MethodPost, "/api/v1/admin/auth/login"},
		{http.MethodPost, "/api/v1/admin/auth/logout"},
		{http.MethodPost, "/api/v1/admin/audit/events/replay"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("exempt %s %s expected 200, got %d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}
