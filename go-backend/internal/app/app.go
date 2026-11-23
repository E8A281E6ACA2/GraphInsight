package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/httpserver"
	"graphinsight/go-backend/internal/logger"
)

func shutdownBudgetsFromConfig(cfg config.Config) (time.Duration, time.Duration) {
	httpSec := cfg.HTTPDrainTimeoutSeconds
	if httpSec <= 0 {
		httpSec = 10
	}
	genSec := cfg.GenerationDrainTimeoutSeconds
	if genSec <= 0 {
		genSec = 15
	}
	return time.Duration(httpSec) * time.Second, time.Duration(genSec) * time.Second
}

func Run() error {
	cfg := config.Load()
	log := logger.New(cfg.LogLevel)
	resolveTimeout := time.Duration(cfg.PythonBackendTimeoutSeconds) * time.Second
	if resolveTimeout <= 0 {
		resolveTimeout = 30 * time.Second
	}
	resolveCtx, resolveCancel := context.WithTimeout(context.Background(), resolveTimeout)
	defer resolveCancel()
	resolvedCfg, err := config.ResolveNeo4jConfig(resolveCtx, cfg)
	if err != nil {
		log.Warn("resolve neo4j config failed", "mode", cfg.Neo4jConfigSource, "error", err.Error())
	} else if resolvedCfg.Neo4jConfigResolvedSource != "env" {
		log.Info("resolved neo4j config", "mode", resolvedCfg.Neo4jConfigSource, "source", resolvedCfg.Neo4jConfigResolvedSource)
	}
	cfg = resolvedCfg
	server := httpserver.New(cfg, log)

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Start()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Info("signal received", "signal", sig.String())
		httpBudget, genBudget := shutdownBudgetsFromConfig(cfg)
		if err := server.ShutdownWithBudgets(httpBudget, genBudget); err != nil {
			return fmt.Errorf("shutdown failed: %w", err)
		}
		return nil
	case err := <-errCh:
		if err != nil {
			return err
		}
		return nil
	}
}
