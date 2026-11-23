package app

import (
	"testing"
	"time"

	"graphinsight/go-backend/internal/config"
)

func TestShutdownBudgetsAreStrictlyIndependent(t *testing.T) {
	cfg := config.Config{
		HTTPDrainTimeoutSeconds:       3,
		GenerationDrainTimeoutSeconds: 42,
	}
	httpBudget, genBudget := shutdownBudgetsFromConfig(cfg)
	if httpBudget != 3*time.Second {
		t.Fatalf("expected 3s http budget, got %v", httpBudget)
	}
	if genBudget != 42*time.Second {
		t.Fatalf("expected 42s generation budget, got %v", genBudget)
	}
	if httpBudget == genBudget {
		t.Fatalf("expected independent http and generation budgets, both %v", httpBudget)
	}

	defHTTP, defGen := shutdownBudgetsFromConfig(config.Config{})
	if defHTTP != 10*time.Second || defGen != 15*time.Second {
		t.Fatalf("expected fallback defaults (10s, 15s), got (%v, %v)", defHTTP, defGen)
	}
}
