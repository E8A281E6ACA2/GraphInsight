package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

// These are offline040 port tests, not the formal F-API01-02 integration runner.
// The embedded fake supplies unrelated methods; only the login port is counted.
type identityLoginStore struct {
	fakeAdminUserStore
	calls  int
	events *[]string
}

func (s *identityLoginStore) LoginAdminUser(ctx context.Context, req adminstore.UserLoginRequest) (adminstore.UserItem, error) {
	s.calls++
	if s.events != nil {
		*s.events = append(*s.events, "store-return")
	}
	return s.fakeAdminUserStore.LoginAdminUser(ctx, req)
}

const identityUserGolden = `{"id":7,"username":"alice","email":"alice@example.test","full_name":null,"phone":null,"department":null,"avatar":null,"preferred_home_path":"/workspace","is_active":true,"last_login":"2030-01-01T00:00:00Z","last_login_ip":"192.0.2.7","login_count":1,"created_at":"2029-01-01T00:00:00Z","updated_at":"2030-01-01T00:00:00Z"}`

func identityUser(t *testing.T) adminstore.UserItem {
	t.Helper()
	var user adminstore.UserItem
	if err := json.Unmarshal([]byte(identityUserGolden), &user); err != nil {
		t.Fatal(err)
	}
	return user
}

func identityJSON(t *testing.T, raw []byte) interface{} {
	t.Helper()
	var value interface{}
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func identityEqualJSON(t *testing.T, got interface{}, want string) {
	t.Helper()
	if !reflect.DeepEqual(got, identityJSON(t, []byte(want))) {
		t.Fatal("JSON differs from complete contract golden")
	}
}

func identityEnvelope(t *testing.T, rec *httptest.ResponseRecorder, status int, message, trace string) map[string]interface{} {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("HTTP status=%d want=%d", rec.Code, status)
	}
	if rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatal("content type")
	}
	value := identityJSON(t, rec.Body.Bytes()).(map[string]interface{})
	keys := 4
	if trace != "" {
		keys++
		if value["trace_id"] != trace {
			t.Fatal("trace header/body mismatch")
		}
	} else if _, ok := value["trace_id"]; ok {
		t.Fatal("trace_id must be absent without response header")
	}
	if len(value) != keys || value["code"] != float64(status) {
		t.Fatal("envelope key set/code")
	}
	for _, key := range []string{"code", "message", "data", "timestamp"} {
		if _, ok := value[key]; !ok {
			t.Fatalf("missing %s", key)
		}
	}
	if message != "" && value["message"] != message {
		t.Fatal("message mismatch")
	}
	stamp, ok := value["timestamp"].(string)
	if !ok {
		t.Fatal("timestamp type")
	}
	if _, err := time.Parse(time.RFC3339, stamp); err != nil || !strings.HasSuffix(stamp, "Z") {
		t.Fatal("timestamp must be UTC RFC3339")
	}
	return value
}

// API102/120/123 and fixture login branch matrix. Unspecified Unicode/whitespace
// password and supplemental strict-JSON behavior are deliberately not invented.
func TestIdentity040LoginInput(t *testing.T) {
	cases := []struct{ name, body string }{
		{"malformed", `{"username":`}, {"empty-body", ``},
		{"missing-username", `{"password":"SafePass123"}`}, {"missing-password", `{"username":"alice@example.test"}`},
		{"null-username", `{"username":null,"password":"SafePass123"}`}, {"null-password", `{"username":"alice@example.test","password":null}`},
		{"bad-email", `{"username":"bad","password":"SafePass123"}`}, {"empty-email", `{"username":"","password":"SafePass123"}`},
		{"blank-email", `{"username":" ","password":"SafePass123"}`},
	}
	for _, field := range []string{"username", "password"} {
		for i, value := range []string{`42`, `true`, `[]`, `{}`} {
			body := `{"username":"alice@example.test","password":` + value + `}`
			if field == "username" {
				body = `{"username":` + value + `,"password":"SafePass123"}`
			}
			cases = append(cases, struct{ name, body string }{fmt.Sprintf("%s-type-%d", field, i), body})
		}
	}
	for _, n := range []int{5, 101} {
		cases = append(cases, struct{ name, body string }{fmt.Sprintf("length-%d", n), fmt.Sprintf(`{"username":"alice@example.test","password":"%s"}`, strings.Repeat("x", n))})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &identityLoginStore{}
			signs := 0
			handler := buildAdminAuthLoginNativeHandlerWithSigner(slog.Default(), config.Config{}, store, func(string, string, time.Time) (string, error) { signs++; return "", nil })
			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/login", strings.NewReader(tc.body)))
			envelope := identityEnvelope(t, rec, 400, "", "")
			identityEqualJSON(t, envelope["data"], `{"error_code":"INVALID_BODY"}`)
			if store.calls != 0 || signs != 0 {
				t.Fatal("invalid input reached store/signer")
			}
		})
	}
	for _, n := range []int{6, 7, 8, 99, 100} {
		t.Run(fmt.Sprintf("accepted-length-%d", n), func(t *testing.T) {
			store := &identityLoginStore{fakeAdminUserStore: fakeAdminUserStore{loginUser: identityUser(t)}}
			signs := 0
			handler := buildAdminAuthLoginNativeHandlerWithSigner(slog.Default(), config.Config{}, store, func(string, string, time.Time) (string, error) { signs++; return "<synthetic-token>", nil })
			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/login", strings.NewReader(fmt.Sprintf(`{"username":"alice@example.test","password":"%s"}`, strings.Repeat("x", n)))))
			identityEnvelope(t, rec, 200, "登录成功", "")
			if store.calls != 1 || signs != 1 || len(store.loginReq.Password) != n {
				t.Fatal("valid byte boundary did not reach store/signer once")
			}
		})
	}
}

func TestIdentity040LoginErrorsAndRecovery(t *testing.T) {
	const probe = "synthetic-sensitive-error-probe"
	cases := []struct {
		name                string
		storeErr, errorSign error
		status              int
		code                string
		signs               int
	}{
		{"credentials", adminstore.ErrUserInvalidCredentials, nil, 401, "INVALID_CREDENTIALS", 0},
		{"disabled", adminstore.ErrUserDisabled, nil, 401, "USER_DISABLED", 0},
		{"store", errors.New(probe), nil, 503, "ADMIN_STORE_UNAVAILABLE", 0},
		{"signer", nil, errors.New(probe), 503, "TOKEN_ISSUE_FAILED", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			events := []string{}
			store := &identityLoginStore{fakeAdminUserStore: fakeAdminUserStore{loginUser: identityUser(t), loginErr: tc.storeErr}, events: &events}
			signs := 0
			signErr := tc.errorSign
			handler := buildAdminAuthLoginNativeHandlerWithSigner(logger, config.Config{AdminSecretKey: "synthetic-signer-secret"}, store, func(subject, secret string, expiry time.Time) (string, error) {
				signs++
				events = append(events, "sign")
				if subject != "alice@example.test" || secret != "synthetic-signer-secret" {
					t.Fatal("signer inputs")
				}
				if delta := time.Until(expiry); delta < adminAccessTokenTTL-time.Minute || delta > adminAccessTokenTTL {
					t.Fatal("24h expiry")
				}
				return "<synthetic-token>", signErr
			})
			request := func() *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				rec.Header().Set(traceHeader, "f-api01-02")
				req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/login", strings.NewReader(`{"username":"alice@example.test","password":"SafePass123"}`))
				req.Header.Set(traceHeader, "f-api01-02")
				handler(rec, req)
				return rec
			}
			rec := request()
			envelope := identityEnvelope(t, rec, tc.status, "", "f-api01-02")
			identityEqualJSON(t, envelope["data"], `{"error_code":"`+tc.code+`"}`)
			if store.calls != 1 || signs != tc.signs {
				t.Fatal("failure call counts")
			}
			for _, needle := range []string{probe, "SafePass123", "synthetic-signer-secret", "<synthetic-token>"} {
				if strings.Contains(rec.Body.String()+logs.String(), needle) {
					t.Fatal("secret in failed response/log")
				}
			}
			if tc.signs == 1 && !reflect.DeepEqual(events, []string{"store-return", "sign"}) {
				t.Fatal("store must return before signing; this is not PG commit evidence")
			}
			store.loginErr = nil
			signErr = nil
			rec = request()
			envelope = identityEnvelope(t, rec, 200, "登录成功", "f-api01-02")
			identityEqualJSON(t, envelope["data"], `{"token":"<synthetic-token>","expires_in":86400,"user":`+identityUserGolden+`}`)
			if store.calls != 2 || signs != tc.signs+1 {
				t.Fatal("explicit recovery counts")
			}
			if store.loginReq.TraceID == nil || *store.loginReq.TraceID != "f-api01-02" {
				t.Fatal("request trace propagation")
			}
		})
	}
}

func TestIdentity040NilStoreBeforeDecode(t *testing.T) {
	for _, body := range []string{`{"username":"alice@example.test","password":"SafePass123"}`, `{`} {
		t.Run(fmt.Sprintf("body-length-%d", len(body)), func(t *testing.T) {
			signs := 0
			handler := buildAdminAuthLoginNativeHandlerWithSigner(slog.Default(), config.Config{}, nil, func(string, string, time.Time) (string, error) { signs++; return "", nil })
			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/login", strings.NewReader(body)))
			envelope := identityEnvelope(t, rec, 503, "", "")
			identityEqualJSON(t, envelope["data"], `{"error_code":"ADMIN_STORE_UNAVAILABLE"}`)
			if signs != 0 {
				t.Fatal("nil store reached signer")
			}
		})
	}
}

// API93/103/104/111/114: existing typed DTOs already provide the signed
// whitelist and nullable wire behavior; protect it without rewriting DTOs.
func TestIdentity040DTOGolden(t *testing.T) {
	created := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		value  interface{}
		golden string
	}{
		{"user", identityUser(t), identityUserGolden},
		{"role", adminstore.RbacRole{ID: 2, Name: "viewer", IsSystem: true, CreatedAt: created}, `{"id":2,"name":"viewer","is_system":true,"created_at":"2029-01-01T00:00:00Z"}`},
		{"permission", adminstore.RbacPermission{ID: 3, Code: "kb:read", ResourceType: "kb", Action: "read", CreatedAt: created}, `{"id":3,"code":"kb:read","resource_type":"kb","action":"read","created_at":"2029-01-01T00:00:00Z"}`},
		{"binding", adminstore.RbacBinding{ID: 9, UserID: 7, RoleID: 2, RoleName: "viewer", ScopeType: "global", CreatedAt: created}, `{"id":9,"user_id":7,"username":null,"email":null,"role_id":2,"role_name":"viewer","scope_type":"global","tenant_id":null,"project_id":null,"kb_id":null,"expires_at":null,"created_by":null,"created_at":"2029-01-01T00:00:00Z"}`},
		{"empty-users", adminPaginatedData{Items: []adminstore.UserItem{}, Page: 1, PageSize: 20}, `{"items":[],"total":0,"page":1,"page_size":20,"total_pages":0}`},
		{"empty-roles", []adminstore.RbacRole{}, `[]`}, {"empty-permissions", []adminstore.RbacPermission{}, `[]`}, {"empty-bindings", []adminstore.RbacBinding{}, `[]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			identityEqualJSON(t, identityJSON(t, raw), tc.golden)
		})
	}
	for _, present := range []bool{false, true} {
		t.Run(fmt.Sprintf("home-present-%t", present), func(t *testing.T) {
			user := identityUser(t)
			user.PreferredHomePath = nil
			empty := ""
			if present {
				user.PreferredHomePath = &empty
			}
			raw, err := json.Marshal(user)
			if err != nil {
				t.Fatal(err)
			}
			got := identityJSON(t, raw).(map[string]interface{})
			value, ok := got["preferred_home_path"]
			if ok != present || (present && value != "") {
				t.Fatal("nil omitted but nonnil empty preserved")
			}
		})
	}
}

// Exercise the actual route registration without a proxy client or listener.
func TestIdentity040ProfileAliases(t *testing.T) {
	cfg := config.Config{AdminSecretKey: "synthetic-key"}
	token, err := issueAdminJWT("alice@example.test", cfg.AdminSecretKey, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	expired, err := issueAdminJWT("alice@example.test", cfg.AdminSecretKey, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/admin/auth/me", "/api/v1/admin/auth/profile", "/api/v1/admin/profile"} {
		for _, tc := range []struct {
			name, token string
			status      int
			code        string
		}{
			{"self", token, 200, ""}, {"anonymous", "", 401, "UNAUTHORIZED"},
			{"invalid", "synthetic-invalid-token", 401, "INVALID_TOKEN"}, {"expired", expired, 401, "INVALID_TOKEN"},
		} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				store := &fakeAdminUserStore{profileUser: identityUser(t)}
				logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
				mux := http.NewServeMux()
				guard := newBusinessPermissionGuard(cfg, logger)
				registerAdminControlPlaneRoutesWithContext(mux, cfg, logger, nil, nil, newAPIMetrics(10), nil, nil, guard, store)
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if tc.token != "" {
					req.Header.Set("Authorization", "Bearer "+tc.token)
				}
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				envelope := identityEnvelope(t, rec, tc.status, "", "")
				if tc.status == 200 {
					identityEqualJSON(t, envelope["data"], identityUserGolden)
					if envelope["message"] != "获取个人信息成功" || store.profileSubject != "alice@example.test" {
						t.Fatal("self projection subject/message")
					}
				} else {
					identityEqualJSON(t, envelope["data"], `{"error_code":"`+tc.code+`"}`)
					if store.profileSubject != "" {
						t.Fatal("rejected identity reached profile store")
					}
				}
			})
		}
	}
}

func TestIdentity040DefaultSigner(t *testing.T) {
	store := &identityLoginStore{fakeAdminUserStore: fakeAdminUserStore{loginUser: identityUser(t)}}
	handler := buildAdminAuthLoginNativeHandler(slog.Default(), config.Config{AdminSecretKey: "synthetic-key"}, store)
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/login", strings.NewReader(`{"username":"alice@example.test","password":"SafePass123"}`)))
	envelope := identityEnvelope(t, rec, 200, "登录成功", "")
	token := envelope["data"].(map[string]interface{})["token"].(string)
	claims, err := newAdminJWTVerifier("synthetic-key").verify(token)
	if err != nil || claims.Subject != "alice@example.test" {
		t.Fatal("production signer compatibility")
	}
}
