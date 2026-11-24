package adminstore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

const redactedTokenValue = "[REDACTED]"

var (
	reBearerSecret = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._\-~+/]+=*`)
	reJWTSecret    = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)
	reKeyPrefix    = regexp.MustCompile(`(?i)\b(?:GI1\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}|gi[-_](?:live|inv)[-_][A-Za-z0-9_-]{8,}|(?:sk|pk|api|tok|sec|key)[-_][A-Za-z0-9_-]{8,})`)
	reURICreds     = regexp.MustCompile(`(?i)(postgres(?:ql)?|neo4j|bolt|redis|https?)://[^:\s/@]+:[^@\s]+@`)
	reKVCanary     = regexp.MustCompile(`(?i)\b(token_canary|prompt_canary|password|passwd|secret|api_key|apikey|authorization|access_token|refresh_token)\s*[:=]\s*([^\s,;'"\)\}\]]+)`)
)

var sensitiveCredentialKeys = map[string]struct{}{
	"token":               {},
	"secret":              {},
	"password":            {},
	"passwd":              {},
	"pwd":                 {},
	"api_key":             {},
	"apikey":              {},
	"authorization":       {},
	"cookie":              {},
	"set-cookie":          {},
	"set_cookie":          {},
	"credential":          {},
	"credentials":         {},
	"private_key":         {},
	"access_key":          {},
	"access_token":        {},
	"refresh_token":       {},
	"id_token":            {},
	"auth_token":          {},
	"internal_token":      {},
	"x-go-internal-token": {},
	"session_id":          {},
	"signature":           {},
	"bearer":              {},
	"dsn":                 {},
	"admin_secret_key":    {},
	"token_canary":        {},
}

var promptBodyKeys = map[string]struct{}{
	"question":             {},
	"prompt":               {},
	"answer":               {},
	"answer_preview":       {},
	"final_answer":         {},
	"conversation_history": {},
	"messages":             {},
	"raw_text":             {},
	"content":              {},
	"context":              {},
	"chunks":               {},
	"document_text":        {},
	"snippet":              {},
	"prompt_canary":        {},
}

var numericSafeKeys = map[string]struct{}{
	"prompt_tokens":        {},
	"completion_tokens":    {},
	"total_tokens":         {},
	"max_tokens":           {},
	"suggested_max_tokens": {},
	"context_window":       {},
	"max_output_tokens":    {},
	"token_limit_source":   {},
	"top_k":                {},
	"latency_ms":           {},
	"retrieval_count":      {},
	"citation_count":       {},
}

type AuditRedactor struct {
	mu      sync.RWMutex
	secrets map[string]struct{}
}

func NewAuditRedactor() *AuditRedactor {
	return &AuditRedactor{
		secrets: make(map[string]struct{}),
	}
}

func (r *AuditRedactor) RegisterSecret(raw string) {
	if r == nil {
		return
	}
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < 8 || trimmed == "your-secret-key-change-in-production" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.secrets == nil {
		r.secrets = make(map[string]struct{})
	}
	r.secrets[trimmed] = struct{}{}
}

func (r *AuditRedactor) UnregisterSecret(raw string) {
	if r == nil {
		return
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.secrets, trimmed)
}

// CloneWithSecrets builds a fresh request-scoped ephemeral redactor from r's secret snapshot
// plus any request-specific secrets, avoiding cross-goroutine eviction on a shared singleton.
func (r *AuditRedactor) CloneWithSecrets(secrets ...string) *AuditRedactor {
	cloned := NewAuditRedactor()
	if r != nil {
		for _, existing := range r.snapshotSecrets() {
			cloned.registerEphemeralSecret(existing)
		}
	}
	for _, extra := range secrets {
		cloned.registerEphemeralSecret(extra)
	}
	return cloned
}

func (r *AuditRedactor) registerEphemeralSecret(raw string) {
	if r == nil {
		return
	}
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < 4 || trimmed == "your-secret-key-change-in-production" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.secrets == nil {
		r.secrets = make(map[string]struct{})
	}
	r.secrets[trimmed] = struct{}{}
}

func (r *AuditRedactor) snapshotSecrets() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.secrets) == 0 {
		return nil
	}
	out := make([]string, 0, len(r.secrets))
	for s := range r.secrets {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

func RedactPromptText(val interface{}) string {
	if val == nil {
		return "[REDACTED_TEXT len=0 sha256=e3b0c44298fc]"
	}
	var raw string
	switch v := val.(type) {
	case string:
		raw = v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			raw = fmt.Sprint(v)
		} else {
			raw = string(b)
		}
	}
	sum := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("[REDACTED_TEXT len=%d sha256=%s]", len(raw), hex.EncodeToString(sum[:])[:12])
}

func isSensitiveCredentialKey(keyLower string) bool {
	if _, safe := numericSafeKeys[keyLower]; safe {
		return false
	}
	if _, exact := sensitiveCredentialKeys[keyLower]; exact {
		return true
	}
	parts := strings.FieldsFunc(keyLower, func(ch rune) bool {
		return !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9'))
	})
	for _, p := range parts {
		switch p {
		case "secret", "password", "passwd", "pwd", "apikey", "authorization", "cookie", "credential", "bearer", "dsn":
			return true
		}
	}
	return strings.HasSuffix(keyLower, "_token") ||
		(strings.HasSuffix(keyLower, "_key") && strings.Contains(keyLower, "api")) ||
		keyLower == "token"
}

func isPromptBodyKey(keyLower string) bool {
	_, ok := promptBodyKeys[keyLower]
	return ok
}

func (r *AuditRedactor) RedactText(value string, structural bool) string {
	if value == "" {
		return value
	}
	out := value
	for _, secret := range r.snapshotSecrets() {
		if strings.Contains(out, secret) {
			out = strings.ReplaceAll(out, secret, redactedTokenValue)
		}
	}
	out = reBearerSecret.ReplaceAllString(out, "Bearer [REDACTED]")
	out = reJWTSecret.ReplaceAllString(out, "[REDACTED_JWT]")
	out = reURICreds.ReplaceAllString(out, "${1}://[REDACTED]:[REDACTED]@")
	out = reKVCanary.ReplaceAllString(out, "${1}=[REDACTED]")
	if !structural {
		out = reKeyPrefix.ReplaceAllString(out, "[REDACTED_SECRET]")
	}
	return out
}

func (r *AuditRedactor) RedactValue(val interface{}, keyHint string) interface{} {
	if keyHint != "" {
		keyLower := strings.ToLower(strings.TrimSpace(keyHint))
		if isSensitiveCredentialKey(keyLower) {
			if val == nil {
				return nil
			}
			return redactedTokenValue
		}
		if isPromptBodyKey(keyLower) {
			if val == nil {
				return nil
			}
			return RedactPromptText(val)
		}
	}
	switch v := val.(type) {
	case nil:
		return nil
	case string:
		return r.RedactText(v, false)
	case map[string]interface{}:
		out := make(map[string]interface{}, len(v))
		for k, item := range v {
			out[k] = r.RedactValue(item, k)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(v))
		for i, item := range v {
			out[i] = r.RedactValue(item, "")
		}
		return out
	case []string:
		out := make([]string, len(v))
		for i, item := range v {
			out[i] = r.RedactText(item, false)
		}
		return out
	default:
		return val
	}
}

func (r *AuditRedactor) RedactDetails(details map[string]interface{}) map[string]interface{} {
	if details == nil {
		return map[string]interface{}{}
	}
	redacted, ok := r.RedactValue(details, "").(map[string]interface{})
	if !ok || redacted == nil {
		return map[string]interface{}{}
	}
	return redacted
}

func (r *AuditRedactor) redactPtr(p *string, structural bool, maxLen int) *string {
	if p == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*p)
	if trimmed == "" {
		return nil
	}
	scrubbed := r.RedactText(trimmed, structural)
	if maxLen > 0 && len(scrubbed) > maxLen {
		scrubbed = scrubbed[:maxLen]
	}
	return &scrubbed
}

func (r *AuditRedactor) RedactAuditRequest(req *AuditEventRequest) {
	if req == nil {
		return
	}
	req.EventID = r.RedactText(strings.TrimSpace(req.EventID), true)
	req.TraceID = r.redactPtr(req.TraceID, true, 100)
	req.ActorSubject = r.redactPtr(req.ActorSubject, false, 255)
	req.TenantID = r.redactPtr(req.TenantID, true, 100)
	req.ProjectID = r.redactPtr(req.ProjectID, true, 100)
	req.KBID = r.redactPtr(req.KBID, true, 100)
	req.Action = r.RedactText(strings.TrimSpace(req.Action), true)
	req.Resource = r.RedactText(strings.TrimSpace(req.Resource), true)
	req.ResourceID = r.redactPtr(req.ResourceID, true, 128)
	req.ErrorCode = r.redactPtr(req.ErrorCode, true, 64)
	req.Details = r.RedactDetails(req.Details)
}

func (r *AuditRedactor) RedactBusinessAuditRequest(req *BusinessAuditRequest) {
	if req == nil {
		return
	}
	req.TraceID = r.redactPtr(req.TraceID, true, 100)
	req.TenantID = r.redactPtr(req.TenantID, true, 100)
	req.ProjectID = r.redactPtr(req.ProjectID, true, 100)
	req.KBID = r.redactPtr(req.KBID, true, 100)
	req.Action = r.RedactText(strings.TrimSpace(req.Action), true)
	req.Resource = r.RedactText(strings.TrimSpace(req.Resource), true)
	req.ResourceID = r.redactPtr(req.ResourceID, true, 100)
	req.ErrorMessage = r.redactPtr(req.ErrorMessage, false, 2000)
	req.Details = r.RedactDetails(req.Details)
}

func (c *Client) NewRequestRedactor(secrets ...string) *AuditRedactor {
	if c == nil {
		return (&AuditRedactor{}).CloneWithSecrets(secrets...)
	}
	return c.Redactor().CloneWithSecrets(secrets...)
}
