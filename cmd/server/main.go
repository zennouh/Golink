package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"golink/internal/config"
	"golink/internal/database"
	"golink/internal/handler"
	"golink/internal/middleware"
	"golink/internal/repository/postgres"
	"golink/internal/service"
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
	authService := service.NewAuthService(userRepo, passwordHasher, jwtManager)

	urlRepo := postgres.NewURLRepository(pool)
	urlService := service.NewURLService(urlRepo, codeGen)

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())

	healthHandler := handler.NewHealthHandler(cfg.AppEnv, pool)
	authHandler := handler.NewAuthHandler(authService, logger)
	urlHandler := handler.NewURLHandler(urlService, cfg.BaseURL, logger)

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
		urls.GET("/:id", urlHandler.GetByID)
		urls.PATCH("/:id", urlHandler.Update)
		urls.DELETE("/:id", urlHandler.Delete)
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
		os.Exit(1)
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("server forced to shutdown", "error", err)
		os.Exit(1)
	}

	logger.Info("server stopped gracefully")
}
