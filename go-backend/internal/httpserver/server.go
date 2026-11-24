package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/graph"
	"graphinsight/go-backend/internal/orchestrator"
	"graphinsight/go-backend/internal/proxy"
)

type Server struct {
	cfg           config.Config
	logger        *slog.Logger
	httpServer    *http.Server
	graphService  *graph.Service
	adminStore    *adminstore.Client
	generationHub *generationStreamHub
	draining      atomic.Bool
	closeHook     func()
}

func New(cfg config.Config, logger *slog.Logger) *Server {
	mux := http.NewServeMux()
	apiMetrics := newAPIMetrics(5000)
	genHub := newGenerationStreamHub()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	graphSvc, graphInitErr := graph.NewService(ctx, cfg, logger)
	if graphInitErr != nil {
		logger.Warn("neo4j init failed, query endpoint will return 503", "error", graphInitErr.Error())
	}

	proxyClient, proxyInitErr := proxy.New(cfg)
	if proxyInitErr != nil {
		logger.Warn("python proxy init failed, extraction routes will return 503", "error", proxyInitErr.Error())
	}

	adminStore, adminStoreErr := adminstore.New(cfg)
	if adminStoreErr != nil {
		logger.Warn("admin store init failed, rbac native reads may return 503", "error", adminStoreErr.Error())
	} else {
		adminStore.SetAuditLogger(logger)
		adminCtx, adminCancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := adminStore.CheckHealth(adminCtx); err != nil {
			logger.Warn("admin store health check failed, rbac native reads may return 503", "error", err.Error())
		}
		adminCancel()
		replayCtx, replayCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if res, rErr := adminStore.ReplayDurableSpill(replayCtx); rErr != nil {
			logger.Warn("startup durable audit spill replay incomplete", "error", rErr.Error(), "remaining_lines", res.RemainingLines)
		} else if res.ReplayedCount > 0 || res.DuplicateSkipped > 0 || res.TornSkipped > 0 {
			logger.Info("startup durable audit spill replayed", "replayed", res.ReplayedCount, "duplicate_skipped", res.DuplicateSkipped, "torn_skipped", res.TornSkipped, "remaining_lines", res.RemainingLines)
		}
		replayCancel()
	}

	orchestratorClient, orchestratorInitErr := orchestrator.New(cfg)
	if orchestratorInitErr != nil {
		logger.Warn("orchestrator client init failed, orchestrated routes may degrade", "error", orchestratorInitErr.Error())
	}

	srv := &Server{
		cfg:           cfg,
		logger:        logger,
		graphService:  graphSvc,
		adminStore:    adminStore,
		generationHub: genHub,
	}

	registerRoutesForServer(
		mux,
		cfg,
		logger,
		graphSvc,
		graphInitErr,
		proxyClient,
		proxyInitErr,
		orchestratorClient,
		orchestratorInitErr,
		adminStore,
		serverRouteHooks{
			draining:      &srv.draining,
			generationHub: genHub,
		},
		apiMetrics,
	)

	// Runtime layering (ADV-12A-V2-01):
	// RetrievalModeTraceGuard -> Trace -> Recovery -> RequestLogging -> GlobalOperationLogCapture -> CORS -> OpsWriteFreezeGuard -> mux
	handler := OpsWriteFreezeGuard(cfg, adminStore, logger, mux)
	handler = CORS(cfg.AllowedOrigins, handler)
	var logRecorder adminLogRecorder
	if adminStore != nil {
		logRecorder = adminStore
	}
	handler = GlobalOperationLogCapture(logger, logRecorder, handler)
	handler = RequestLogging(logger, handler, apiMetrics)
	handler = Recovery(logger, handler)
	handler = Trace(handler)
	handler = RetrievalModeTraceGuard(handler, nil)

	httpServer := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      time.Duration(cfg.HTTPWriteTimeoutSeconds) * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if httpServer.WriteTimeout <= 0 {
		httpServer.WriteTimeout = 300 * time.Second
	}

	srv.httpServer = httpServer
	return srv
}

func (s *Server) Start() error {
	s.logger.Info("go api starting", "addr", s.cfg.Addr(), "service", s.cfg.AppName, "version", s.cfg.Version)
	err := s.httpServer.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http listen failed: %w", err)
	}
	return nil
}

func (s *Server) IsDraining() bool {
	if s == nil {
		return false
	}
	return s.draining.Load()
}

func positiveBudget(d time.Duration, fallback time.Duration) time.Duration {
	if d <= 0 {
		return fallback
	}
	return d
}

// ShutdownWithBudgets runs independent HTTP and generation drain budgets and closes dependencies strictly LAST.
func (s *Server) ShutdownWithBudgets(httpTimeout time.Duration, genTimeout time.Duration) error {
	if s == nil {
		return nil
	}
	if s.logger != nil {
		s.logger.Info("go api shutting down with separate budgets",
			"http_timeout_ms", positiveBudget(httpTimeout, 10*time.Second).Milliseconds(),
			"generation_timeout_ms", positiveBudget(genTimeout, 15*time.Second).Milliseconds(),
		)
	}

	// Step 1: Mark draining (reject new claims & new generation admissions)
	s.draining.Store(true)
	if s.generationHub != nil {
		s.generationHub.BeginDrain()
	}

	// Step 2: Drain HTTP server on its own budget; exhaustion MUST NOT abort generation drain
	var httpErr error
	if s.httpServer != nil {
		httpCtx, httpCancel := context.WithTimeout(context.Background(), positiveBudget(httpTimeout, 10*time.Second))
		httpErr = s.httpServer.Shutdown(httpCtx)
		httpCancel()
		if httpErr != nil && s.logger != nil {
			s.logger.Warn("http drain budget exceeded or failed, continuing to generation drain", "error", httpErr.Error())
		}
	}

	// Step 3: Drain active generation SSE streams on separate independent budget
	genDrained := true
	if s.generationHub != nil {
		genCtx, genCancel := context.WithTimeout(context.Background(), positiveBudget(genTimeout, 15*time.Second))
		genDrained = s.generationHub.Drain(genCtx)
		genCancel()
	}

	// Step 4: Invalidate owned active leases cleanly BEFORE closing adminStore (regardless of genDrained)
	_ = genDrained
	var leaseErr error
	if s.adminStore != nil && strings.TrimSpace(s.cfg.DrainLeaseNodeID) != "" {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if _, err := s.adminStore.InvalidateActiveLeasesOnDrain(cleanupCtx, s.cfg.DrainLeaseNodeID); err != nil {
			leaseErr = err
			if s.logger != nil {
				s.logger.Warn("drain lease invalidation failed", "error", err.Error())
			}
		}
		cleanupCancel()
	}

	// Step 5: Close DB / Neo4j dependencies strictly LAST
	if s.graphService != nil {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := s.graphService.Close(closeCtx); err != nil && s.logger != nil {
			s.logger.Warn("close neo4j failed", "error", err.Error())
		}
		closeCancel()
	}
	if s.adminStore != nil {
		if err := s.adminStore.Close(); err != nil && s.logger != nil {
			s.logger.Warn("close admin store failed", "error", err.Error())
		}
	}
	if s.closeHook != nil {
		s.closeHook()
	}
	return errors.Join(httpErr, leaseErr)
}

func (s *Server) Shutdown(ctx context.Context) error {
	httpBudget := time.Duration(s.cfg.HTTPDrainTimeoutSeconds) * time.Second
	genBudget := time.Duration(s.cfg.GenerationDrainTimeoutSeconds) * time.Second
	if ctx != nil {
		if dl, ok := ctx.Deadline(); ok {
			rem := time.Until(dl)
			if rem > 0 {
				if httpBudget <= 0 || rem < httpBudget {
					httpBudget = rem
				}
				if genBudget <= 0 || rem < genBudget {
					genBudget = rem
				}
			}
		}
	}
	return s.ShutdownWithBudgets(httpBudget, genBudget)
}
