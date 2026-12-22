package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"golink/internal/cache"
	"golink/internal/config"
	"golink/internal/database"
	"golink/internal/handler"
	"golink/internal/middleware"
	"golink/internal/repository/postgres"
	"golink/internal/service"
	"golink/internal/worker"
	"golink/pkg/security"
	"golink/pkg/shortcode"

	"github.com/gin-gonic/gin"
)

const (
	migrationsDir   = "migrations"
	shortCodeLength = 7
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPostgresPool(ctx, cfg.Database)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := database.RunMigrations(ctx, pool, migrationsDir); err != nil {
		logger.Error("failed to run database migrations", "error", err)
		os.Exit(1)
	}
	logger.Info("database connected and migrations applied")

	jwtManager, err := security.NewJWTManager(cfg.JWT.Secret, cfg.JWT.Expiry)
	if err != nil {
		logger.Error("failed to initialize jwt manager", "error", err)
		os.Exit(1)
	}
	passwordHasher := security.NewBcryptHasher()

	codeGen, err := shortcode.NewBase62Generator(shortCodeLength)
	if err != nil {
		logger.Error("failed to initialize short code generator", "error", err)
		os.Exit(1)
	}

	userRepo := postgres.NewUserRepository(pool)
	urlRepo := postgres.NewURLRepository(pool)
	clickRepo := postgres.NewClickRepository(pool)

	redisClient := cache.NewRedisClient(ctx, cfg.Redis, logger)
	defer func() {
		if err := redisClient.Close(); err != nil {
			logger.Warn("failed to close redis client", "error", err)
		}
	}()
	urlCache := cache.NewRedisURLCache(redisClient, cfg.Redis.CacheTTL, logger)

	analyticsWorker := worker.NewAnalyticsWorker(clickRepo, logger, cfg.Worker.Count, cfg.Worker.QueueSize)
	analyticsWorker.Start()

	authService := service.NewAuthService(userRepo, passwordHasher, jwtManager)
	urlService := service.NewURLService(urlRepo, codeGen, urlCache)
	analyticsService := service.NewAnalyticsService(urlRepo, clickRepo)

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	rateLimiter := middleware.NewRateLimiter(ctx, cfg.RateLimit.Requests, cfg.RateLimit.Window)

	router := gin.New()
	router.Use(
		middleware.RequestID(),
		middleware.Logger(logger),
		middleware.ErrorHandler(logger),
		middleware.RateLimit(rateLimiter),
	)

	healthHandler := handler.NewHealthHandler(cfg.AppEnv, pool, urlCache)
	authHandler := handler.NewAuthHandler(authService, logger)
	urlHandler := handler.NewURLHandler(urlService, analyticsWorker, cfg.BaseURL, logger)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsService, cfg.BaseURL, logger)

	router.GET("/health", healthHandler.Check)

	auth := router.Group("/api/auth")
	{
		auth.POST("/register", authHandler.Register)
		auth.POST("/login", authHandler.Login)
	}

	urls := router.Group("/api/urls", middleware.Auth(jwtManager))
	{
		urls.POST("", urlHandler.Create)
		urls.GET("", urlHandler.List)
		urls.GET("/top", analyticsHandler.GetTopURLs)
		urls.GET("/:id", urlHandler.GetByID)
		urls.PATCH("/:id", urlHandler.Update)
		urls.DELETE("/:id", urlHandler.Delete)
		urls.GET("/:id/stats", analyticsHandler.GetStats)
		urls.GET("/:id/clicks", analyticsHandler.GetClicks)
	}

	router.GET("/:code", urlHandler.Redirect)

	server := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      router,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", "port", cfg.AppPort, "env", cfg.AppEnv)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		logger.Error("server failed to start", "error", err)
		stopCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		_ = analyticsWorker.Stop(stopCtx)
		cancel()
		os.Exit(1)
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("server forced to shutdown", "error", err)
	}

	// Drain queued click events using the remaining shutdown budget.
	if err := analyticsWorker.Stop(shutdownCtx); err != nil {
		logger.Warn("analytics workers stopped before draining all events", "error", err)
	}
	stats := analyticsWorker.Stats()
	logger.Info("server and analytics workers stopped",
		"clicks_processed", stats.Processed,
		"clicks_failed", stats.Failed,
		"clicks_dropped", stats.Dropped,
	)
}
