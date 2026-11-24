package httpserver

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
)

type stubAdminLogRecorder struct {
	mu      sync.Mutex
	records []adminstore.BusinessAuditRequest
	notify  chan struct{}
}

func newStubAdminLogRecorder() *stubAdminLogRecorder {
	return &stubAdminLogRecorder{
		notify: make(chan struct{}, 16),
	}
}

func (s *stubAdminLogRecorder) RecordBusinessAudit(_ context.Context, req adminstore.BusinessAuditRequest) error {
	s.mu.Lock()
	s.records = append(s.records, req)
	s.mu.Unlock()
	select {
	case s.notify <- struct{}{}:
	default:
	}
	return nil
}

func (s *stubAdminLogRecorder) waitCount(t *testing.T, expected int) []adminstore.BusinessAuditRequest {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		s.mu.Lock()
		n := len(s.records)
		if n >= expected {
			out := make([]adminstore.BusinessAuditRequest, n)
			copy(out, s.records)
			s.mu.Unlock()
			return out
		}
		s.mu.Unlock()
		select {
		case <-s.notify:
		case <-deadline:
			t.Fatalf("timed out waiting for %d log records, got %d", expected, n)
		}
	}
}

func TestGlobalOperationLogCaptureCapturesErrorsAndMutations(t *testing.T) {
	recorder := newStubAdminLogRecorder()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	mux := http.NewServeMux()
	mux.HandleFunc("/api/documents", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusBadRequest, "请求缺少 kb_id/kb_ids", map[string]string{"error_code": "MISSING_KB_SCOPE"})
	})
	mux.HandleFunc("/api/v1/admin/parsers", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			WriteJSON(w, http.StatusCreated, "创建成功", map[string]string{"uid": "p-1"})
			return
		}
		WriteJSON(w, http.StatusOK, "ok", nil)
	})
	mux.HandleFunc("/api/v1/admin/auth/login", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, "登录成功", nil)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := Trace(GlobalOperationLogCapture(logger, recorder, mux))

	// 1. Trigger 400 error on GET /api/documents -> should capture http_error
	reqErr := httptest.NewRequest(http.MethodGet, "/api/documents", nil)
	reqErr.Header.Set("X-Trace-Id", "trace-test-400")
	recErr := httptest.NewRecorder()
	handler.ServeHTTP(recErr, reqErr)
	if recErr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recErr.Code)
	}

	// 2. Trigger 201 POST /api/v1/admin/parsers -> should capture http_post
	reqPost := httptest.NewRequest(http.MethodPost, "/api/v1/admin/parsers", nil)
	reqPost.Header.Set("X-Trace-Id", "trace-test-post")
	recPost := httptest.NewRecorder()
	handler.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", recPost.Code)
	}

	// 3. Skipped paths: GET 200, login POST 200, /health, OPTIONS
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/admin/parsers"},
		{http.MethodPost, "/api/v1/admin/auth/login"},
		{http.MethodGet, "/health"},
		{http.MethodOptions, "/api/documents"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
	}

	records := recorder.waitCount(t, 2)
	// Ensure no extra records trickle in for skipped endpoints
	time.Sleep(80 * time.Millisecond)
	recorder.mu.Lock()
	total := len(recorder.records)
	recorder.mu.Unlock()
	if total != 2 {
		t.Fatalf("expected exactly 2 captured records, got %d", total)
	}

	byAction := map[string]adminstore.BusinessAuditRequest{}
	for _, item := range records {
		byAction[item.Action] = item
	}

	errItem, ok := byAction["http_error"]
	if !ok {
		t.Fatalf("expected http_error record, got %+v", records)
	}
	if errItem.Status != "failed" || errItem.Resource != "/api/documents" {
		t.Fatalf("unexpected http_error fields: %+v", errItem)
	}
	if errItem.TraceID == nil || *errItem.TraceID != "trace-test-400" {
		t.Fatalf("expected trace-test-400, got %v", errItem.TraceID)
	}
	if errItem.ErrorMessage == nil || *errItem.ErrorMessage == "" {
		t.Fatalf("expected non-empty error_message")
	}
	if errItem.Details["error_code"] != "MISSING_KB_SCOPE" {
		t.Fatalf("expected error_code MISSING_KB_SCOPE, got %v", errItem.Details["error_code"])
	}

	postItem, ok := byAction["http_post"]
	if !ok {
		t.Fatalf("expected http_post record, got %+v", records)
	}
	if postItem.Status != "success" || postItem.Resource != "/api/v1/admin/parsers" {
		t.Fatalf("unexpected http_post fields: %+v", postItem)
	}
}

func TestGlobalOperationLogCaptureNilStoreAndFlusher(t *testing.T) {
	flushed := false
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
			flushed = true
		}
		w.WriteHeader(http.StatusOK)
	})

	if h := GlobalOperationLogCapture(nil, nil, base); h == nil {
		t.Fatalf("expected non-nil passthrough handler")
	}

	rec := httptest.NewRecorder()
	wrapped := GlobalOperationLogCapture(nil, newStubAdminLogRecorder(), base)
	wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stream", nil))
	if !flushed {
		t.Fatalf("expected captureResponseWriter to delegate http.Flusher")
	}
}
