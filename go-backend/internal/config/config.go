package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	AppName        string
	Version        string
	Host           string
	Port           int
	LogLevel       string
	AllowedOrigins []string

	Neo4jURI      string
	Neo4jUser     string
	Neo4jPassword string
	Neo4jDatabase string
	// Neo4jConfigSource controls where the Go gateway loads Neo4j settings from:
	// env, admin, or auto.
	Neo4jConfigSource         string
	Neo4jConfigResolvedSource string
	Neo4jConfigResolutionErr  string

	PythonBackendBaseURL        string
	PythonBackendTimeoutSeconds int
	GraphBuildTimeoutSeconds    int
	PythonBackendForwardAuth    bool
	MediaStoragePath            string
	DocumentStoragePath         string
	DocumentStorageFallbackPath string
	AdminDatabaseURL            string

	AIProvider string
	AIModel    string
	AIAPIKey   string

	HTTPWriteTimeoutSeconds int

	OrchestratorRetryMax          int
	OrchestratorRetryBackoffMS    int
	OrchestratorRetryMaxBackoffMS int
	OrchestratorSafeRetryDocQA    bool
	IdempotencyCacheTTLSeconds    int

	RBACEnforceBusinessAPI  bool
	RBACAuthzMode           string
	RBACEnable              bool
	RBACFailOpenWhenUnbound bool
	AdminSecretKey          string
	AuthVersionEnforce      bool

	InternalAuthEnforce             bool
	InternalServiceSecret           string
	InternalDelegationTTLSeconds    int
	InternalDelegationMaxTTLSeconds int
	InternalClockSkewSeconds        int
	SystemGovernanceEnabled         bool

	RetrievalModeReadGateOpen  bool
	RetrievalModeWriteGateOpen bool

	AuditRejectionSpillPath         string
	AuditRejectionSpillMaxBytes     int64
	AuditRejectionSpillMaxLineBytes int

	HTTPDrainTimeoutSeconds       int
	GenerationDrainTimeoutSeconds int
	DrainLeaseNodeID              string
	OpsWriteFreezeCheckEnabled    bool
	ModelProbeAllowPrivateHosts   bool
	MCPAllowStdio                 bool
}

func Load() Config {
	loadLocalEnv()

	return Config{
		AppName:  envOrDefault("APP_NAME", "GraphInsight Go API"),
		Version:  envOrDefault("APP_VERSION", "0.1.0"),
		Host:     envOrDefault("API_HOST", "0.0.0.0"),
		Port:     envIntOrDefault("API_PORT", 8081),
		LogLevel: strings.ToLower(envOrDefault("LOG_LEVEL", "info")),
		AllowedOrigins: csvOrDefault("CORS_ALLOWED_ORIGINS", []string{
			"http://localhost:3000",
			"http://localhost:1234",
			"http://localhost:4173",
			"http://localhost:5173",
			"http://localhost:5174",
			"http://127.0.0.1:3000",
			"http://127.0.0.1:1234",
			"http://127.0.0.1:4173",
			"http://127.0.0.1:5173",
			"http://127.0.0.1:5174",
		}),

		Neo4jURI:      envOrDefault("NEO4J_URI", "bolt://localhost:7687"),
		Neo4jUser:     envOrDefault("NEO4J_USER", envOrDefault("NEO4J_USERNAME", "neo4j")),
		Neo4jPassword: envOrDefault("NEO4J_PASSWORD", "password"),
		Neo4jDatabase: envOrDefault("NEO4J_DATABASE", "neo4j"),
		Neo4jConfigSource: strings.ToLower(
			envOrDefault("NEO4J_CONFIG_SOURCE", "env"),
		),
		Neo4jConfigResolvedSource: "env",

		PythonBackendBaseURL:          envOrDefault("PYTHON_BACKEND_BASE_URL", "http://127.0.0.1:8010"),
		PythonBackendTimeoutSeconds:   envIntOrDefault("PYTHON_BACKEND_TIMEOUT_SECONDS", 60),
		GraphBuildTimeoutSeconds:      envIntOrDefault("GRAPH_BUILD_TIMEOUT_SECONDS", 300),
		PythonBackendForwardAuth:      envBoolOrDefault("PYTHON_BACKEND_FORWARD_AUTH", true),
		MediaStoragePath:              resolvePath(envOrDefault("MEDIA_STORAGE_PATH", "../backend/media")),
		DocumentStoragePath:           resolvePath(envOrDefault("DOCUMENT_STORAGE_PATH", "../backend/documents")),
		DocumentStorageFallbackPath:   resolvePath("../backend/documents"),
		AdminDatabaseURL:              envOrDefault("ADMIN_DATABASE_URL", "postgresql://graphinsight:graphinsight-dev-password@127.0.0.1:5434/graphinsight_admin"),
		AIProvider:                    envOrDefault("AI_PROVIDER", "openai"),
		AIModel:                       envOrDefault("LLM_QA_MODEL", envOrDefault("LLM_MODEL", envOrDefault("OPENAI_MODEL", ""))),
		AIAPIKey:                      envOrDefault("LLM_API_KEY", envOrDefault("OPENAI_API_KEY", "")),
		HTTPWriteTimeoutSeconds:       envIntOrDefault("HTTP_WRITE_TIMEOUT_SECONDS", 300),
		OrchestratorRetryMax:          envIntOrDefault("ORCHESTRATOR_RETRY_MAX", 2),
		OrchestratorRetryBackoffMS:    envIntOrDefault("ORCHESTRATOR_RETRY_BACKOFF_MS", 200),
		OrchestratorRetryMaxBackoffMS: envIntOrDefault("ORCHESTRATOR_RETRY_MAX_BACKOFF_MS", 1500),
		OrchestratorSafeRetryDocQA:    envBoolOrDefault("ORCHESTRATOR_SAFE_RETRY_DOCQA", false),
		IdempotencyCacheTTLSeconds:    envIntOrDefault("IDEMPOTENCY_CACHE_TTL_SECONDS", 600),

		RBACEnforceBusinessAPI:  envBoolOrDefault("RBAC_ENFORCE_BUSINESS_API", true),
		RBACAuthzMode:           normalizeRBACAuthzMode(envOrDefault("RBAC_AUTHZ_MODE", "go_db")),
		RBACEnable:              envBoolOrDefault("RBAC_ENABLE", true),
		RBACFailOpenWhenUnbound: envBoolOrDefault("RBAC_FAIL_OPEN_WHEN_UNBOUND", false),
		AdminSecretKey:          envOrDefault("ADMIN_SECRET_KEY", "your-secret-key-change-in-production"),
		AuthVersionEnforce:      envBoolOrDefault("AUTH_VERSION_ENFORCE", true),

		InternalAuthEnforce:             envBoolOrDefault("INTERNAL_AUTH_ENFORCE", true),
		InternalServiceSecret:           strings.TrimSpace(envOrDefault("INTERNAL_SERVICE_SECRET", "")),
		InternalDelegationTTLSeconds:    boundedEnvInt("INTERNAL_DELEGATION_TTL_SECONDS", 30, 1, 60),
		InternalDelegationMaxTTLSeconds: boundedEnvInt("INTERNAL_DELEGATION_MAX_TTL_SECONDS", 60, 1, 60),
		InternalClockSkewSeconds:        boundedEnvIntWithFallback("INTERNAL_AUTH_CLOCK_SKEW_SECONDS", "INTERNAL_CLOCK_SKEW_SECONDS", 5, 0, 10),
		SystemGovernanceEnabled:         envBoolOrDefault("SYSTEM_GOVERNANCE_ENABLED", true),

		RetrievalModeReadGateOpen:  envBoolOrDefault("RETRIEVAL_MODE_READ_GATE_OPEN", false),
		RetrievalModeWriteGateOpen: envBoolOrDefault("RETRIEVAL_MODE_WRITE_GATE_OPEN", false),

		AuditRejectionSpillPath:         strings.TrimSpace(envOrDefault("AUDIT_REJECTION_SPILL_PATH", "")),
		AuditRejectionSpillMaxBytes:     positiveInt64Default(envIntOrDefault("AUDIT_REJECTION_SPILL_MAX_BYTES", 4*1024*1024), 4*1024*1024),
		AuditRejectionSpillMaxLineBytes: positiveIntDefault(envIntOrDefault("AUDIT_REJECTION_SPILL_MAX_LINE_BYTES", 65536), 65536),

		HTTPDrainTimeoutSeconds:       positiveIntDefault(envIntOrDefault("HTTP_DRAIN_TIMEOUT_SECONDS", 10), 10),
		GenerationDrainTimeoutSeconds: positiveIntDefault(envIntOrDefault("GENERATION_DRAIN_TIMEOUT_SECONDS", 15), 15),
		DrainLeaseNodeID:              defaultDrainNodeID(),
		OpsWriteFreezeCheckEnabled:    envBoolOrDefault("OPS_WRITE_FREEZE_CHECK_ENABLED", false),
		ModelProbeAllowPrivateHosts:   envBoolOrDefault("MODEL_PROBE_ALLOW_PRIVATE_HOSTS", false),
		MCPAllowStdio:                 envBoolOrDefault("MCP_ALLOW_STDIO", false),
	}
}

func boundedEnvInt(key string, fallback int, minVal int, maxVal int) int {
	v := envIntOrDefault(key, fallback)
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func boundedEnvIntWithFallback(primaryKey string, fallbackKey string, fallback int, minVal int, maxVal int) int {
	if strings.TrimSpace(os.Getenv(primaryKey)) != "" {
		return boundedEnvInt(primaryKey, fallback, minVal, maxVal)
	}
	if strings.TrimSpace(os.Getenv(fallbackKey)) != "" {
		return boundedEnvInt(fallbackKey, fallback, minVal, maxVal)
	}
	return fallback
}

func normalizeRBACAuthzMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "go_db":
		return "go_db"
	case "local_jwt", "local_jwt_soft":
		return "local_jwt_soft"
	default:
		return "go_db"
	}
}

func (c Config) Addr() string {
	return c.Host + ":" + strconv.Itoa(c.Port)
}

func envOrDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envIntOrDefault(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBoolOrDefault(key string, fallback bool) bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func csvOrDefault(key string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		result = append(result, item)
	}
	if len(result) == 0 {
		return fallback
	}
	return result
}

func resolvePath(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return trimmed
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return filepath.Clean(trimmed)
	}
	return abs
}

func positiveInt64Default(v int, fallback int64) int64 {
	if v <= 0 {
		return fallback
	}
	return int64(v)
}

func positiveIntDefault(v int, fallback int) int {
	if v <= 0 {
		return fallback
	}
	return v
}


func defaultDrainNodeID() string {
	if v := strings.TrimSpace(os.Getenv("OPS_DRAIN_NODE_ID")); v != "" {
		return v
	}
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		return strings.TrimSpace(h)
	}
	return "go-api-default"
}
