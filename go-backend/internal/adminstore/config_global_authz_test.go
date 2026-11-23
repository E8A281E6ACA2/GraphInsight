package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBuildListConfigsWhereAlwaysExcludesRetrievalMode(t *testing.T) {
	t.Parallel()

	emptyWhere, emptyArgs := buildListConfigsWhere(ConfigListQuery{})
	if emptyWhere != " WHERE NOT (LOWER(BTRIM(c.category)) = 'retrieval' AND LOWER(BTRIM(c.key)) = 'mode')" {
		t.Fatalf("unexpected empty list where: %q", emptyWhere)
	}
	if len(emptyArgs) != 0 {
		t.Fatalf("expected no args for empty list where, got %#v", emptyArgs)
	}

	sensitive := false
	filteredWhere, filteredArgs := buildListConfigsWhere(ConfigListQuery{
		Category:    "retrieval",
		Key:         "rrf",
		IsSensitive: &sensitive,
	})
	wantWhere := " WHERE c.category = $1 AND c.key LIKE $2 AND c.is_sensitive = $3 AND NOT (LOWER(BTRIM(c.category)) = 'retrieval' AND LOWER(BTRIM(c.key)) = 'mode')"
	if filteredWhere != wantWhere {
		t.Fatalf("unexpected filtered list where: got %q want %q", filteredWhere, wantWhere)
	}
	wantArgs := []interface{}{"retrieval", "%rrf%", false}
	if !reflect.DeepEqual(filteredArgs, wantArgs) {
		t.Fatalf("unexpected filtered args: %#v", filteredArgs)
	}
	// Verify SQL exclusion matches isRetrievalModeTarget case-insensitive/trimmed semantics.
	if !strings.Contains(emptyWhere, "LOWER(BTRIM(c.category)) = 'retrieval'") || !strings.Contains(emptyWhere, "LOWER(BTRIM(c.key)) = 'mode'") {
		t.Fatalf("expected case-insensitive trimmed SQL exclusion, got %q", emptyWhere)
	}
}

func TestLegacyConfigMethodsRejectRetrievalModeAtStoreLayer(t *testing.T) {
	t.Parallel()

	s := &gi070Script{}
	db := sql.OpenDB(gi070OfflineDriverAA7{script: s})
	defer db.Close()
	client := &Client{db: db}
	ctx := context.Background()

	for _, pair := range [][2]string{
		{"retrieval", "mode"},
		{" Retrieval ", " Mode "},
	} {
		if _, err := client.GetConfigItem(ctx, pair[0], pair[1]); !errors.Is(err, ErrRetrievalModeCASRequired) {
			t.Fatalf("GetConfigItem(%q,%q) err = %v, want ErrRetrievalModeCASRequired", pair[0], pair[1], err)
		}
		if _, err := client.CreateConfig(ctx, ConfigMutationRequest{Category: pair[0], Key: pair[1], Value: "hybrid"}); !errors.Is(err, ErrRetrievalModeCASRequired) {
			t.Fatalf("CreateConfig(%q,%q) err = %v, want ErrRetrievalModeCASRequired", pair[0], pair[1], err)
		}
		if _, err := client.UpdateConfig(ctx, ConfigMutationRequest{Category: pair[0], Key: pair[1], Value: "hybrid"}); !errors.Is(err, ErrRetrievalModeCASRequired) {
			t.Fatalf("UpdateConfig(%q,%q) err = %v, want ErrRetrievalModeCASRequired", pair[0], pair[1], err)
		}
		if err := client.DeleteConfig(ctx, ConfigMutationRequest{Category: pair[0], Key: pair[1]}); !errors.Is(err, ErrRetrievalModeCASRequired) {
			t.Fatalf("DeleteConfig(%q,%q) err = %v, want ErrRetrievalModeCASRequired", pair[0], pair[1], err)
		}
	}

	mixed := []ConfigBatchItem{
		{Category: "ai_service", Key: "model", Value: "gpt-4o-mini"},
		{Category: " retrieval ", Key: " MODE ", Value: "hybrid"},
	}
	if _, err := client.BatchUpdateConfigs(ctx, ConfigBatchUpdateRequest{Items: mixed}); !errors.Is(err, ErrRetrievalModeCASRequired) {
		t.Fatalf("BatchUpdateConfigs mixed batch err = %v, want ErrRetrievalModeCASRequired", err)
	}
	if s.begins != 0 || len(s.queries) != 0 {
		t.Fatalf("expected zero DB begin/query calls when rejected at store boundary, got begins=%d queries=%d", s.begins, len(s.queries))
	}
}

func TestEvaluateGlobalConfigAuthzBridgeOutcomes(t *testing.T) {
	t.Parallel()

	t.Run("invalid_permission_no_db_touch", func(t *testing.T) {
		s := gi070Fixture()
		db := sql.OpenDB(gi070OfflineDriverAA7{script: s})
		defer db.Close()
		res := evaluateGlobalConfigAuthzWithVerifier(context.Background(), db, "alice", "graph:read", nil, func(context.Context, *sql.Tx) bool {
			t.Fatal("verifier must not run on invalid permission")
			return true
		})
		if res.Outcome != ConfigGlobalAuthzUnavailable || s.begins != 0 {
			t.Fatalf("got %#v begins=%d", res, s.begins)
		}
	})

	t.Run("identity_rejected_stops_before_scope_and_verifier", func(t *testing.T) {
		s := gi070Fixture()
		s.steps[0].values = nil
		db := sql.OpenDB(gi070OfflineDriverAA7{script: s})
		defer db.Close()
		res := evaluateGlobalConfigAuthzWithVerifier(context.Background(), db, "unknown", "config:read", func() bool {
			t.Fatal("scopeValid must not run before S0 identity is proven")
			return true
		}, func(context.Context, *sql.Tx) bool {
			t.Fatal("verifier must not run after S0 rejection")
			return true
		})
		if res.Outcome != ConfigGlobalAuthzIdentityRejected || len(s.queries) != 1 || s.commits != 0 || s.rollbacks != 1 {
			t.Fatalf("unexpected outcome: %#v queries=%d commits=%d rollbacks=%d", res, len(s.queries), s.commits, s.rollbacks)
		}
	})

	t.Run("invalid_scope_aborts_before_verifier_and_s1", func(t *testing.T) {
		s := gi070Fixture()
		db := sql.OpenDB(gi070OfflineDriverAA7{script: s})
		defer db.Close()
		res := evaluateGlobalConfigAuthzWithVerifier(context.Background(), db, "alice", "config:read", func() bool {
			return false
		}, func(context.Context, *sql.Tx) bool {
			t.Fatal("verifier must not run when scope is invalid")
			return true
		})
		if res.Outcome != ConfigGlobalAuthzInvalidScope || len(s.queries) != 1 || s.commits != 0 || s.rollbacks != 1 {
			t.Fatalf("unexpected invalid scope outcome: %#v queries=%d commits=%d rollbacks=%d", res, len(s.queries), s.commits, s.rollbacks)
		}
	})

	t.Run("catalog_verifier_false_fails_closed_before_s1", func(t *testing.T) {
		s := gi070Fixture()
		db := sql.OpenDB(gi070OfflineDriverAA7{script: s})
		defer db.Close()
		res := evaluateGlobalConfigAuthzWithVerifier(context.Background(), db, "alice", "config:read", func() bool {
			return true
		}, func(context.Context, *sql.Tx) bool {
			return false
		})
		if res.Outcome != ConfigGlobalAuthzUnavailable || len(s.queries) != 1 || s.commits != 0 || s.rollbacks != 1 {
			t.Fatalf("expected fail-closed unavailable on verifier=false, got %#v queries=%d commits=%d rollbacks=%d", res, len(s.queries), s.commits, s.rollbacks)
		}
	})

	t.Run("default_catalog_verifier_fails_closed_without_pg_catalog_row", func(t *testing.T) {
		s := gi070Fixture()
		// Step 1 after S0 is the catalog verification query; make it return false.
		catalogFailRows := &gi070Rows{
			columns: []string{"ok"},
			types:   []string{"BOOL"},
			values:  [][]driver.Value{{false}},
		}
		s.steps = append([]*gi070Rows{s.steps[0], catalogFailRows}, s.steps[1:]...)
		db := sql.OpenDB(gi070OfflineDriverAA7{script: s})
		defer db.Close()
		res := EvaluateGlobalConfigAuthz(context.Background(), db, "alice", "config:read", func() bool { return true })
		if res.Outcome != ConfigGlobalAuthzUnavailable || len(s.queries) != 2 || !strings.Contains(s.queries[1], "pg_is_in_recovery") || s.commits != 0 || s.rollbacks != 1 {
			t.Fatalf("expected default catalog verifier failure, got %#v queries=%d commits=%d rollbacks=%d", res, len(s.queries), s.commits, s.rollbacks)
		}
	})

	t.Run("allowed_and_denied_outcomes", func(t *testing.T) {
		s := gi070Fixture()
		db := sql.OpenDB(gi070OfflineDriverAA7{script: s})
		defer db.Close()
		allowRes := evaluateGlobalConfigAuthzWithVerifier(context.Background(), db, "alice", "config:read", func() bool { return true }, func(_ context.Context, tx *sql.Tx) bool {
			return tx != nil
		})
		if allowRes.Outcome != ConfigGlobalAuthzAllowed || allowRes.UserID != 7 || s.commits != 1 {
			t.Fatalf("expected Allowed uid=7, got %#v commits=%d", allowRes, s.commits)
		}

		// Empty bindings (empty role domain -> s2/s3 EmptySkip) -> Denied.
		sDeny := gi070Fixture()
		sDeny.steps = []*gi070Rows{
			sDeny.steps[0],
			{columns: []string{"id", "user_id", "role_id", "scope_type", "tenant_id", "project_id", "kb_id", "expires_at"}, types: []string{"INT4", "INT4", "INT4", "TEXT", "TEXT", "TEXT", "TEXT", "TIMESTAMPTZ"}},
			{columns: []string{"id", "code"}, types: []string{"INT4", "TEXT"}, values: [][]driver.Value{{int64(9), "config:read"}}},
			{columns: []string{"id", "code"}, types: []string{"INT4", "TEXT"}, values: [][]driver.Value{{int64(9), "config:read"}}},
		}
		dbDeny := sql.OpenDB(gi070OfflineDriverAA7{script: sDeny})
		defer dbDeny.Close()
		denyRes := evaluateGlobalConfigAuthzWithVerifier(context.Background(), dbDeny, "alice", "config:read", func() bool { return true }, func(_ context.Context, tx *sql.Tx) bool {
			return tx != nil
		})
		if denyRes.Outcome != ConfigGlobalAuthzDenied || denyRes.UserID != 0 || sDeny.commits != 1 {
			t.Fatalf("expected Denied, got %#v commits=%d", denyRes, sDeny.commits)
		}
	})

	t.Run("commit_error_fails_closed", func(t *testing.T) {
		s := gi070Fixture()
		s.commitErr = errors.New("commit failed")
		db := sql.OpenDB(gi070OfflineDriverAA7{script: s})
		defer db.Close()
		res := evaluateGlobalConfigAuthzWithVerifier(context.Background(), db, "alice", "config:read", func() bool { return true }, func(_ context.Context, tx *sql.Tx) bool {
			return tx != nil
		})
		if res.Outcome != ConfigGlobalAuthzUnavailable {
			t.Fatalf("expected Unavailable on commit failure, got %#v", res)
		}
	})
}

func TestClientAuthorizeAndRetrievalWrappersFailClosedOnNil(t *testing.T) {
	t.Parallel()

	var nilClient *Client
	ctx := context.Background()
	if res := nilClient.AuthorizeGlobalConfig(ctx, "alice", "config:read", nil); res.Outcome != ConfigGlobalAuthzUnavailable {
		t.Fatalf("expected Unavailable on nil client, got %#v", res)
	}
	if _, err := nilClient.GetRetrievalMode(ctx); err == nil || err.Error() != "ADMIN_STORE_UNAVAILABLE" {
		t.Fatalf("expected ADMIN_STORE_UNAVAILABLE, got %v", err)
	}
	if _, err := nilClient.CompareAndSwapRetrievalMode(ctx, RetrievalModeInput{Value: "hybrid", ExpectedVersion: 7}, RetrievalModeActor{ID: 7, TraceID: strings.Repeat("a", 32)}); err == nil || err.Error() != "ADMIN_STORE_UNAVAILABLE" {
		t.Fatalf("expected ADMIN_STORE_UNAVAILABLE, got %v", err)
	}
	_ = time.UTC
}
