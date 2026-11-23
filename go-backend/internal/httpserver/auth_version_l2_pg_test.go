package httpserver

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
)

const authVersionL2PGDDL = `
DROP TABLE IF EXISTS public.admin_logs CASCADE;
DROP TABLE IF EXISTS public.admin_configs CASCADE;
DROP TABLE IF EXISTS public.admin_user_role_bindings CASCADE;
DROP TABLE IF EXISTS public.admin_role_permissions CASCADE;
DROP TABLE IF EXISTS public.admin_permissions CASCADE;
DROP TABLE IF EXISTS public.admin_roles CASCADE;
DROP TABLE IF EXISTS public.knowledge_bases CASCADE;
DROP TABLE IF EXISTS public.admin_users CASCADE;

CREATE TABLE public.admin_users (
	id serial PRIMARY KEY,
	username varchar(50) UNIQUE NOT NULL,
	password_hash varchar(255) NOT NULL,
	email varchar(100) UNIQUE NOT NULL,
	full_name varchar(100),
	avatar varchar(255),
	phone varchar(20),
	department varchar(100),
	preferred_home_path varchar(64) DEFAULT '/admin/dashboard',
	is_active boolean DEFAULT true,
	auth_version bigint NOT NULL DEFAULT 1 CHECK (auth_version >= 1),
	last_login timestamptz,
	last_login_ip varchar(45),
	login_count integer DEFAULT 0,
	created_at timestamptz DEFAULT now(),
	updated_at timestamptz DEFAULT now()
);

CREATE TABLE public.admin_roles (
	id serial PRIMARY KEY,
	name varchar(50) UNIQUE NOT NULL,
	description text,
	is_system boolean NOT NULL DEFAULT true,
	created_at timestamptz DEFAULT now(),
	updated_at timestamptz DEFAULT now()
);

CREATE TABLE public.admin_permissions (
	id serial PRIMARY KEY,
	code varchar(100) UNIQUE NOT NULL,
	resource_type varchar(50) NOT NULL,
	action varchar(50) NOT NULL,
	description text,
	created_at timestamptz DEFAULT now()
);

CREATE TABLE public.admin_role_permissions (
	id serial PRIMARY KEY,
	role_id integer NOT NULL REFERENCES public.admin_roles(id) ON DELETE CASCADE,
	permission_id integer NOT NULL REFERENCES public.admin_permissions(id) ON DELETE CASCADE,
	created_at timestamptz DEFAULT now(),
	CONSTRAINT uq_admin_role_permission UNIQUE(role_id, permission_id)
);

CREATE TABLE public.admin_user_role_bindings (
	id serial PRIMARY KEY,
	user_id integer NOT NULL REFERENCES public.admin_users(id) ON DELETE CASCADE,
	role_id integer NOT NULL REFERENCES public.admin_roles(id) ON DELETE CASCADE,
	scope_type varchar(20) NOT NULL DEFAULT 'global',
	tenant_id varchar(100),
	project_id varchar(100),
	kb_id varchar(100),
	expires_at timestamptz,
	created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	created_at timestamptz DEFAULT now()
);

CREATE TABLE public.admin_configs (
	id serial PRIMARY KEY,
	category varchar(50) NOT NULL,
	key varchar(100) NOT NULL,
	value text NOT NULL,
	description text,
	is_sensitive boolean DEFAULT false,
	is_encrypted boolean DEFAULT false,
	updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	updated_at timestamptz DEFAULT now(),
	version integer DEFAULT 1,
	CONSTRAINT uq_admin_config_category_key UNIQUE(category, key)
);

CREATE TABLE public.admin_logs (
	id serial PRIMARY KEY,
	user_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	operator_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	tenant_id varchar(100),
	project_id varchar(100),
	kb_id varchar(100),
	trace_id varchar(100),
	action varchar(100) NOT NULL,
	resource varchar(100),
	resource_id varchar(100),
	details text,
	ip_address varchar(50),
	user_agent varchar(500),
	status varchar(20) DEFAULT 'success',
	error_message text,
	created_at timestamptz DEFAULT now()
);

CREATE TABLE public.knowledge_bases (
	id varchar(64) PRIMARY KEY,
	tenant_id varchar(100) NOT NULL,
	project_id varchar(100) NOT NULL,
	name varchar(200) NOT NULL,
	slug varchar(100),
	description text,
	status varchar(20) NOT NULL DEFAULT 'active',
	storage_prefix varchar(255) NOT NULL,
	parser_profile text,
	retrieval_profile text,
	created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	created_at timestamptz DEFAULT now(),
	updated_at timestamptz DEFAULT now(),
	archived_at timestamptz,
	metadata text
);

INSERT INTO public.admin_roles(id, name, description, is_system) VALUES
	(1, 'super_admin', 'Super Admin', true),
	(2, 'viewer', 'Viewer', true);

INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
	(1, 'graph:read', 'graph', 'read', 'Graph read'),
	(2, 'config:read', 'config', 'read', 'Config read'),
	(3, 'config:write', 'config', 'write', 'Config write'),
	(4, 'user:manage', 'user', 'manage', 'User manage'),
	(5, 'qa:ask', 'qa', 'ask', 'QA ask');

INSERT INTO public.admin_role_permissions(id, role_id, permission_id) VALUES
	(1, 1, 1),
	(2, 1, 2),
	(3, 1, 3),
	(4, 1, 4),
	(5, 1, 5),
	(6, 2, 1);

INSERT INTO public.admin_configs(id, category, key, value, description, is_sensitive, is_encrypted, updated_at, version) VALUES
	(101, 'retrieval', 'mode', 'keyword', 'Mode', false, false, '2030-01-01T00:00:00Z', 1),
	(102, 'system', 'marker', 'val', 'System marker', false, false, '2030-01-01T00:00:00Z', 1);

INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, slug, status, storage_prefix) VALUES
	('kb-alpha', 'tenant-a', 'project-a', 'KB Alpha', 'kb-alpha', 'active', 'tenant-a/project-a/kb-alpha');

SELECT setval(pg_get_serial_sequence('public.admin_roles', 'id'), 10, true);
SELECT setval(pg_get_serial_sequence('public.admin_permissions', 'id'), 10, true);
SELECT setval(pg_get_serial_sequence('public.admin_role_permissions', 'id'), 10, true);
SELECT setval(pg_get_serial_sequence('public.admin_configs', 'id'), 110, true);
`

func queryAuthVersionFromDB(t *testing.T, rawDB *sql.DB, userID int) int64 {
	t.Helper()
	var av int64
	if err := rawDB.QueryRowContext(context.Background(), `SELECT auth_version FROM public.admin_users WHERE id = $1`, userID).Scan(&av); err != nil {
		t.Fatalf("query auth_version for user %d: %v", userID, err)
	}
	return av
}

func queryLastAuditDetailsForAction(t *testing.T, rawDB *sql.DB, action string) map[string]any {
	t.Helper()
	var raw string
	if err := rawDB.QueryRowContext(context.Background(), `SELECT details FROM public.admin_logs WHERE action = $1 AND status = 'success' ORDER BY id DESC LIMIT 1`, action).Scan(&raw); err != nil {
		t.Fatalf("query audit details for action %s: %v", action, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("decode audit details %s (%s): %v", action, raw, err)
	}
	return out
}

func mustLoginVersionedToken(t *testing.T, client *http.Client, baseURL string, email string, password string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": email, "password": password})
	resp, raw, env := doJSONRequest(t, client, http.MethodPost, baseURL+"/api/v1/admin/auth/login", "", string(body), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login %s failed: status=%d body=%s", email, resp.StatusCode, string(raw))
	}
	dataMap, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("login data unexpected: %#v", env.Data)
	}
	tok, _ := dataMap["token"].(string)
	if tok == "" {
		t.Fatalf("empty login token: %s", string(raw))
	}
	return tok
}

func TestAuthVersionL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GI_AUTH_VERSION_PG_DSN"))
	if dsn == "" {
		t.Skip("GI_AUTH_VERSION_PG_DSN not set; skipping auth_version real-PG L2 suite")
	}

	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer rawDB.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := rawDB.ExecContext(ctx, authVersionL2PGDDL); err != nil {
		t.Fatalf("apply L2 PG DDL: %v", err)
	}

	cfg := config.Config{
		AppName:                    "GraphInsight AuthVersion L2 PG Test",
		Version:                    "0.1.0",
		AdminDatabaseURL:           dsn,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		RBACEnable:                 true,
		AdminSecretKey:             "gi040-02-l2-pg-secret",
		AuthVersionEnforce:         true,
		RetrievalModeReadGateOpen:  true,
		RetrievalModeWriteGateOpen: true,
		AllowedOrigins:             []string{"http://localhost:5173"},
	}

	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	defer store.Close()

	// Seed users with real bcrypt hashes via store.CreateUser, plus low IDs 1,7,8,9 for batch stress.
	alice, err := store.CreateUser(ctx, adminstore.UserCreateRequest{Username: "alice", Email: "alice@example.invalid", Password: "AlicePass123"})
	if err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}
	bob, err := store.CreateUser(ctx, adminstore.UserCreateRequest{Username: "bob", Email: "bob@example.invalid", Password: "BobPass123"})
	if err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}
	if alice.AuthVersion != 1 || bob.AuthVersion != 1 {
		t.Fatalf("expected initial auth_version=1, got alice=%d bob=%d", alice.AuthVersion, bob.AuthVersion)
	}
	// Seed explicit IDs 7, 8, 9 for deterministic [9,7,8] vs [7,9,8] batch concurrency stress.
	for _, seedID := range []int{7, 8, 9} {
		if _, err := rawDB.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version)
			VALUES ($1, $2, 'NO_LOGIN_HASH', $3, true, 1)
		`), seedID, fmt.Sprintf("batch_%d", seedID), fmt.Sprintf("batch_%d@example.invalid", seedID)); err != nil {
			t.Fatalf("seed batch user %d: %v", seedID, err)
		}
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, logger, nil, errors.New("neo4j disabled"), nil, errors.New("proxy disabled"), nil, errors.New("orch disabled"), store, newAPIMetrics(100))
	ts := httptest.NewServer(RetrievalModeTraceGuard(Trace(Recovery(logger, RequestLogging(logger, CORS(cfg.AllowedOrigins, mux)))), nil))
	defer ts.Close()
	client := ts.Client()

	// Grant Alice super_admin initially directly? No, test CreateRbacBinding in L2-01 first!
	t.Run("L2_01_OV05_RBAC_create_delete_and_idempotency", func(t *testing.T) {
		binding, err := store.CreateRbacBinding(ctx, adminstore.RbacBindingMutationRequest{
			UserID: alice.ID, RoleName: "super_admin", ScopeType: "global",
		})
		if err != nil {
			t.Fatalf("CreateRbacBinding: %v", err)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, alice.ID); gotAV != 2 {
			t.Fatalf("expected auth_version=2 after CreateRbacBinding, got %d", gotAV)
		}
		audit := queryLastAuditDetailsForAction(t, rawDB, "rbac_binding_create")
		if audit["auth_version"] != float64(2) {
			t.Fatalf("expected audit auth_version=2, got %#v", audit)
		}

		// Duplicate CreateRbacBinding must be idempotent no-op WITHOUT bumping auth_version.
		if _, err := store.CreateRbacBinding(ctx, adminstore.RbacBindingMutationRequest{
			UserID: alice.ID, RoleName: "super_admin", ScopeType: "global",
		}); err != nil {
			t.Fatalf("duplicate CreateRbacBinding: %v", err)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, alice.ID); gotAV != 2 {
			t.Fatalf("duplicate CreateRbacBinding must NOT bump auth_version, got %d", gotAV)
		}

		// Stale av=1 rejected across guard routes & /api/knowledge-bases, while av=2 passes.
		staleTok, _ := issueAdminJWTWithAuthVersion(alice.Email, int64(alice.ID), 1, cfg.AdminSecretKey, time.Now().Add(time.Hour))
		freshTok := mustLoginVersionedToken(t, client, ts.URL, alice.Email, "AlicePass123")

		for _, route := range []string{"/api/v1/admin/users", "/api/knowledge-bases"} {
			r1, b1, e1 := doJSONRequest(t, client, http.MethodGet, ts.URL+route, staleTok, "", nil)
			if r1.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, e1) != "TOKEN_REVOKED" || r1.Header.Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("stale av on %s expected 401 TOKEN_REVOKED, got %d body=%s", route, r1.StatusCode, string(b1))
			}
			r2, b2, _ := doJSONRequest(t, client, http.MethodGet, ts.URL+route, freshTok, "", nil)
			if r2.StatusCode != http.StatusOK {
				t.Fatalf("fresh av on %s expected 200, got %d body=%s", route, r2.StatusCode, string(b2))
			}
		}

		// DeleteRbacBinding bumps -> 3 and invalidates freshTok (av=2). Second delete -> ErrRbacBindingNotFound with NO bump.
		if err := store.DeleteRbacBinding(ctx, adminstore.RbacBindingDeleteRequest{BindingID: binding.ID}); err != nil {
			t.Fatalf("DeleteRbacBinding: %v", err)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, alice.ID); gotAV != 3 {
			t.Fatalf("expected auth_version=3 after DeleteRbacBinding, got %d", gotAV)
		}
		auditDel := queryLastAuditDetailsForAction(t, rawDB, "rbac_binding_delete")
		if auditDel["auth_version"] != float64(3) {
			t.Fatalf("expected delete audit auth_version=3, got %#v", auditDel)
		}
		rStale, bStale, eStale := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/knowledge-bases", freshTok, "", nil)
		if rStale.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eStale) != "TOKEN_REVOKED" {
			t.Fatalf("expected 401 TOKEN_REVOKED after DeleteRbacBinding, got %d %s", rStale.StatusCode, string(bStale))
		}
		if err := store.DeleteRbacBinding(ctx, adminstore.RbacBindingDeleteRequest{BindingID: binding.ID}); !errors.Is(err, adminstore.ErrRbacBindingNotFound) {
			t.Fatalf("expected ErrRbacBindingNotFound on second delete, got %v", err)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, alice.ID); gotAV != 3 {
			t.Fatalf("second DeleteRbacBinding must NOT bump auth_version, got %d", gotAV)
		}
		// Re-grant super_admin to Alice for subsequent tests (av -> 4).
		if _, err := store.CreateRbacBinding(ctx, adminstore.RbacBindingMutationRequest{
			UserID: alice.ID, RoleName: "super_admin", ScopeType: "global",
		}); err != nil {
			t.Fatalf("re-grant Alice binding: %v", err)
		}
	})

	t.Run("L2_02_OV06_UpdateUser_selective_bump", func(t *testing.T) {
		bobTok := mustLoginVersionedToken(t, client, ts.URL, bob.Email, "BobPass123")
		startAV := queryAuthVersionFromDB(t, rawDB, bob.ID)

		fullName := "Bob Updated"
		sameEmail := bob.Email
		sameActive := true
		updated, err := store.UpdateUser(ctx, adminstore.UserUpdateRequest{
			UserID: bob.ID, FullName: &fullName, Email: &sameEmail, IsActive: &sameActive,
		})
		if err != nil {
			t.Fatalf("UpdateUser non-security fields: %v", err)
		}
		if updated.AuthVersion != startAV || queryAuthVersionFromDB(t, rawDB, bob.ID) != startAV {
			t.Fatalf("non-security UpdateUser bumped auth_version: got %d want %d", updated.AuthVersion, startAV)
		}
		rOK, bOK, _ := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/auth/me", bobTok, "", nil)
		if rOK.StatusCode != http.StatusOK {
			t.Fatalf("old token should remain valid on non-security UpdateUser, got %d %s", rOK.StatusCode, string(bOK))
		}

		// Update email -> MUST bump +1 and invalidate old username-subject token with TOKEN_REVOKED.
		bobUserTok, _ := issueAdminJWTWithAuthVersion(bob.Username, int64(bob.ID), startAV, cfg.AdminSecretKey, time.Now().Add(time.Hour))
		newEmail := "bob.renamed@example.invalid"
		updatedEmail, err := store.UpdateUser(ctx, adminstore.UserUpdateRequest{UserID: bob.ID, Email: &newEmail})
		if err != nil {
			t.Fatalf("UpdateUser email change: %v", err)
		}
		if updatedEmail.AuthVersion != startAV+1 {
			t.Fatalf("expected auth_version %d after email change, got %d", startAV+1, updatedEmail.AuthVersion)
		}
		rRev, _, eRev := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/auth/me", bobUserTok, "", nil)
		if rRev.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eRev) != "TOKEN_REVOKED" {
			t.Fatalf("expected 401 TOKEN_REVOKED after email change, got %d", rRev.StatusCode)
		}

		// Update is_active=false -> MUST bump +1 (startAV+2), then re-enable -> +1 (startAV+3).
		inactive := false
		if _, err := store.UpdateUser(ctx, adminstore.UserUpdateRequest{UserID: bob.ID, IsActive: &inactive}); err != nil {
			t.Fatalf("UpdateUser disable: %v", err)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, bob.ID); gotAV != startAV+2 {
			t.Fatalf("expected auth_version=%d after disable, got %d", startAV+2, gotAV)
		}
		active := true
		if _, err := store.UpdateUser(ctx, adminstore.UserUpdateRequest{UserID: bob.ID, IsActive: &active}); err != nil {
			t.Fatalf("UpdateUser re-enable: %v", err)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, bob.ID); gotAV != startAV+3 {
			t.Fatalf("expected auth_version=%d after re-enable, got %d", startAV+3, gotAV)
		}
		bob.Email = newEmail
	})

	t.Run("L2_03_OV07_ToggleUserStatus_and_reenable_cutoff", func(t *testing.T) {
		preTok := mustLoginVersionedToken(t, client, ts.URL, bob.Email, "BobPass123")
		preAV := queryAuthVersionFromDB(t, rawDB, bob.ID)

		t1, err := store.ToggleUserStatus(ctx, adminstore.UserToggleStatusRequest{UserID: bob.ID})
		if err != nil || t1.IsActive || t1.AuthVersion != preAV+1 {
			t.Fatalf("ToggleUserStatus disable failed: err=%v user=%+v", err, t1)
		}
		rDis, _, eDis := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/auth/me", preTok, "", nil)
		if rDis.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eDis) != "INVALID_TOKEN" {
			t.Fatalf("disabled user expected 401 INVALID_TOKEN, got %d", rDis.StatusCode)
		}

		t2, err := store.ToggleUserStatus(ctx, adminstore.UserToggleStatusRequest{UserID: bob.ID})
		if err != nil || !t2.IsActive || t2.AuthVersion != preAV+2 {
			t.Fatalf("ToggleUserStatus re-enable failed: err=%v user=%+v", err, t2)
		}
		// Pre-disable JWT MUST STILL BE REJECTED (TOKEN_REVOKED) after user re-enabled!
		rRe, _, eRe := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/auth/me", preTok, "", nil)
		if rRe.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eRe) != "TOKEN_REVOKED" {
			t.Fatalf("re-enabled pre-disable JWT expected 401 TOKEN_REVOKED, got %d", rRe.StatusCode)
		}
		audit := queryLastAuditDetailsForAction(t, rawDB, "user_toggle_status")
		if audit["auth_version"] != float64(t2.AuthVersion) {
			t.Fatalf("expected toggle audit auth_version=%d, got %#v", t2.AuthVersion, audit)
		}
	})

	t.Run("L2_04_OV08_self_service_logout_password_and_profile", func(t *testing.T) {
		tok1 := mustLoginVersionedToken(t, client, ts.URL, bob.Email, "BobPass123")
		av1 := queryAuthVersionFromDB(t, rawDB, bob.ID)

		// Valid logout bumps +1 and writes audit.
		rOut, bOut, _ := doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/admin/auth/logout", tok1, "", nil)
		if rOut.StatusCode != http.StatusOK {
			t.Fatalf("logout expected 200, got %d %s", rOut.StatusCode, string(bOut))
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, bob.ID); gotAV != av1+1 {
			t.Fatalf("expected auth_version=%d after logout, got %d", av1+1, gotAV)
		}
		if audit := queryLastAuditDetailsForAction(t, rawDB, "logout"); audit["auth_version"] != float64(av1+1) {
			t.Fatalf("expected logout audit auth_version=%d, got %#v", av1+1, audit)
		}

		// Reusing tok1 on /auth/logout fails 401 TOKEN_REVOKED WITHOUT bumping auth_version.
		rOut2, _, eOut2 := doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/admin/auth/logout", tok1, "", nil)
		if rOut2.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eOut2) != "TOKEN_REVOKED" {
			t.Fatalf("revoked logout expected 401 TOKEN_REVOKED, got %d", rOut2.StatusCode)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, bob.ID); gotAV != av1+1 {
			t.Fatalf("revoked logout must NOT advance auth_version, got %d", gotAV)
		}

		// Revoked tok1 on change-password / profile/password checks auth_version BEFORE bcrypt (even with WRONG old password -> 401 TOKEN_REVOKED, never INVALID_PASSWORD!).
		for _, path := range []string{"/api/v1/admin/auth/change-password", "/api/v1/admin/profile/password"} {
			method := http.MethodPost
			if strings.HasPrefix(path, "/api/v1/admin/profile") {
				method = http.MethodPut
			}
			for _, oldPW := range []string{"WrongOld99", "BobPass123"} {
				rPW, bPW, ePW := doJSONRequest(t, client, method, ts.URL+path, tok1, fmt.Sprintf(`{"old_password":%q,"new_password":"BobNewPass123"}`, oldPW), nil)
				if rPW.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, ePW) != "TOKEN_REVOKED" {
					t.Fatalf("revoked %s (old=%s) expected 401 TOKEN_REVOKED before bcrypt, got %d body=%s", path, oldPW, rPW.StatusCode, string(bPW))
				}
			}
		}

		// Valid tok2 profile non-email edit keeps auth_version unchanged; email change bumps +1.
		tok2 := mustLoginVersionedToken(t, client, ts.URL, bob.Email, "BobPass123")
		av2 := queryAuthVersionFromDB(t, rawDB, bob.ID)
		rProf1, bProf1, _ := doJSONRequest(t, client, http.MethodPut, ts.URL+"/api/v1/admin/profile", tok2, `{"full_name":"Bob Profile Edit"}`, nil)
		if rProf1.StatusCode != http.StatusOK || queryAuthVersionFromDB(t, rawDB, bob.ID) != av2 {
			t.Fatalf("non-email profile PUT failed or bumped av: code=%d body=%s av=%d", rProf1.StatusCode, string(bProf1), queryAuthVersionFromDB(t, rawDB, bob.ID))
		}
		rProf2, bProf2, _ := doJSONRequest(t, client, http.MethodPut, ts.URL+"/api/v1/admin/profile", tok2, `{"email":"bob.self@example.invalid"}`, nil)
		if rProf2.StatusCode != http.StatusOK || queryAuthVersionFromDB(t, rawDB, bob.ID) != av2+1 {
			t.Fatalf("email profile PUT expected bump to %d, got code=%d body=%s av=%d", av2+1, rProf2.StatusCode, string(bProf2), queryAuthVersionFromDB(t, rawDB, bob.ID))
		}
		bob.Email = "bob.self@example.invalid"

		// Valid tok3 change-password succeeds, bumps +1, writes audit, and invalidates tok3.
		tok3 := mustLoginVersionedToken(t, client, ts.URL, bob.Email, "BobPass123")
		av3 := queryAuthVersionFromDB(t, rawDB, bob.ID)
		rCh, bCh, _ := doJSONRequest(t, client, http.MethodPut, ts.URL+"/api/v1/admin/profile/password", tok3, `{"old_password":"BobPass123","new_password":"BobNewPass456"}`, nil)
		if rCh.StatusCode != http.StatusOK || queryAuthVersionFromDB(t, rawDB, bob.ID) != av3+1 {
			t.Fatalf("profile/password expected 200 + av=%d, got %d %s", av3+1, rCh.StatusCode, string(bCh))
		}
		if audit := queryLastAuditDetailsForAction(t, rawDB, "profile_change_password"); audit["auth_version"] != float64(av3+1) {
			t.Fatalf("expected profile_change_password audit auth_version=%d, got %#v", av3+1, audit)
		}
		rOld, _, eOld := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/profile", tok3, "", nil)
		if rOld.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eOld) != "TOKEN_REVOKED" {
			t.Fatalf("expected 401 TOKEN_REVOKED after password change, got %d", rOld.StatusCode)
		}
	})

	t.Run("L2_05_OV09_admin_ResetPassword_and_DeleteUser", func(t *testing.T) {
		charlie, err := store.CreateUser(ctx, adminstore.UserCreateRequest{Username: "charlie", Email: "charlie@example.invalid", Password: "CharliePass123"})
		if err != nil {
			t.Fatalf("CreateUser charlie: %v", err)
		}
		tokC1 := mustLoginVersionedToken(t, client, ts.URL, charlie.Email, "CharliePass123")
		if err := store.ResetUserPassword(ctx, adminstore.UserResetPasswordRequest{UserID: charlie.ID, NewPassword: "CharliePass999"}); err != nil {
			t.Fatalf("ResetUserPassword: %v", err)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, charlie.ID); gotAV != 2 {
			t.Fatalf("expected auth_version=2 after ResetUserPassword, got %d", gotAV)
		}
		rReset, _, eReset := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/auth/me", tokC1, "", nil)
		if rReset.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eReset) != "TOKEN_REVOKED" {
			t.Fatalf("expected 401 TOKEN_REVOKED after ResetUserPassword, got %d", rReset.StatusCode)
		}
		tokC2 := mustLoginVersionedToken(t, client, ts.URL, charlie.Email, "CharliePass999")
		if err := store.DeleteUser(ctx, adminstore.UserDeleteRequest{UserID: charlie.ID, SoftDelete: true}); err != nil {
			t.Fatalf("soft DeleteUser: %v", err)
		}
		if gotAV := queryAuthVersionFromDB(t, rawDB, charlie.ID); gotAV != 3 {
			t.Fatalf("expected auth_version=3 after soft DeleteUser, got %d", gotAV)
		}
		rSoft, _, eSoft := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/auth/me", tokC2, "", nil)
		if rSoft.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eSoft) != "INVALID_TOKEN" {
			t.Fatalf("soft deleted user expected 401 INVALID_TOKEN, got %d", rSoft.StatusCode)
		}
		if err := store.DeleteUser(ctx, adminstore.UserDeleteRequest{UserID: charlie.ID, SoftDelete: false}); err != nil {
			t.Fatalf("hard DeleteUser: %v", err)
		}
		rHard, _, eHard := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/auth/me", tokC2, "", nil)
		if rHard.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eHard) != "INVALID_TOKEN" {
			t.Fatalf("hard deleted user expected 401 INVALID_TOKEN, got %d", rHard.StatusCode)
		}
	})

	t.Run("L2_06_OV10_batch_ops_and_concurrent_deadlock_stress", func(t *testing.T) {
		// Selective bump check: user 7 active->false bumps; user 8 disabled twice only bumps once.
		res1, err := store.BatchUpdateUserStatus(ctx, adminstore.UserBatchStatusRequest{
			UserIDs: []int{9, 7, 999, 8, alice.ID}, IsActive: false, OperatorID: &alice.ID,
		})
		if err != nil {
			t.Fatalf("BatchUpdateUserStatus false: %v", err)
		}
		if !slices.Equal(res1.UpdatedIDs, []int{7, 8, 9}) || !slices.Equal(res1.NotFoundIDs, []int{999}) || !slices.Equal(res1.SkippedSelfIDs, []int{alice.ID}) {
			t.Fatalf("unexpected sorted batch result: %+v", res1)
		}
		// Second identical disable must NOT bump auth_version again.
		av7Before := queryAuthVersionFromDB(t, rawDB, 7)
		resSame, err := store.BatchUpdateUserStatus(ctx, adminstore.UserBatchStatusRequest{UserIDs: []int{8, 7}, IsActive: false})
		if err != nil || queryAuthVersionFromDB(t, rawDB, 7) != av7Before || len(resSame.UpdatedIDs) != 2 {
			t.Fatalf("identical status batch should not bump: err=%v avAfter=%d want=%d res=%+v", err, queryAuthVersionFromDB(t, rawDB, 7), av7Before, resSame)
		}
		// BatchResetUserPasswords bumps all matched IDs.
		av8Before := queryAuthVersionFromDB(t, rawDB, 8)
		if _, err := store.BatchResetUserPasswords(ctx, adminstore.UserBatchResetPasswordRequest{UserIDs: []int{9, 7, 8}, NewPassword: "BatchPass123"}); err != nil {
			t.Fatalf("BatchResetUserPasswords: %v", err)
		}
		if queryAuthVersionFromDB(t, rawDB, 8) != av8Before+1 {
			t.Fatalf("expected BatchResetUserPasswords bump")
		}
		if audit := queryLastAuditDetailsForAction(t, rawDB, "user_batch_reset_password"); audit["auth_versions"] == nil {
			t.Fatalf("expected auth_versions in batch reset audit, got %#v", audit)
		}

		// Concurrency deadlock stress test: interleaved [9,7,8] vs [7,9,8] + RBAC bind/delete across goroutines.
		errCh := make(chan error, 60)
		var wg sync.WaitGroup
		for round := 0; round < 12; round++ {
			rIdx := round
			wg.Add(4)
			go func() {
				defer wg.Done()
				_, e := store.BatchUpdateUserStatus(ctx, adminstore.UserBatchStatusRequest{UserIDs: []int{9, 7, 8}, IsActive: rIdx%2 == 0})
				if e != nil {
					errCh <- fmt.Errorf("batchA(%d): %w", rIdx, e)
				}
			}()
			go func() {
				defer wg.Done()
				_, e := store.BatchUpdateUserStatus(ctx, adminstore.UserBatchStatusRequest{UserIDs: []int{7, 9, 8}, IsActive: rIdx%2 == 1})
				if e != nil {
					errCh <- fmt.Errorf("batchB(%d): %w", rIdx, e)
				}
			}()
			go func() {
				defer wg.Done()
				_, e := store.BatchResetUserPasswords(ctx, adminstore.UserBatchResetPasswordRequest{UserIDs: []int{8, 9, 7}, NewPassword: "StressPass123"})
				if e != nil {
					errCh <- fmt.Errorf("batchReset(%d): %w", rIdx, e)
				}
			}()
			go func() {
				defer wg.Done()
				b, e := store.CreateRbacBinding(ctx, adminstore.RbacBindingMutationRequest{UserID: 8, RoleName: "viewer", ScopeType: "kb", KBID: l2StrPtr("kb-alpha")})
				if e != nil {
					errCh <- fmt.Errorf("rbacCreate(%d): %w", rIdx, e)
					return
				}
				if de := store.DeleteRbacBinding(ctx, adminstore.RbacBindingDeleteRequest{BindingID: b.ID}); de != nil && !errors.Is(de, adminstore.ErrRbacBindingNotFound) {
					errCh <- fmt.Errorf("rbacDelete(%d): %w", rIdx, de)
				}
			}()
		}
		wg.Wait()
		close(errCh)
		for e := range errCh {
			t.Fatalf("concurrent batch/rbac stress error (must have 0 deadlocks): %v", e)
		}

		// Soft BatchDeleteUsers check
		av9Before := queryAuthVersionFromDB(t, rawDB, 9)
		if bdRes, err := store.BatchDeleteUsers(ctx, adminstore.UserBatchDeleteRequest{UserIDs: []int{9, 7}, SoftDelete: true}); err != nil || !slices.Equal(bdRes.DeletedIDs, []int{7, 9}) || queryAuthVersionFromDB(t, rawDB, 9) != av9Before+1 {
			t.Fatalf("BatchDeleteUsers soft failed: err=%v res=%+v", err, bdRes)
		}
	})

	t.Run("L2_07_OV11_and_L2_08_OV12_retrieval_mode_legacy_cutoff_and_missing_column", func(t *testing.T) {
		aliceTok := mustLoginVersionedToken(t, client, ts.URL, alice.Email, "AlicePass123")
		aliceAV := queryAuthVersionFromDB(t, rawDB, alice.ID)

		// Unversioned legacy JWT -> 401 TOKEN_REVOKED on guard/profile/kb, and 401 INVALID_TOKEN on retrieval/mode.
		legacyTok, _ := issueAdminJWT(alice.Email, cfg.AdminSecretKey, time.Now().Add(time.Hour))
		for _, ep := range []string{"/api/v1/admin/users", "/api/v1/admin/auth/me", "/api/v1/admin/profile", "/api/knowledge-bases"} {
			r, _, e := doJSONRequest(t, client, http.MethodGet, ts.URL+ep, legacyTok, "", nil)
			if r.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, e) != "TOKEN_REVOKED" {
				t.Fatalf("legacy JWT on %s expected 401 TOKEN_REVOKED, got %d", ep, r.StatusCode)
			}
		}
		rRM, _, eRM := doJSONRequest(t, client, http.MethodGet, ts.URL+retrievalModeCanonicalPath, legacyTok, "", nil)
		if rRM.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eRM) != "INVALID_TOKEN" || rRM.Header.Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("legacy JWT on retrieval/mode expected 401 INVALID_TOKEN, got %d", rRM.StatusCode)
		}

		// Stale av rejected on retrieval/mode (0 CAS mutations), valid av succeeds PUT v1->v2, then ResetUserPassword invalidates aliceTok immediately.
		staleRM, _ := issueAdminJWTWithAuthVersion(alice.Email, int64(alice.ID), aliceAV-1, cfg.AdminSecretKey, time.Now().Add(time.Hour))
		rStale, _, eStale := doJSONRequest(t, client, http.MethodPut, ts.URL+retrievalModeCanonicalPath, staleRM, `{"value":"hybrid","expected_version":1}`, nil)
		if rStale.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eStale) != "INVALID_TOKEN" {
			t.Fatalf("stale av PUT retrieval/mode expected 401 INVALID_TOKEN, got %d", rStale.StatusCode)
		}
		rOK, bOK, _ := doJSONRequest(t, client, http.MethodPut, ts.URL+retrievalModeCanonicalPath, aliceTok, `{"value":"hybrid","expected_version":1}`, nil)
		if rOK.StatusCode != http.StatusOK {
			t.Fatalf("valid PUT retrieval/mode expected 200, got %d %s", rOK.StatusCode, string(bOK))
		}
		if err := store.ResetUserPassword(ctx, adminstore.UserResetPasswordRequest{UserID: alice.ID, NewPassword: "AlicePass999"}); err != nil {
			t.Fatalf("ResetUserPassword alice: %v", err)
		}
		rRevRM, _, eRevRM := doJSONRequest(t, client, http.MethodPut, ts.URL+retrievalModeCanonicalPath, aliceTok, `{"value":"vector","expected_version":2}`, nil)
		if rRevRM.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, eRevRM) != "INVALID_TOKEN" || rRevRM.Header.Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("post-reset PUT retrieval/mode expected 401 INVALID_TOKEN, got %d", rRevRM.StatusCode)
		}

		// Verify CheckPermissionWithAuthVersion & AuthorizedKBIDsWithAuthVersion reject stale and accept current av.
		aliceTokNew := mustLoginVersionedToken(t, client, ts.URL, alice.Email, "AlicePass999")
		newClaims, err := newAdminJWTVerifier(cfg.AdminSecretKey).verify(aliceTokNew)
		if err != nil {
			t.Fatalf("verify aliceTokNew: %v", err)
		}
		if _, err := store.CheckPermissionWithAuthVersion(ctx, alice.Email, "", nil, adminstore.AuthVersionCheck{Enforce: true, HasUID: true, UID: int64(alice.ID), HasAuthVersion: true, AuthVersion: aliceAV}); !errors.Is(err, authz.ErrTokenRevoked) {
			t.Fatalf("expected ErrTokenRevoked for empty perm + stale av, got %v", err)
		}
		if res, err := store.CheckPermissionWithAuthVersion(ctx, alice.Email, "", nil, newClaims.authVersionCheck(true)); err != nil || !res.Allowed {
			t.Fatalf("expected CheckPermissionWithAuthVersion allow for valid av, got res=%+v err=%v", res, err)
		}

		// Negative catalog test: dropping auth_version fails closed 503 across retrieval/mode, guard, /knowledge-bases, /auth/me.
		if _, err := rawDB.ExecContext(ctx, `ALTER TABLE public.admin_users DROP COLUMN auth_version`); err != nil {
			t.Fatalf("drop auth_version column: %v", err)
		}
		defer func() {
			_, _ = rawDB.ExecContext(context.Background(), `ALTER TABLE public.admin_users ADD COLUMN IF NOT EXISTS auth_version bigint NOT NULL DEFAULT 1 CHECK (auth_version >= 1)`)
		}()
		rMissRM, _, eMissRM := doJSONRequest(t, client, http.MethodGet, ts.URL+retrievalModeCanonicalPath, aliceTokNew, "", nil)
		if rMissRM.StatusCode != http.StatusServiceUnavailable || decodeErrorCode(t, eMissRM) != "AUTHZ_POLICY_UNAVAILABLE" {
			t.Fatalf("missing auth_version col on retrieval/mode expected 503 AUTHZ_POLICY_UNAVAILABLE, got %d", rMissRM.StatusCode)
		}
		rMissGuard, _, eMissGuard := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/users", aliceTokNew, "", nil)
		if rMissGuard.StatusCode != http.StatusServiceUnavailable || decodeErrorCode(t, eMissGuard) != "AUTHZ_UNAVAILABLE" {
			t.Fatalf("missing auth_version col on guard expected 503 AUTHZ_UNAVAILABLE, got %d", rMissGuard.StatusCode)
		}
		rMissKB, _, eMissKB := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/knowledge-bases", aliceTokNew, "", nil)
		if rMissKB.StatusCode != http.StatusServiceUnavailable || decodeErrorCode(t, eMissKB) != "AUTHZ_UNAVAILABLE" {
			t.Fatalf("missing auth_version col on /knowledge-bases expected 503 AUTHZ_UNAVAILABLE, got %d", rMissKB.StatusCode)
		}
		rMissMe, _, eMissMe := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/auth/me", aliceTokNew, "", nil)
		if rMissMe.StatusCode != http.StatusServiceUnavailable || decodeErrorCode(t, eMissMe) != "ADMIN_STORE_UNAVAILABLE" {
			t.Fatalf("missing auth_version col on /auth/me expected 503 ADMIN_STORE_UNAVAILABLE, got %d", rMissMe.StatusCode)
		}
	})
}

func l2StrPtr(v string) *string { return &v }
