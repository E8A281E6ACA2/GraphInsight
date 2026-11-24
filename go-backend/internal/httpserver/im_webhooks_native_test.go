package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/orchestrator"
)

type imWebhookMockStore struct {
	*stage19SnapStore
	channels   map[string]adminstore.IMWebhookChannelRecord
	secrets    map[string]string
	nonces     map[string]struct{}
	adminKey   string
}

func newIMWebhookMockStore(adminKey string) *imWebhookMockStore {
	return &imWebhookMockStore{
		stage19SnapStore: &stage19SnapStore{stage19MockStore: newStage19MockStore(true)},
		channels:         make(map[string]adminstore.IMWebhookChannelRecord),
		secrets:          make(map[string]string),
		nonces:           make(map[string]struct{}),
		adminKey:         adminKey,
	}
}

func (m *imWebhookMockStore) CreateIMWebhookChannel(_ context.Context, input adminstore.CreateIMWebhookChannelInput, adminSecretKey string) (adminstore.IMWebhookChannelRecord, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	uid := input.ChannelUID
	if uid == "" {
		uid = "imc-" + input.Provider + "-1"
	}
	rawSec := strings.TrimSpace(input.SigningSecret)
	if rawSec == "" {
		rawSec = "gi_whsec_auto_secret_123456"
	}
	enc, err := adminstore.EncryptModelAPIKey(adminSecretKey, rawSec)
	if err != nil {
		return adminstore.IMWebhookChannelRecord{}, "", err
	}
	enabled := true
	if input.IsEnabled != nil {
		enabled = *input.IsEnabled
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rec := adminstore.IMWebhookChannelRecord{
		ID:                  int64(len(m.channels) + 1),
		ChannelUID:          uid,
		Provider:            input.Provider,
		Name:                input.Name,
		Description:         input.Description,
		SigningSecretMasked: adminstore.MaskModelAPIKey(rawSec),
		KBIDs:               append([]string(nil), input.KBIDs...),
		AgentUID:            input.AgentUID,
		OwnerUserID:         input.OwnerUserID,
		OwnerSubject:        input.OwnerSubject,
		AuthVersion:         input.AuthVersion,
		IsEnabled:           enabled,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	m.channels[uid] = rec
	m.secrets[uid] = enc
	return rec, rawSec, nil
}

func (m *imWebhookMockStore) ListIMWebhookChannels(_ context.Context) ([]adminstore.IMWebhookChannelRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]adminstore.IMWebhookChannelRecord, 0, len(m.channels))
	for _, ch := range m.channels {
		if ch.DeletedAt == nil {
			out = append(out, ch)
		}
	}
	return out, nil
}

func (m *imWebhookMockStore) GetIMWebhookChannel(_ context.Context, channelUID string) (adminstore.IMWebhookChannelRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[channelUID]
	if !ok || ch.DeletedAt != nil {
		return adminstore.IMWebhookChannelRecord{}, adminstore.ErrIMChannelNotFound
	}
	return ch, nil
}

func (m *imWebhookMockStore) GetActiveIMWebhookChannelWithSecret(_ context.Context, provider string, channelUID string, adminSecretKey string) (adminstore.IMWebhookChannelRecord, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[channelUID]
	if !ok || ch.DeletedAt != nil || ch.Provider != provider {
		return adminstore.IMWebhookChannelRecord{}, "", adminstore.ErrIMChannelNotFound
	}
	if !ch.IsEnabled {
		return adminstore.IMWebhookChannelRecord{}, "", adminstore.ErrIMChannelDisabled
	}
	plain, err := adminstore.DecryptModelAPIKey(adminSecretKey, m.secrets[channelUID])
	if err != nil {
		return adminstore.IMWebhookChannelRecord{}, "", err
	}
	return ch, plain, nil
}

func (m *imWebhookMockStore) UpdateIMWebhookChannel(_ context.Context, channelUID string, input adminstore.UpdateIMWebhookChannelInput) (adminstore.IMWebhookChannelRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[channelUID]
	if !ok || ch.DeletedAt != nil {
		return adminstore.IMWebhookChannelRecord{}, adminstore.ErrIMChannelNotFound
	}
	if input.Name != nil {
		ch.Name = *input.Name
	}
	if input.HasKBIDs {
		ch.KBIDs = append([]string(nil), input.KBIDs...)
	}
	if input.IsEnabled != nil {
		ch.IsEnabled = *input.IsEnabled
	}
	ch.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	m.channels[channelUID] = ch
	return ch, nil
}

func (m *imWebhookMockStore) RotateIMWebhookChannelSecret(_ context.Context, channelUID string, newSecretOpt string, adminSecretKey string, _ *int) (adminstore.IMWebhookChannelRecord, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[channelUID]
	if !ok || ch.DeletedAt != nil {
		return adminstore.IMWebhookChannelRecord{}, "", adminstore.ErrIMChannelNotFound
	}
	rawSec := strings.TrimSpace(newSecretOpt)
	if rawSec == "" {
		rawSec = "gi_whsec_rotated_secret_9876"
	}
	enc, err := adminstore.EncryptModelAPIKey(adminSecretKey, rawSec)
	if err != nil {
		return adminstore.IMWebhookChannelRecord{}, "", err
	}
	m.secrets[channelUID] = enc
	ch.SigningSecretMasked = adminstore.MaskModelAPIKey(rawSec)
	m.channels[channelUID] = ch
	return ch, rawSec, nil
}

func (m *imWebhookMockStore) SoftDeleteIMWebhookChannel(_ context.Context, channelUID string, _ *int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[channelUID]
	if !ok || ch.DeletedAt != nil {
		return adminstore.ErrIMChannelNotFound
	}
	now := time.Now().UTC().Format(time.RFC3339)
	ch.DeletedAt = &now
	ch.IsEnabled = false
	m.channels[channelUID] = ch
	return nil
}

func (m *imWebhookMockStore) RecordWebhookNonceOnce(_ context.Context, provider string, channelUID string, nonceHash string, _ time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := provider + ":" + channelUID + ":" + nonceHash
	if _, dup := m.nonces[k]; dup {
		return false, nil
	}
	m.nonces[k] = struct{}{}
	return true, nil
}

func (m *imWebhookMockStore) RecordIMChannelEventStats(_ context.Context, channelUID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ch, ok := m.channels[channelUID]; ok {
		ch.TotalEvents++
		m.channels[channelUID] = ch
	}
	return nil
}

func TestIMWebhookAdminAndCryptoReplayVerification(t *testing.T) {
	const jwtSecret = "stage20-webhook-admin-secret-0123456"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"code":200,"data":{"answer":"IM Bot Reply OK"}}`)
	}))
	defer upstream.Close()

	orchClient, err := orchestrator.New(config.Config{
		PythonBackendBaseURL:  upstream.URL,
		InternalServiceSecret: "internal-tok",
		AdminSecretKey:        jwtSecret,
	})
	if err != nil {
		t.Fatalf("orchestrator.New failed: %v", err)
	}

	store := newIMWebhookMockStore(jwtSecret)
	cfg := config.Config{
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
		AuthVersionEnforce:     true,
		AdminSecretKey:         jwtSecret,
		InternalServiceSecret:  "internal-tok",
	}
	guard := newBusinessPermissionGuard(cfg, logger, store)
	mux := http.NewServeMux()
	adminH := buildAdminIMChannelsHandler(cfg, logger, store, store, store, store)
	mux.HandleFunc("/api/v1/admin/im/channels", adminH)
	mux.HandleFunc("/api/v1/admin/im/channels/", adminH)
	mux.HandleFunc("/api/v1/webhooks/im/", buildPublicIMWebhookHandler(cfg, logger, guard, store, store, orchClient, nil, false))

	adminJWT := makeStage19TestJWT(jwtSecret, 1, "admin", 1)

	// 1. Create Slack channel -> signing_secret returned once, masked on list, scrubbed in audit
	slackSecret := "slack_signing_secret_stage20_xyz"
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/im/channels", strings.NewReader(`{
		"provider":"slack","name":"Slack QA","signing_secret":"`+slackSecret+`","kb_ids":["kb-alpha"]
	}`))
	createReq.Header.Set("Authorization", "Bearer "+adminJWT)
	createRec := httptest.NewRecorder()
	mux.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create slack channel failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var cResp struct {
		Data struct {
			Channel       adminstore.IMWebhookChannelRecord `json:"channel"`
			SigningSecret string                            `json:"signing_secret"`
		} `json:"data"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &cResp)
	slackUID := cResp.Data.Channel.ChannelUID
	if cResp.Data.SigningSecret != slackSecret {
		t.Fatalf("expected signing_secret once on create")
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/im/channels", nil)
	listReq.Header.Set("Authorization", "Bearer "+adminJWT)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || strings.Contains(listRec.Body.String(), slackSecret) {
		t.Fatalf("list channels leaked plaintext secret: %d %s", listRec.Code, listRec.Body.String())
	}

	// 2. Reject stale timestamp BEFORE signature/challenge (ADV-20A-03)
	staleTS := strconv.FormatInt(time.Now().UTC().Add(-600*time.Second).Unix(), 10)
	challengeBody := `{"type":"url_verification","challenge":"evil-echo"}`
	macStale := hmac.New(sha256.New, []byte(slackSecret))
	_, _ = macStale.Write([]byte("v0:" + staleTS + ":" + challengeBody))
	sigStale := "v0=" + hex.EncodeToString(macStale.Sum(nil))
	staleReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/im/slack/"+slackUID, strings.NewReader(challengeBody))
	staleReq.Header.Set("X-Slack-Request-Timestamp", staleTS)
	staleReq.Header.Set("X-Slack-Signature", sigStale)
	staleRec := httptest.NewRecorder()
	mux.ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusUnauthorized || !strings.Contains(staleRec.Body.String(), "WEBHOOK_TIMESTAMP_EXPIRED") {
		t.Fatalf("expected 401 WEBHOOK_TIMESTAMP_EXPIRED, got %d %s", staleRec.Code, staleRec.Body.String())
	}

	// 3. Reject invalid signature BEFORE challenge/nonce
	nowTS := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	badSigReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/im/slack/"+slackUID, strings.NewReader(challengeBody))
	badSigReq.Header.Set("X-Slack-Request-Timestamp", nowTS)
	badSigReq.Header.Set("X-Slack-Signature", "v0=deadbeef")
	badSigRec := httptest.NewRecorder()
	mux.ServeHTTP(badSigRec, badSigReq)
	if badSigRec.Code != http.StatusUnauthorized || !strings.Contains(badSigRec.Body.String(), "INVALID_WEBHOOK_SIGNATURE") {
		t.Fatalf("expected 401 INVALID_WEBHOOK_SIGNATURE, got %d %s", badSigRec.Code, badSigRec.Body.String())
	}

	// 4. Valid Slack Q&A call -> 200 {"text":"IM Bot Reply OK"} + ReadSnapshot; identical replay -> 401 WEBHOOK_REPLAY_DETECTED
	qaBody := `{"text":"Summarize alpha KB"}`
	macOK := hmac.New(sha256.New, []byte(slackSecret))
	_, _ = macOK.Write([]byte("v0:" + nowTS + ":" + qaBody))
	sigOK := "v0=" + hex.EncodeToString(macOK.Sum(nil))
	qaReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/im/slack/"+slackUID, strings.NewReader(qaBody))
	qaReq.Header.Set("X-Slack-Request-Timestamp", nowTS)
	qaReq.Header.Set("X-Slack-Signature", sigOK)
	qaRec := httptest.NewRecorder()
	mux.ServeHTTP(qaRec, qaReq)
	if qaRec.Code != http.StatusOK || !strings.Contains(qaRec.Body.String(), "IM Bot Reply OK") {
		t.Fatalf("expected 200 slack reply, got %d %s", qaRec.Code, qaRec.Body.String())
	}
	replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/im/slack/"+slackUID, strings.NewReader(qaBody))
	replayReq.Header.Set("X-Slack-Request-Timestamp", nowTS)
	replayReq.Header.Set("X-Slack-Signature", sigOK)
	replayRec := httptest.NewRecorder()
	mux.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusUnauthorized || !strings.Contains(replayRec.Body.String(), "WEBHOOK_REPLAY_DETECTED") {
		t.Fatalf("expected 401 WEBHOOK_REPLAY_DETECTED on replay, got %d %s", replayRec.Code, replayRec.Body.String())
	}

	// 5. Verify Feishu, DingTalk, WeCom signatures also verify cleanly
	feishuRec, feishuSecret, _ := store.CreateIMWebhookChannel(context.Background(), adminstore.CreateIMWebhookChannelInput{
		Provider: "feishu", Name: "Feishu Bot", SigningSecret: "feishu_sec_123", KBIDs: []string{"kb-alpha"}, OwnerUserID: 1, OwnerSubject: "admin", AuthVersion: 1,
	}, jwtSecret)
	feishuBody := `{"challenge":"feishu-chal-ok"}`
	fMac := hmac.New(sha256.New, []byte(feishuSecret))
	_, _ = fMac.Write([]byte(nowTS + "\n" + feishuBody))
	fReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/im/feishu/"+feishuRec.ChannelUID, strings.NewReader(feishuBody))
	fReq.Header.Set("X-Lark-Request-Timestamp", nowTS)
	fReq.Header.Set("X-Lark-Request-Nonce", "nonce-f1")
	fReq.Header.Set("X-Lark-Signature", base64.StdEncoding.EncodeToString(fMac.Sum(nil)))
	fRes := httptest.NewRecorder()
	mux.ServeHTTP(fRes, fReq)
	if fRes.Code != http.StatusOK || !strings.Contains(fRes.Body.String(), "feishu-chal-ok") {
		t.Fatalf("feishu verified challenge failed: %d %s", fRes.Code, fRes.Body.String())
	}

	dtRec, dtSecret, _ := store.CreateIMWebhookChannel(context.Background(), adminstore.CreateIMWebhookChannelInput{
		Provider: "dingtalk", Name: "DingTalk Bot", SigningSecret: "dt_sec_123", KBIDs: []string{"kb-alpha"}, OwnerUserID: 1, OwnerSubject: "admin", AuthVersion: 1,
	}, jwtSecret)
	msTS := fmt.Sprintf("%d", time.Now().UTC().UnixMilli())
	dMac := hmac.New(sha256.New, []byte(dtSecret))
	_, _ = dMac.Write([]byte(msTS + "\n" + dtSecret))
	dReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/im/dingtalk/"+dtRec.ChannelUID+"?timestamp="+msTS, strings.NewReader(`{"text":{"content":"hi"}}`))
	dReq.Header.Set("sign", base64.StdEncoding.EncodeToString(dMac.Sum(nil)))
	dRes := httptest.NewRecorder()
	mux.ServeHTTP(dRes, dReq)
	if dRes.Code != http.StatusOK || !strings.Contains(dRes.Body.String(), "IM Bot Reply OK") {
		t.Fatalf("dingtalk webhook failed: %d %s", dRes.Code, dRes.Body.String())
	}

	wcRec, wcSecret, _ := store.CreateIMWebhookChannel(context.Background(), adminstore.CreateIMWebhookChannelInput{
		Provider: "wecom", Name: "WeCom Bot", SigningSecret: "wc_sec_123", KBIDs: []string{"kb-alpha"}, OwnerUserID: 1, OwnerSubject: "admin", AuthVersion: 1,
	}, jwtSecret)
	wcBody := `{"encrypt":"enc_payload_1"}`
	wcParts := []string{wcSecret, nowTS, "wc-nonce-1", "enc_payload_1"}
	sort.Strings(wcParts)
	wcSum := sha1.Sum([]byte(strings.Join(wcParts, "")))
	wcReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/im/wecom/"+wcRec.ChannelUID, strings.NewReader(wcBody))
	wcReq.Header.Set("X-WeCom-Timestamp", nowTS)
	wcReq.Header.Set("X-WeCom-Nonce", "wc-nonce-1")
	wcReq.Header.Set("X-WeCom-Signature", hex.EncodeToString(wcSum[:]))
	wcRes := httptest.NewRecorder()
	mux.ServeHTTP(wcRes, wcReq)
	if wcRes.Code != http.StatusOK {
		t.Fatalf("wecom webhook failed: %d %s", wcRes.Code, wcRes.Body.String())
	}

	// Ensure rejection audit logs never contain plaintext signing secrets
	rejDump, _ := json.Marshal(store.rejectionAudits)
	if strings.Contains(string(rejDump), slackSecret) {
		t.Fatalf("plaintext signing secret leaked into rejection audit: %s", string(rejDump))
	}
}
