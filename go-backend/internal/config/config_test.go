package config

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadDefaultsToGoDBAuthzMode(t *testing.T) {
	t.Setenv("RBAC_AUTHZ_MODE", "")

	cfg := Load()

	if cfg.RBACAuthzMode != "go_db" {
		t.Fatalf("expected default RBAC authz mode go_db, got %q", cfg.RBACAuthzMode)
	}
}

func TestLoadNormalizesLegacyLocalJWTAlias(t *testing.T) {
	t.Setenv("RBAC_AUTHZ_MODE", "local_jwt")

	cfg := Load()

	if cfg.RBACAuthzMode != "local_jwt_soft" {
		t.Fatalf("expected legacy local_jwt alias to normalize to local_jwt_soft, got %q", cfg.RBACAuthzMode)
	}
}

func TestLoadFallsBackUnknownAuthzModeToGoDB(t *testing.T) {
	t.Setenv("RBAC_AUTHZ_MODE", "python")

	cfg := Load()

	if cfg.RBACAuthzMode != "go_db" {
		t.Fatalf("expected unsupported authz mode to normalize to go_db, got %q", cfg.RBACAuthzMode)
	}
}

func TestLoadDefaultCORSOriginsIncludeLocalE2EPreview(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	cfg := Load()

	for _, origin := range []string{
		"http://127.0.0.1:1234",
		"http://localhost:1234",
		"http://127.0.0.1:4173",
		"http://localhost:4173",
	} {
		if !slices.Contains(cfg.AllowedOrigins, origin) {
			t.Fatalf("expected default CORS origins to include %q, got %#v", origin, cfg.AllowedOrigins)
		}
	}
}

func TestLoadResolvesMediaStoragePath(t *testing.T) {
	t.Setenv("MEDIA_STORAGE_PATH", "../backend/media")

	cfg := Load()

	if !filepath.IsAbs(cfg.MediaStoragePath) {
		t.Fatalf("expected absolute media storage path, got %q", cfg.MediaStoragePath)
	}
}

func TestLoadResolvesDocumentStoragePath(t *testing.T) {
	t.Setenv("DOCUMENT_STORAGE_PATH", "../backend/documents")

	cfg := Load()

	if !filepath.IsAbs(cfg.DocumentStoragePath) {
		t.Fatalf("expected absolute document storage path, got %q", cfg.DocumentStoragePath)
	}
	if !filepath.IsAbs(cfg.DocumentStorageFallbackPath) {
		t.Fatalf("expected absolute document fallback path, got %q", cfg.DocumentStorageFallbackPath)
	}
}

func TestLoadDefaultsRetrievalModeGatesClosed(t *testing.T) {
	t.Setenv("RETRIEVAL_MODE_READ_GATE_OPEN", "")
	t.Setenv("RETRIEVAL_MODE_WRITE_GATE_OPEN", "")

	cfg := Load()

	if cfg.RetrievalModeReadGateOpen {
		t.Fatalf("expected RetrievalModeReadGateOpen default false")
	}
	if cfg.RetrievalModeWriteGateOpen {
		t.Fatalf("expected RetrievalModeWriteGateOpen default false")
	}
}

func TestLoadDefaultsAuthVersionEnforceTrue(t *testing.T) {
	t.Setenv("AUTH_VERSION_ENFORCE", "")
	cfg := Load()
	if !cfg.AuthVersionEnforce {
		t.Fatalf("expected AuthVersionEnforce default true")
	}

	t.Setenv("AUTH_VERSION_ENFORCE", "false")
	cfgDisabled := Load()
	if cfgDisabled.AuthVersionEnforce {
		t.Fatalf("expected AuthVersionEnforce=false when env is false")
	}

	if (Config{}).AuthVersionEnforce {
		t.Fatalf("expected zero-value Config{}.AuthVersionEnforce == false")
	}
}

func TestLoadDefaultsInternalAuthConfig(t *testing.T) {
	for _, key := range []string{
		"INTERNAL_AUTH_ENFORCE",
		"INTERNAL_SERVICE_SECRET",
		"INTERNAL_DELEGATION_TTL_SECONDS",
		"INTERNAL_DELEGATION_MAX_TTL_SECONDS",
		"INTERNAL_AUTH_CLOCK_SKEW_SECONDS",
		"INTERNAL_CLOCK_SKEW_SECONDS",
		"SYSTEM_GOVERNANCE_ENABLED",
	} {
		t.Setenv(key, "")
	}

	cfg := Load()
	if !cfg.InternalAuthEnforce {
		t.Fatalf("expected InternalAuthEnforce default true")
	}
	if !cfg.SystemGovernanceEnabled {
		t.Fatalf("expected SystemGovernanceEnabled default true")
	}
	if cfg.InternalDelegationTTLSeconds != 30 {
		t.Fatalf("expected InternalDelegationTTLSeconds=30, got %d", cfg.InternalDelegationTTLSeconds)
	}
	if cfg.InternalDelegationMaxTTLSeconds != 60 {
		t.Fatalf("expected InternalDelegationMaxTTLSeconds=60, got %d", cfg.InternalDelegationMaxTTLSeconds)
	}
	if cfg.InternalClockSkewSeconds != 5 {
		t.Fatalf("expected InternalClockSkewSeconds=5, got %d", cfg.InternalClockSkewSeconds)
	}
	if (Config{}).InternalAuthEnforce {
		t.Fatalf("expected zero-value Config{}.InternalAuthEnforce == false")
	}
	if (Config{}).SystemGovernanceEnabled {
		t.Fatalf("expected zero-value Config{}.SystemGovernanceEnabled == false")
	}

	t.Setenv("INTERNAL_DELEGATION_TTL_SECONDS", "999")
	t.Setenv("INTERNAL_DELEGATION_MAX_TTL_SECONDS", "999")
	t.Setenv("INTERNAL_AUTH_CLOCK_SKEW_SECONDS", "99")
	bounded := Load()
	if bounded.InternalDelegationTTLSeconds != 60 || bounded.InternalDelegationMaxTTLSeconds != 60 || bounded.InternalClockSkewSeconds != 10 {
		t.Fatalf("expected clamped bounds (60,60,10), got (%d,%d,%d)", bounded.InternalDelegationTTLSeconds, bounded.InternalDelegationMaxTTLSeconds, bounded.InternalClockSkewSeconds)
	}
}

func TestLoadModelProbeAllowPrivateHosts(t *testing.T) {
	t.Setenv("MODEL_PROBE_ALLOW_PRIVATE_HOSTS", "")
	if cfg := Load(); cfg.ModelProbeAllowPrivateHosts {
		t.Fatalf("expected ModelProbeAllowPrivateHosts default false")
	}
	t.Setenv("MODEL_PROBE_ALLOW_PRIVATE_HOSTS", "true")
	if cfg := Load(); !cfg.ModelProbeAllowPrivateHosts {
		t.Fatalf("expected ModelProbeAllowPrivateHosts=true when env is true")
	}
}
