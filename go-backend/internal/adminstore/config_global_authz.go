package adminstore

import (
	"context"
	"database/sql"
	"errors"
)

// ConfigGlobalAuthzOutcome represents the fail-closed result of evaluating
// global config RBAC in a single REPEATABLE READ READ ONLY transaction.
type ConfigGlobalAuthzOutcome uint8

const (
	ConfigGlobalAuthzUnavailable ConfigGlobalAuthzOutcome = iota
	ConfigGlobalAuthzIdentityRejected
	ConfigGlobalAuthzInvalidScope
	ConfigGlobalAuthzDenied
	ConfigGlobalAuthzAllowed
)

// ConfigGlobalAuthzResult carries the authorization verdict and trusted S0 user ID.
type ConfigGlobalAuthzResult struct {
	Outcome ConfigGlobalAuthzOutcome
	UserID  int64
}

type pgCatalogVerifier func(ctx context.Context, tx *sql.Tx) bool

// L2 in-transaction PostgreSQL catalog verification query (§7.2).
// This verifies primary status, RR/read-only isolation, UTF-8 database encoding,
// ordinary public tables with RLS disabled, required NOT NULL key columns,
// and expected text/timestamptz column types inside the same RR transaction.
// It does NOT replace §7.3 external C-OPS/DBA deployment closure proofs.
const pgAuthzCatalogVerifySQL = `
SELECT
	(NOT pg_is_in_recovery())
	AND current_setting('transaction_isolation') = 'repeatable read'
	AND current_setting('transaction_read_only') = 'on'
	AND EXISTS (
		SELECT 1
		FROM pg_database
		WHERE datname = current_database()
		  AND pg_encoding_to_char(encoding) = 'UTF8'
	)
	AND (
		SELECT count(*) = 5
		FROM unnest(ARRAY[
			'admin_users',
			'admin_user_role_bindings',
			'admin_roles',
			'admin_role_permissions',
			'admin_permissions'
		]) AS t(name)
		JOIN pg_class c ON c.oid = to_regclass('public.' || t.name)
		JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
		WHERE to_regclass(t.name) IS NOT NULL
		  AND to_regclass(t.name) = to_regclass('public.' || t.name)
		  AND c.relkind = 'r'
		  AND c.relrowsecurity = false
	)
	AND (
		SELECT count(*) = 10
		FROM (VALUES
			('admin_users', 'id'),
			('admin_user_role_bindings', 'id'),
			('admin_user_role_bindings', 'user_id'),
			('admin_user_role_bindings', 'role_id'),
			('admin_roles', 'id'),
			('admin_role_permissions', 'id'),
			('admin_role_permissions', 'role_id'),
			('admin_role_permissions', 'permission_id'),
			('admin_permissions', 'id'),
			('admin_permissions', 'code')
		) AS req(tbl, col)
		JOIN pg_class c ON c.oid = to_regclass('public.' || req.tbl)
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = req.col
		WHERE a.attnum > 0
		  AND NOT a.attisdropped
		  AND a.attnotnull = true
	)
	AND (
		SELECT count(*) = 4
		FROM (VALUES
			('admin_users', 'email'),
			('admin_users', 'username'),
			('admin_permissions', 'code'),
			('admin_user_role_bindings', 'scope_type')
		) AS txt(tbl, col)
		JOIN pg_class c ON c.oid = to_regclass('public.' || txt.tbl)
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = txt.col
		WHERE a.attnum > 0
		  AND NOT a.attisdropped
		  AND a.atttypid IN ('text'::regtype, 'varchar'::regtype)
	)
	AND (
		SELECT count(*) = 1
		FROM pg_class c
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'expires_at'
		WHERE c.oid = to_regclass('public.admin_user_role_bindings')
		  AND a.attnum > 0
		  AND NOT a.attisdropped
		  AND a.atttypid = 'timestamptz'::regtype
	)
`

func verifyPGAuthzCatalogInTx(ctx context.Context, tx *sql.Tx) bool {
	if ctx == nil || tx == nil {
		return false
	}
	var verified bool
	if err := tx.QueryRowContext(ctx, pgAuthzCatalogVerifySQL).Scan(&verified); err != nil {
		return false
	}
	return verified
}

// EvaluateGlobalConfigAuthz evaluates global config permission ("config:read" or
// "config:write") in a single REPEATABLE READ READ ONLY transaction with in-tx
// PostgreSQL catalog verification.
const pgAuthzAuthVersionCatalogVerifySQL = `
SELECT EXISTS (
	SELECT 1
	FROM pg_class c
	JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
	JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'auth_version'
	WHERE c.oid = to_regclass('public.admin_users')
	  AND c.relkind = 'r'
	  AND a.attnum > 0
	  AND NOT a.attisdropped
	  AND a.attnotnull = true
	  AND a.atttypid = 'bigint'::regtype
)
`

func verifyPGAuthzAuthVersionInTx(ctx context.Context, tx *sql.Tx, userID int64, check AuthVersionCheck) ConfigGlobalAuthzOutcome {
	if !check.Active() {
		return ConfigGlobalAuthzAllowed
	}
	if ctx == nil || tx == nil || userID < 1 {
		return ConfigGlobalAuthzUnavailable
	}
	var colVerified bool
	if err := tx.QueryRowContext(ctx, pgAuthzAuthVersionCatalogVerifySQL).Scan(&colVerified); err != nil || !colVerified {
		return ConfigGlobalAuthzUnavailable
	}
	var dbUserID int64
	var dbAuthVersion int64
	err := tx.QueryRowContext(ctx, `
		SELECT id, auth_version
		FROM public.admin_users
		WHERE id = $1 AND is_active = TRUE
	`, userID).Scan(&dbUserID, &dbAuthVersion)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ConfigGlobalAuthzIdentityRejected
		}
		return ConfigGlobalAuthzUnavailable
	}
	if dbAuthVersion < 1 {
		return ConfigGlobalAuthzUnavailable
	}
	if !check.HasAuthVersion || dbAuthVersion != check.AuthVersion {
		return ConfigGlobalAuthzIdentityRejected
	}
	if check.HasUID && dbUserID != check.UID {
		return ConfigGlobalAuthzIdentityRejected
	}
	return ConfigGlobalAuthzAllowed
}

func EvaluateGlobalConfigAuthz(ctx context.Context, db *sql.DB, subject string, perm string, scopeValid func() bool) ConfigGlobalAuthzResult {
	return evaluateGlobalConfigAuthzWithVerifier(ctx, db, subject, perm, scopeValid, verifyPGAuthzCatalogInTx)
}

func EvaluateGlobalConfigAuthzWithAuthVersion(ctx context.Context, db *sql.DB, subject string, perm string, scopeValid func() bool, check AuthVersionCheck) ConfigGlobalAuthzResult {
	return evaluateGlobalConfigAuthzWithAuthVersionVerifier(ctx, db, subject, perm, scopeValid, verifyPGAuthzCatalogInTx, check)
}

func evaluateGlobalConfigAuthzWithVerifier(
	ctx context.Context,
	db *sql.DB,
	subject string,
	perm string,
	scopeValid func() bool,
	verifier pgCatalogVerifier,
) ConfigGlobalAuthzResult {
	return evaluateGlobalConfigAuthzWithAuthVersionVerifier(ctx, db, subject, perm, scopeValid, verifier, AuthVersionCheck{})
}

func evaluateGlobalConfigAuthzWithAuthVersionVerifier(
	ctx context.Context,
	db *sql.DB,
	subject string,
	perm string,
	scopeValid func() bool,
	verifier pgCatalogVerifier,
	check AuthVersionCheck,
) ConfigGlobalAuthzResult {
	if perm != string(configRead) && perm != string(configWrite) {
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzUnavailable}
	}
	s, res := beginConfigOfflineIdentity(ctx, db, subject, configPermission(perm))
	if res == configReaderIdentityRejected {
		if s != nil {
			s.rollback()
		}
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzIdentityRejected}
	}
	if res != configReaderTentativeReadObservation || s == nil || s.tx == nil || s.ownedCtx == nil {
		if s != nil {
			s.rollback()
		}
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzUnavailable}
	}
	if scopeValid != nil && !scopeValid() {
		s.abort()
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzInvalidScope}
	}
	if verifier == nil || !verifier(s.ownedCtx.Context, s.tx) {
		s.abort()
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzUnavailable}
	}
	if check.Active() {
		var s0UserID int64
		if s.readContext != nil && configPositiveID(s.readContext.userID) {
			s0UserID = s.readContext.userID.value
		}
		avOutcome := verifyPGAuthzAuthVersionInTx(s.ownedCtx.Context, s.tx, s0UserID, check)
		if avOutcome != ConfigGlobalAuthzAllowed {
			s.abort()
			return ConfigGlobalAuthzResult{Outcome: avOutcome}
		}
	}
	relRes, obs := s.readRelations()
	if relRes != configReaderTentativeReadObservation || obs == nil || !obs.commitAckObserved {
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzUnavailable}
	}

	facts := obs.facts
	for _, st := range []*configReadStage{&facts.s0, &facts.s1, &facts.s2, &facts.s3, &facts.s4, &facts.s4b} {
		if st.state == configStageComplete {
			st.authoritative = true
			st.visible = true
			st.physical = true
			st.nonNullKeys = true
			st.exactBytes = true
		}
	}

	switch classifyConfigFacts(facts, configPermission(perm)) {
	case configAllow:
		if facts.context == nil || !configPositiveID(facts.context.userID) {
			return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzUnavailable}
		}
		return ConfigGlobalAuthzResult{
			Outcome: ConfigGlobalAuthzAllowed,
			UserID:  facts.context.userID.value,
		}
	case configDeny:
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzDenied}
	default:
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzUnavailable}
	}
}

func (c *Client) AuthorizeGlobalConfig(ctx context.Context, subject string, perm string, scopeValid func() bool) ConfigGlobalAuthzResult {
	return c.AuthorizeGlobalConfigWithAuthVersion(ctx, subject, perm, scopeValid, AuthVersionCheck{})
}

func (c *Client) AuthorizeGlobalConfigWithAuthVersion(ctx context.Context, subject string, perm string, scopeValid func() bool, check AuthVersionCheck) ConfigGlobalAuthzResult {
	if c == nil || c.db == nil {
		return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzUnavailable}
	}
	return EvaluateGlobalConfigAuthzWithAuthVersion(ctx, c.db, subject, perm, scopeValid, check)
}

func (c *Client) GetRetrievalMode(ctx context.Context) (RetrievalModeDTO, error) {
	if c == nil || c.db == nil {
		return RetrievalModeDTO{}, RetrievalModeUnavailable()
	}
	return NewRetrievalModeCASAdapter(c.db).Get(ctx)
}

func (c *Client) CompareAndSwapRetrievalMode(ctx context.Context, in RetrievalModeInput, actor RetrievalModeActor) (RetrievalModeDTO, error) {
	if c == nil || c.db == nil {
		return RetrievalModeDTO{}, RetrievalModeUnavailable()
	}
	return NewRetrievalModeCASAdapter(c.db).CompareAndSwap(ctx, in, actor)
}
