package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/orchestrator"
)

type adminIMWebhookStore interface {
	CreateIMWebhookChannel(ctx context.Context, input adminstore.CreateIMWebhookChannelInput, adminSecretKey string) (adminstore.IMWebhookChannelRecord, string, error)
	ListIMWebhookChannels(ctx context.Context) ([]adminstore.IMWebhookChannelRecord, error)
	GetIMWebhookChannel(ctx context.Context, channelUID string) (adminstore.IMWebhookChannelRecord, error)
	GetActiveIMWebhookChannelWithSecret(ctx context.Context, provider string, channelUID string, adminSecretKey string) (adminstore.IMWebhookChannelRecord, string, error)
	UpdateIMWebhookChannel(ctx context.Context, channelUID string, input adminstore.UpdateIMWebhookChannelInput) (adminstore.IMWebhookChannelRecord, error)
	RotateIMWebhookChannelSecret(ctx context.Context, channelUID string, newSecretOpt string, adminSecretKey string, actorID *int) (adminstore.IMWebhookChannelRecord, string, error)
	SoftDeleteIMWebhookChannel(ctx context.Context, channelUID string, actorID *int) error
	RecordWebhookNonceOnce(ctx context.Context, provider string, channelUID string, nonceHash string, expiresAt time.Time) (bool, error)
	RecordIMChannelEventStats(ctx context.Context, channelUID string) error
}

var _ adminIMWebhookStore = (*adminstore.Client)(nil)

func asAdminIMWebhookStore(store interface{}) adminIMWebhookStore {
	typed, _ := store.(adminIMWebhookStore)
	return typed
}

type createIMChannelPayload struct {
	Provider      string   `json:"provider"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	SigningSecret string   `json:"signing_secret"`
	KBIDs         []string `json:"kb_ids"`
	AgentUID      *string  `json:"agent_uid"`
	IsEnabled     *bool    `json:"is_enabled"`
}

type updateIMChannelPayload struct {
	Name          *string   `json:"name"`
	Description   *string   `json:"description"`
	KBIDs         *[]string `json:"kb_ids"`
	AgentUID      *string   `json:"agent_uid"`
	ClearAgentUID bool      `json:"clear_agent_uid"`
	IsEnabled     *bool     `json:"is_enabled"`
}

type rotateIMChannelSecretPayload struct {
	SigningSecret string `json:"signing_secret"`
}

func writeIMChannelStoreError(w http.ResponseWriter, err error) {
	var valErr *adminstore.IMChannelValidationError
	switch {
	case errors.As(err, &valErr):
		WriteJSON(w, http.StatusBadRequest, valErr.Message, map[string]string{"error_code": valErr.Code})
	case errors.Is(err, adminstore.ErrUnsupportedProvider):
		WriteJSON(w, http.StatusBadRequest, "不支持的 IM 渠道类型", map[string]string{"error_code": "INVALID_IM_PROVIDER"})
	case errors.Is(err, adminstore.ErrIMChannelNotFound):
		WriteJSON(w, http.StatusNotFound, "IM 渠道不存在", map[string]string{"error_code": "NOT_FOUND"})
	case errors.Is(err, adminstore.ErrIMChannelConflict):
		WriteJSON(w, http.StatusConflict, "同类型下已存在同名有效渠道", map[string]string{"error_code": "IM_CHANNEL_CONFLICT"})
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统写冻结中，暂不支持写入", map[string]string{"error_code": "WRITE_FROZEN"})
	default:
		WriteJSON(w, http.StatusInternalServerError, "操作失败", map[string]string{"error_code": "INTERNAL_ERROR"})
	}
}

func buildAdminIMChannelsHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	store adminIMWebhookStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "IM 渠道存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		path := strings.TrimRight(r.URL.Path, "/")
		if path == "/api/v1/admin/im/channels" {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "im_channel_read_rejected", ""); !ok {
					return
				}
				items, err := store.ListIMWebhookChannels(r.Context())
				if err != nil {
					writeIMChannelStoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取 IM 渠道列表成功", map[string]interface{}{"items": items})
				return
			case http.MethodPost:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "im_channel_write_rejected", "")
				if !ok {
					return
				}
				var payload createIMChannelPayload
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				actorID := int(actor.UserID)
				rec, secretOnce, err := store.CreateIMWebhookChannel(r.Context(), adminstore.CreateIMWebhookChannelInput{
					Provider:      payload.Provider,
					Name:          payload.Name,
					Description:   payload.Description,
					SigningSecret: payload.SigningSecret,
					KBIDs:         payload.KBIDs,
					AgentUID:      payload.AgentUID,
					OwnerUserID:   actorID,
					OwnerSubject:  actor.Claims.Subject,
					AuthVersion:   actor.Check.AuthVersion,
					IsEnabled:     payload.IsEnabled,
					CreatedBy:     &actorID,
				}, cfg.AdminSecretKey)
				if err != nil {
					writeIMChannelStoreError(w, err)
					return
				}
				emitDeveloperPortalAudit(
					r.Context(), r, rawStore, actor,
					"im_channel_created", "im_channel", rec.ChannelUID, "success", nil,
					map[string]interface{}{
						"channel_uid":           rec.ChannelUID,
						"provider":              rec.Provider,
						"kb_ids":                rec.KBIDs,
						"signing_secret_masked": rec.SigningSecretMasked,
					},
					secretOnce,
				)
				WriteJSON(w, http.StatusCreated, "创建 IM 渠道成功，请立即保存签名密钥", map[string]interface{}{
					"channel":        rec,
					"signing_secret": secretOnce,
				})
				return
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
		}

		rest := strings.TrimPrefix(path, "/api/v1/admin/im/channels/")
		isRotate := strings.HasSuffix(rest, "/rotate-secret")
		channelUID := strings.TrimSuffix(rest, "/rotate-secret")
		if channelUID == "" || strings.Contains(channelUID, "/") {
			WriteJSON(w, http.StatusNotFound, "Not found", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		if isRotate {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "im_channel_rotate_rejected", channelUID)
			if !ok {
				return
			}
			var payload rotateIMChannelSecretPayload
			if r.Body != nil {
				_ = json.NewDecoder(r.Body).Decode(&payload)
			}
			actorID := int(actor.UserID)
			rec, secretOnce, err := store.RotateIMWebhookChannelSecret(r.Context(), channelUID, payload.SigningSecret, cfg.AdminSecretKey, &actorID)
			if err != nil {
				writeIMChannelStoreError(w, err)
				return
			}
			emitDeveloperPortalAudit(
				r.Context(), r, rawStore, actor,
				"im_channel_secret_rotated", "im_channel", rec.ChannelUID, "success", nil,
				map[string]interface{}{"channel_uid": rec.ChannelUID, "signing_secret_masked": rec.SigningSecretMasked},
				secretOnce,
			)
			WriteJSON(w, http.StatusOK, "轮换签名密钥成功，请立即复制", map[string]interface{}{
				"channel":        rec,
				"signing_secret": secretOnce,
			})
			return
		}

		switch r.Method {
		case http.MethodGet:
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "im_channel_read_rejected", channelUID); !ok {
				return
			}
			rec, err := store.GetIMWebhookChannel(r.Context(), channelUID)
			if err != nil {
				writeIMChannelStoreError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, "获取 IM 渠道成功", map[string]interface{}{"channel": rec})
			return
		case http.MethodPut:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "im_channel_write_rejected", channelUID)
			if !ok {
				return
			}
			var payload updateIMChannelPayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			var kbIDs []string
			hasKBs := false
			if payload.KBIDs != nil {
				hasKBs = true
				kbIDs = *payload.KBIDs
			}
			actorID := int(actor.UserID)
			rec, err := store.UpdateIMWebhookChannel(r.Context(), channelUID, adminstore.UpdateIMWebhookChannelInput{
				Name:          payload.Name,
				Description:   payload.Description,
				KBIDs:         kbIDs,
				HasKBIDs:      hasKBs,
				AgentUID:      payload.AgentUID,
				ClearAgentUID: payload.ClearAgentUID,
				IsEnabled:     payload.IsEnabled,
				UpdatedBy:     &actorID,
			})
			if err != nil {
				writeIMChannelStoreError(w, err)
				return
			}
			emitDeveloperPortalAudit(
				r.Context(), r, rawStore, actor,
				"im_channel_updated", "im_channel", rec.ChannelUID, "success", nil,
				map[string]interface{}{"channel_uid": rec.ChannelUID, "kb_ids": rec.KBIDs, "is_enabled": rec.IsEnabled},
			)
			WriteJSON(w, http.StatusOK, "更新 IM 渠道成功", map[string]interface{}{"channel": rec})
			return
		case http.MethodDelete:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "im_channel_delete_rejected", channelUID)
			if !ok {
				return
			}
			actorID := int(actor.UserID)
			if err := store.SoftDeleteIMWebhookChannel(r.Context(), channelUID, &actorID); err != nil {
				writeIMChannelStoreError(w, err)
				return
			}
			emitDeveloperPortalAudit(
				r.Context(), r, rawStore, actor,
				"im_channel_deleted", "im_channel", channelUID, "success", nil,
				map[string]interface{}{"channel_uid": channelUID},
			)
			WriteJSON(w, http.StatusOK, "删除 IM 渠道成功", map[string]interface{}{"channel_uid": channelUID})
			return
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
	})
}

const webhookTimestampMaxSkewSeconds = 300

func firstNonEmptyWebhookString(values ...string) string {
	for _, v := range values {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func emitWebhookRejectionAudit(
	r *http.Request,
	rawStore interface{},
	cfg config.Config,
	logger *slog.Logger,
	provider string,
	channelUID string,
	errorCode string,
	reason string,
	secrets ...string,
) {
	redactor := newRedactorWithSecrets(rawStore, secrets...)
	var writer auditRejectionLedgerWriter
	if w, ok := rawStore.(auditRejectionLedgerWriter); ok && w != nil {
		writer = w
	}
	sink := adminstore.NewStandaloneRejectionSink(cfg, logger)
	resID := channelUID
	ec := errorCode
	emitAuditRejection(r.Context(), writer, sink, adminstore.AuditEventRequest{
		TraceID:      optionalStringHeader(r, traceHeader),
		ScopeType:    "system",
		Action:       "im_webhook_rejected",
		Resource:     "im_webhook",
		ResourceID:   &resID,
		Outcome:      "rejected",
		ErrorCode:    &ec,
		SourcePlane:  "go_control",
		DeliveryMode: "independent_tx",
		Details: redactor.RedactDetails(map[string]interface{}{
			"provider":    provider,
			"channel_uid": channelUID,
			"reason":      redactor.RedactText(reason, false),
			"path":        r.URL.Path,
		}),
	})
}

func extractWebhookTimestamp(r *http.Request, provider string) (string, int64, bool) {
	var raw string
	switch provider {
	case "slack":
		raw = strings.TrimSpace(r.Header.Get("X-Slack-Request-Timestamp"))
	case "feishu":
		raw = strings.TrimSpace(r.Header.Get("X-Lark-Request-Timestamp"))
	case "dingtalk":
		raw = firstNonEmptyWebhookString(r.URL.Query().Get("timestamp"), r.Header.Get("timestamp"), r.Header.Get("X-DingTalk-Timestamp"))
	case "wecom":
		raw = firstNonEmptyWebhookString(r.URL.Query().Get("timestamp"), r.Header.Get("X-WeCom-Timestamp"))
	}
	if raw == "" {
		return "", 0, false
	}
	val, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || val <= 0 {
		return "", 0, false
	}
	sec := val
	if provider == "dingtalk" && val > 1_000_000_000_000 {
		sec = val / 1000
	}
	return raw, sec, true
}

func verifyWebhookTimestampWindow(now time.Time, tsSec int64) bool {
	diff := now.UTC().Unix() - tsSec
	if diff < 0 {
		diff = -diff
	}
	return diff <= webhookTimestampMaxSkewSeconds
}

func verifyWebhookProviderSignature(
	r *http.Request,
	provider string,
	secret string,
	tsRaw string,
	rawBody []byte,
	bodyMap map[string]interface{},
) (nonceMaterial string, ok bool) {
	switch provider {
	case "slack":
		sig := strings.TrimSpace(r.Header.Get("X-Slack-Signature"))
		if sig == "" {
			return "", false
		}
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte("v0:" + tsRaw + ":" + string(rawBody)))
		expected := "v0=" + hex.EncodeToString(mac.Sum(nil))
		return sig, hmac.Equal([]byte(expected), []byte(sig))

	case "feishu":
		sig := strings.TrimSpace(r.Header.Get("X-Lark-Signature"))
		if sig == "" {
			return "", false
		}
		nonce := strings.TrimSpace(r.Header.Get("X-Lark-Request-Nonce"))
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(tsRaw + "\n" + string(rawBody)))
		expectedB64 := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		if hmac.Equal([]byte(expectedB64), []byte(sig)) {
			return firstNonEmptyWebhookString(nonce, sig), true
		}
		sum := sha256.Sum256([]byte(tsRaw + nonce + secret + string(rawBody)))
		expectedHex := hex.EncodeToString(sum[:])
		return firstNonEmptyWebhookString(nonce, sig), hmac.Equal([]byte(expectedHex), []byte(sig))

	case "dingtalk":
		sig := firstNonEmptyWebhookString(r.URL.Query().Get("sign"), r.Header.Get("sign"), r.Header.Get("X-DingTalk-Sign"))
		if sig == "" {
			return "", false
		}
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(tsRaw + "\n" + secret))
		expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		return sig, hmac.Equal([]byte(expected), []byte(sig))

	case "wecom":
		sig := firstNonEmptyWebhookString(r.URL.Query().Get("msg_signature"), r.Header.Get("X-WeCom-Signature"))
		nonce := firstNonEmptyWebhookString(r.URL.Query().Get("nonce"), r.Header.Get("X-WeCom-Nonce"))
		if sig == "" || nonce == "" {
			return "", false
		}
		msgPart := string(rawBody)
		if bodyMap != nil {
			if enc, ok := bodyMap["encrypt"].(string); ok && strings.TrimSpace(enc) != "" {
				msgPart = enc
			}
		}
		parts := []string{secret, tsRaw, nonce, msgPart}
		sort.Strings(parts)
		joined := strings.Join(parts, "")
		sha1Sum := sha1.Sum([]byte(joined)) //nolint:gosec // WeCom canonical webhook signature algorithm uses SHA-1
		expectedSHA1 := hex.EncodeToString(sha1Sum[:])
		if hmac.Equal([]byte(expectedSHA1), []byte(strings.ToLower(sig))) {
			return nonce, true
		}
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(joined))
		expectedHMAC := hex.EncodeToString(mac.Sum(nil))
		return nonce, hmac.Equal([]byte(expectedHMAC), []byte(strings.ToLower(sig)))

	default:
		return "", false
	}
}

func extractWebhookQuestion(bodyMap map[string]interface{}) string {
	if bodyMap == nil {
		return ""
	}
	for _, key := range []string{"question", "text", "content", "message"} {
		if val, ok := bodyMap[key].(string); ok && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
	}
	if ev, ok := bodyMap["event"].(map[string]interface{}); ok {
		for _, key := range []string{"text", "content", "question"} {
			if val, ok := ev[key].(string); ok && strings.TrimSpace(val) != "" {
				return strings.TrimSpace(val)
			}
		}
	}
	if txt, ok := bodyMap["text"].(map[string]interface{}); ok {
		if val, ok := txt["content"].(string); ok && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
	}
	return ""
}

func formatIMProviderReply(provider string, answer string) map[string]interface{} {
	switch provider {
	case "slack":
		return map[string]interface{}{
			"text": answer,
		}
	case "wecom":
		return map[string]interface{}{
			"msgtype": "text",
			"text":    map[string]interface{}{"content": answer},
		}
	case "feishu", "dingtalk":
		return map[string]interface{}{
			"msg_type": "text",
			"content":  map[string]interface{}{"text": answer},
		}
	default:
		return map[string]interface{}{"answer": answer}
	}
}

func buildPublicIMWebhookHandler(
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	store adminIMWebhookStore,
	rawStore interface{},
	orchClient *orchestrator.Client,
	configStore adminConfigStore,
	safeRetry bool,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/webhooks/im/"), "/")
		parts := strings.Split(rest, "/")
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			WriteJSON(w, http.StatusNotFound, "Webhook 路由不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		provider := strings.ToLower(strings.TrimSpace(parts[0]))
		channelUID := strings.ToLower(strings.TrimSpace(parts[1]))

		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "IM Webhook 服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		// Step 0: Active channel & provider check (fail closed).
		channel, signingSecret, err := store.GetActiveIMWebhookChannelWithSecret(r.Context(), provider, channelUID, cfg.AdminSecretKey)
		if err != nil {
			errCode := "IM_CHANNEL_UNAVAILABLE"
			status := http.StatusNotFound
			msg := "IM 渠道不存在或已停用"
			switch {
			case errors.Is(err, adminstore.ErrUnsupportedProvider):
				errCode = "INVALID_IM_PROVIDER"
				status = http.StatusNotFound
			case errors.Is(err, adminstore.ErrIMChannelNotFound):
				errCode = "NOT_FOUND"
				status = http.StatusNotFound
			case errors.Is(err, adminstore.ErrIMChannelDisabled):
				errCode = "IM_CHANNEL_DISABLED"
				status = http.StatusUnauthorized
			default:
				status = http.StatusServiceUnavailable
			}
			emitWebhookRejectionAudit(r, rawStore, cfg, logger, provider, channelUID, errCode, "channel_lookup_rejected")
			WriteJSON(w, status, msg, map[string]string{"error_code": errCode})
			return
		}

		rawBody, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			WriteJSON(w, http.StatusBadRequest, "读取请求体失败", map[string]string{"error_code": "INVALID_BODY"})
			return
		}
		var bodyMap map[string]interface{}
		_ = json.Unmarshal(rawBody, &bodyMap)

		// Step 1: Timestamp window check (<= 300s) BEFORE signature/challenge/execution.
		tsRaw, tsSec, tsOK := extractWebhookTimestamp(r, provider)
		if !tsOK || !verifyWebhookTimestampWindow(time.Now().UTC(), tsSec) {
			emitWebhookRejectionAudit(r, rawStore, cfg, logger, provider, channelUID, "WEBHOOK_TIMESTAMP_EXPIRED", "timestamp_missing_or_expired", signingSecret)
			WriteJSON(w, http.StatusUnauthorized, "Webhook 请求时间戳已过期或无效", map[string]string{"error_code": "WEBHOOK_TIMESTAMP_EXPIRED"})
			return
		}

		// Step 2: Constant-time provider signature check BEFORE challenge/nonce/execution.
		nonceMaterial, sigOK := verifyWebhookProviderSignature(r, provider, signingSecret, tsRaw, rawBody, bodyMap)
		if !sigOK {
			emitWebhookRejectionAudit(r, rawStore, cfg, logger, provider, channelUID, "INVALID_WEBHOOK_SIGNATURE", "signature_mismatch", signingSecret)
			WriteJSON(w, http.StatusUnauthorized, "Webhook 签名校验失败", map[string]string{"error_code": "INVALID_WEBHOOK_SIGNATURE"})
			return
		}

		// Step 3: Atomic replay nonce check (TTL 10m) BEFORE challenge/DocQA execution (ADV-20A-03).
		nonceSum := sha256.Sum256([]byte(provider + ":" + channelUID + ":" + nonceMaterial + ":" + tsRaw))
		nonceHash := hex.EncodeToString(nonceSum[:])
		fresh, err := store.RecordWebhookNonceOnce(r.Context(), provider, channelUID, nonceHash, time.Now().UTC().Add(10*time.Minute))
		if err != nil {
			emitWebhookRejectionAudit(r, rawStore, cfg, logger, provider, channelUID, "AUTHZ_UNAVAILABLE", "nonce_store_error", signingSecret)
			WriteJSON(w, http.StatusServiceUnavailable, "防重放校验服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
			return
		}
		if !fresh {
			emitWebhookRejectionAudit(r, rawStore, cfg, logger, provider, channelUID, "WEBHOOK_REPLAY_DETECTED", "duplicate_nonce_replay", signingSecret)
			WriteJSON(w, http.StatusUnauthorized, "检测到重放请求，已拒绝", map[string]string{"error_code": "WEBHOOK_REPLAY_DETECTED"})
			return
		}

		// Step 4: Verified challenge or DocQA dispatch.
		if bodyMap != nil {
			if ch, ok := bodyMap["challenge"].(string); ok && strings.TrimSpace(ch) != "" {
				typ, _ := bodyMap["type"].(string)
				if provider == "feishu" || typ == "url_verification" || typ == "" {
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusOK)
					_ = json.NewEncoder(w).Encode(map[string]string{"challenge": ch})
					return
				}
			}
		}

		if len(channel.KBIDs) == 0 {
			WriteJSON(w, http.StatusForbidden, "渠道未配置可访问的知识库", map[string]string{"error_code": "API_KEY_SCOPE_DENIED"})
			return
		}

		if vStore, ok := guard.adminStore.(adminPermissionAuthVersionStore); ok && vStore != nil {
			check := adminstore.AuthVersionCheck{
				Enforce:        true,
				HasUID:         channel.OwnerUserID > 0,
				UID:            int64(channel.OwnerUserID),
				HasAuthVersion: true,
				AuthVersion:    channel.AuthVersion,
			}
			res, pErr := vStore.CheckPermissionWithAuthVersion(r.Context(), channel.OwnerSubject, "qa:ask", map[string]string{"x-kb-id": channel.KBIDs[0]}, check)
			if pErr != nil {
				if errors.Is(pErr, authz.ErrTokenRevoked) {
					WriteJSON(w, http.StatusUnauthorized, "渠道绑定账号凭证已失效", map[string]string{"error_code": "TOKEN_REVOKED"})
					return
				}
				WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
				return
			}
			if !res.Allowed {
				WriteJSON(w, http.StatusForbidden, "渠道绑定账号缺少问答权限", map[string]string{"error_code": "PERMISSION_DENIED"})
				return
			}
			*r = *r.WithContext(withAuthVersionCheckContext(r.Context(), check))
			guard.propagateAuthzResult(r, "qa:ask", res)
		}

		question := extractWebhookQuestion(bodyMap)
		if question == "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "ignored": true})
			return
		}

		snap, snapStore, snapOK := openMCPSnapshotIfConfigured(w, r, logger, guard, channel.KBIDs[0])
		if !snapOK {
			return
		}
		if snapStore != nil {
			defer closeGraphRouteReadSnapshot(logger, snapStore, snap)
		}

		answer := "已收到您的问题，当前尚未连接在线推理服务。"
		if orchClient != nil {
			profile := resolveScenarioReasoningProfile(r.Context(), configStore, "docqa", "balanced")
			forwardMap := map[string]interface{}{
				"question":          question,
				"kb_id":             channel.KBIDs[0],
				"kb_ids":            channel.KBIDs,
				"reasoning_profile": profile,
			}
			if channel.AgentUID != nil && strings.TrimSpace(*channel.AgentUID) != "" {
				forwardMap["agent_uid"] = strings.TrimSpace(*channel.AgentUID)
			}
			forwardBody, _ := json.Marshal(forwardMap)
			headers := map[string]string{
				"X-KB-ID": strings.Join(channel.KBIDs, ","),
			}
			if strings.TrimSpace(snap.SnapshotID) != "" {
				headers["X-Read-Snapshot-ID"] = snap.SnapshotID
			}
			if !attachSignedUserDelegationHeader(w, r, guard.cfg, headers, "qa:ask", "/api/internal/docqa", http.MethodPost, "", "", channel.KBIDs) {
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			defer cancel()
			status, respBytes, callErr := orchClient.DoJSONWithOptions(
				ctx,
				http.MethodPost,
				"/api/internal/docqa",
				"",
				forwardBody,
				headers,
				orchestrator.RequestOptions{Retryable: safeRetry},
			)
			if callErr != nil || status >= http.StatusBadRequest {
				WriteJSON(w, http.StatusBadGateway, "上游问答服务执行失败", map[string]string{"error_code": "UPSTREAM_REQUEST_FAILED"})
				return
			}
			var upstreamResp struct {
				Answer string `json:"answer"`
				Data   struct {
					Answer      string `json:"answer"`
					FinalAnswer string `json:"final_answer"`
				} `json:"data"`
			}
			if err := json.Unmarshal(respBytes, &upstreamResp); err == nil {
				answer = firstNonEmptyWebhookString(upstreamResp.Data.Answer, upstreamResp.Data.FinalAnswer, upstreamResp.Answer, answer)
			}
		}

		go func(uid string) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = store.RecordIMChannelEventStats(ctx, uid)
		}(channel.ChannelUID)

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(formatIMProviderReply(provider, answer))
	})
}
