package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"codily/internal/api"
	"codily/internal/auth"
	"codily/internal/config"
	"codily/internal/db"
	"codily/internal/metrics"
	"codily/internal/queue"
	"codily/internal/service"
	"codily/internal/storage"

	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		slog.Info(".env file not found, using system environment")
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		log.Error("load config", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Connect to Postgres.
	pool, err := db.Connect(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		log.Error("connect to postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("connected to postgres")

	// Run migrations.
	if err := runMigrations(cfg.DatabaseURL); err != nil {
		log.Error("run migrations", "err", err)
		os.Exit(1)
	}
	log.Info("migrations applied")

	// Connect to Redis.
	redisClient := queue.NewRedisClient(cfg.RedisAddr, cfg.RedisPassword)
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Error("connect to redis", "err", err)
		os.Exit(1)
	}
	defer redisClient.Close()
	log.Info("connected to redis")

	q := queue.New(redisClient, cfg.QueueName, cfg.DelayedQueueName, cfg.DeadLetterQueue)
	store := storage.NewJobStore(pool)
	orgStore := storage.NewOrgStore(pool)
	m := metrics.NewCounters(redisClient)
	svc := service.NewJobService(store, q, m, cfg.MaxRetries, log)
	authn, err := auth.NewManager(auth.Config{
		Enabled:            cfg.AuthEnabled,
		SessionSecret:      cfg.AuthSessionSecret,
		CookieName:         cfg.AuthCookieName,
		PublicURL:          cfg.AuthPublicURL,
		FrontendURL:        cfg.AuthFrontendURL,
		AllowedUsers:       cfg.AuthAllowedUsers,
		GitHubClientID:     cfg.GitHubClientID,
		GitHubClientSecret: cfg.GitHubClientSecret,
		GCPClientID:        cfg.GCPClientID,
		GCPClientSecret:    cfg.GCPClientSecret,
	}, orgStore)
	if err != nil {
		log.Error("configure auth", "err", err)
		os.Exit(1)
	}

	handler := api.NewHandler(svc, m, q.Depth, log)
	orgHandler := api.NewOrgHandler(orgStore, authn)
	router := api.NewRouter(handler, orgHandler, log, authn)

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%s", cfg.APIPort),
		Handler: corsMiddleware(router),
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Info("API server starting", "port", cfg.APIPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		log.Error("server failed to start", "err", err)
		os.Exit(1)
	case <-ctx.Done():
	}
	log.Info("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown failed", "err", err)
	}
	log.Info("API server stopped")
}

func runMigrations(databaseURL string) error {
	// MIGRATIONS_PATH lets the same binary work locally (./migrations)
	// and in Docker (/app/migrations set via Dockerfile or compose).
	path := os.Getenv("MIGRATIONS_PATH")
	if path == "" {
		path = "migrations"
	}
	m, err := migrate.New("file://"+path, databaseURL)
	if err != nil {
		return fmt.Errorf("create migrator: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("migrate up: %w", err)
	}
	return nil
}
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Change this to your frontend URL in production
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5173")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
