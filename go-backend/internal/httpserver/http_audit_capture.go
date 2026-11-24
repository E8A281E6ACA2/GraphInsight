package httpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
)

const (
	maxCaptureErrBodyBytes = 2048
	maxCaptureWorkers      = 64
	captureWriteTimeout    = 3 * time.Second
)

type adminLogRecorder interface {
	RecordBusinessAudit(ctx context.Context, req adminstore.BusinessAuditRequest) error
}

var explicitAdminLogMutatingPaths = map[string]struct{}{
	"/api/v1/admin/auth/login":  {},
	"/api/v1/admin/auth/logout": {},
	"/api/v1/admin/logs/clean":  {},
	"/api/v1/chat/sessions":     {},
}

type captureResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	errBuf      bytes.Buffer
}

func (w *captureResponseWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.status = status
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *captureResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	if w.status >= http.StatusBadRequest && w.errBuf.Len() < maxCaptureErrBodyBytes {
		remaining := maxCaptureErrBodyBytes - w.errBuf.Len()
		if len(p) <= remaining {
			_, _ = w.errBuf.Write(p)
		} else {
			_, _ = w.errBuf.Write(p[:remaining])
		}
	}
	return w.ResponseWriter.Write(p)
}

func (w *captureResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *captureResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// GlobalOperationLogCapture automatically persists all /api/* HTTP >= 400 error responses
// and successful mutating /api/* operations (not already covered by explicit admin_logs writers)
// into PostgreSQL admin_logs for trace_id-based troubleshooting.
func GlobalOperationLogCapture(logger *slog.Logger, store adminLogRecorder, next http.Handler) http.Handler {
	if store == nil {
		return next
	}
	sem := make(chan struct{}, maxCaptureWorkers)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions || !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		recorder := &captureResponseWriter{
			ResponseWriter: w,
			status:         http.StatusOK,
		}
		next.ServeHTTP(recorder, r)
		duration := time.Since(start)

		action, logStatus, ok := classifyOperationCapture(r.Method, r.URL.Path, recorder.status)
		if !ok {
			return
		}

		traceID := strings.TrimSpace(w.Header().Get(traceHeader))
		if traceID == "" {
			traceID = strings.TrimSpace(r.Header.Get(traceHeader))
		}
		kbID := strings.TrimSpace(r.Header.Get("X-KB-ID"))
		if kbID == "" {
			kbID = strings.TrimSpace(r.URL.Query().Get("kb_id"))
		}
		ipAddr := extractClientIP(r)
		userAgent := strings.TrimSpace(r.UserAgent())
		operatorID := extractBearerOperatorID(r.Header.Get("Authorization"))

		details := map[string]interface{}{
			"method":        r.Method,
			"path":          r.URL.Path,
			"status_code":   recorder.status,
			"duration_ms":   duration.Milliseconds(),
			"auto_captured": true,
		}

		var errMsgPtr *string
		if recorder.status >= http.StatusBadRequest {
			errSummary, errCode := extractErrorSummary(recorder.status, recorder.errBuf.Bytes())
			if errCode != "" {
				details["error_code"] = errCode
			}
			truncatedErr := truncateCaptureString(errSummary, 512)
			errMsgPtr = &truncatedErr
		}

		req := adminstore.BusinessAuditRequest{
			OperatorID:   operatorID,
			KBID:         optionalCaptureString(kbID, 100),
			TraceID:      optionalCaptureString(traceID, 100),
			Action:       truncateCaptureString(action, 100),
			Resource:     truncateCaptureString(r.URL.Path, 100),
			Details:      details,
			IPAddress:    optionalCaptureString(ipAddr, 50),
			UserAgent:    optionalCaptureString(userAgent, 500),
			Status:       logStatus,
			ErrorMessage: errMsgPtr,
		}

		select {
		case sem <- struct{}{}:
			go func() {
				defer func() { <-sem }()
				ctx, cancel := context.WithTimeout(context.Background(), captureWriteTimeout)
				defer cancel()
				if err := store.RecordBusinessAudit(ctx, req); err != nil && logger != nil {
					logger.Warn("auto operation log write failed",
						"action", req.Action,
						"resource", req.Resource,
						"trace_id", traceID,
						"error", err.Error(),
					)
				}
			}()
		default:
			if logger != nil {
				logger.Warn("auto operation log queue full, dropping entry",
					"action", req.Action,
					"resource", req.Resource,
					"trace_id", traceID,
				)
			}
		}
	})
}

func classifyOperationCapture(method, path string, status int) (action string, logStatus string, ok bool) {
	if status >= http.StatusBadRequest {
		return "http_error", "failed", true
	}
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		normalized := strings.TrimRight(path, "/")
		if _, skipped := explicitAdminLogMutatingPaths[normalized]; skipped {
			return "", "", false
		}
		return "http_" + strings.ToLower(method), "success", true
	default:
		return "", "", false
	}
}

func extractErrorSummary(status int, body []byte) (summary string, errorCode string) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var payload map[string]interface{}
		if err := json.Unmarshal(trimmed, &payload); err == nil {
			if msg, ok := payload["message"].(string); ok {
				summary = strings.TrimSpace(msg)
			}
			if dataMap, ok := payload["data"].(map[string]interface{}); ok {
				if code, ok := dataMap["error_code"].(string); ok {
					errorCode = strings.TrimSpace(code)
				}
			}
			if errorCode == "" {
				if code, ok := payload["error_code"].(string); ok {
					errorCode = strings.TrimSpace(code)
				}
			}
		}
	}
	if summary == "" {
		summary = http.StatusText(status)
		if summary == "" {
			summary = "HTTP Error"
		}
	}
	if errorCode != "" && !strings.Contains(summary, errorCode) {
		summary = summary + " (" + errorCode + ")"
	}
	return summary, errorCode
}

func extractBearerOperatorID(authHeader string) *int {
	parts := strings.Fields(strings.TrimSpace(authHeader))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return nil
	}
	segments := strings.Split(parts[1], ".")
	if len(segments) != 3 {
		return nil
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(segments[1])
	if err != nil {
		return nil
	}
	var claims map[string]interface{}
	if err := json.Unmarshal(rawPayload, &claims); err != nil {
		return nil
	}
	for _, key := range []string{"user_id", "sub"} {
		val, exists := claims[key]
		if !exists {
			continue
		}
		switch typed := val.(type) {
		case float64:
			id := int(typed)
			if id > 0 {
				return &id
			}
		case string:
			if id, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil && id > 0 {
				return &id
			}
		}
	}
	return nil
}

func extractClientIP(r *http.Request) string {
	if fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); fwd != "" {
		if idx := strings.IndexByte(fwd, ','); idx > 0 {
			fwd = fwd[:idx]
		}
		return strings.TrimSpace(fwd)
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func truncateCaptureString(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}

func optionalCaptureString(s string, maxLen int) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	v := truncateCaptureString(trimmed, maxLen)
	return &v
}
