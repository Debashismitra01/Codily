package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"codily/internal/config"
	"codily/internal/db"
	"codily/internal/metrics"
	"codily/internal/processor"
	"codily/internal/queue"
	"codily/internal/retry"
	"codily/internal/storage"
	"codily/internal/worker"
)

func main() {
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
	registry := processor.DefaultRegistry()

	retryPolicy := &retry.Policy{
		MaxRetries: cfg.MaxRetries,
		BaseDelay:  cfg.RetryBaseDelay,
		MaxDelay:   cfg.RetryMaxDelay,
	}

	w := worker.New(store, q, registry, worker.Config{
		Concurrency:       cfg.WorkerConcurrency,
		PollTimeout:       cfg.PollTimeout,
		JobTimeout:        cfg.JobTimeout,
		HeartbeatInterval: cfg.HeartbeatInterval,
		WorkerStaleAfter:  cfg.WorkerStaleAfter,
		SchedulePollEvery: cfg.SchedulePollEvery,
		WebhookTimeout:    cfg.WebhookTimeout,
		RetryPolicy:       retryPolicy,
		Metrics:           metrics.NewCounters(redisClient),
	}, log)

	log.Info("starting worker", "concurrency", cfg.WorkerConcurrency)
	w.Run(ctx)
	log.Info("worker exited cleanly")
}
