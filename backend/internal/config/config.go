package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	APIPort            string
	DatabaseURL        string
	DBMaxConns         int32
	RedisAddr          string
	RedisPassword      string
	WorkerConcurrency  int
	MaxRetries         int
	QueueName          string
	DelayedQueueName   string
	DeadLetterQueue    string
	LogLevel           string
	PollTimeout        time.Duration
	JobTimeout         time.Duration
	HeartbeatInterval  time.Duration
	WorkerStaleAfter   time.Duration
	SchedulePollEvery  time.Duration
	WebhookTimeout     time.Duration
	RetryBaseDelay     time.Duration
	RetryMaxDelay      time.Duration
	ShutdownTimeout    time.Duration
	AuthEnabled        bool
	AuthSessionSecret  string
	AuthCookieName     string
	AuthPublicURL      string
	AuthFrontendURL    string
	AuthAllowedUsers   string
	GitHubClientID     string
	GitHubClientSecret string
	GCPClientID        string
	GCPClientSecret    string
}

func Load() (*Config, error) {
	cfg := &Config{
		APIPort:           getEnv("API_PORT", "55221"),
		DatabaseURL:       getEnv("DATABASE_URL", "postgres://codily:codily@localhost:5432/codily?sslmode=disable"),
		RedisAddr:         getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:     getEnv("REDIS_PASSWORD", ""),
		QueueName:         getEnv("QUEUE_NAME", "codily:jobs"),
		DelayedQueueName:  getEnv("DELAYED_QUEUE_NAME", "codily:delayed"),
		DeadLetterQueue:   getEnv("DEAD_LETTER_QUEUE", "codily:dead"),
		LogLevel:          getEnv("LOG_LEVEL", "info"),
		AuthSessionSecret: getEnv("AUTH_SESSION_SECRET", ""),
		AuthCookieName:    getEnv("AUTH_COOKIE_NAME", "codily_session"),
		AuthPublicURL:     getEnv("AUTH_PUBLIC_URL", "http://localhost:55221"),
		AuthFrontendURL:   getEnv("AUTH_FRONTEND_URL", "http://localhost:3001"),
		AuthAllowedUsers:  getEnv("AUTH_ALLOWED_USERS", ""),
		GitHubClientID:    getEnv("GITHUB_OAUTH_CLIENT_ID", ""),
		GitHubClientSecret: getEnv("GITHUB_OAUTH_CLIENT_SECRET", ""),
		GCPClientID:       getEnv("GCP_OAUTH_CLIENT_ID", ""),
		GCPClientSecret:   getEnv("GCP_OAUTH_CLIENT_SECRET", ""),
	}

	var err error

	cfg.WorkerConcurrency, err = getEnvInt("WORKER_CONCURRENCY", 5)
	if err != nil {
		return nil, fmt.Errorf("invalid WORKER_CONCURRENCY: %w", err)
	}

	dbMaxConns, err := getEnvInt("DB_MAX_CONNS", 0) // 0 = derive from concurrency
	if err != nil {
		return nil, fmt.Errorf("invalid DB_MAX_CONNS: %w", err)
	}
	if dbMaxConns > 0 {
		cfg.DBMaxConns = int32(dbMaxConns)
	} else {
		cfg.DBMaxConns = int32(cfg.WorkerConcurrency) + 4
	}

	cfg.MaxRetries, err = getEnvInt("MAX_RETRIES", 3)
	if err != nil {
		return nil, fmt.Errorf("invalid MAX_RETRIES: %w", err)
	}

	jobTimeoutSec, err := getEnvInt("JOB_TIMEOUT_SEC", 30)
	if err != nil {
		return nil, fmt.Errorf("invalid JOB_TIMEOUT_SEC: %w", err)
	}
	cfg.JobTimeout = time.Duration(jobTimeoutSec) * time.Second

	pollTimeoutSec, err := getEnvInt("POLL_TIMEOUT_SEC", 5)
	if err != nil {
		return nil, fmt.Errorf("invalid POLL_TIMEOUT_SEC: %w", err)
	}
	cfg.PollTimeout = time.Duration(pollTimeoutSec) * time.Second

	heartbeatIntervalSec, err := getEnvInt("WORKER_HEARTBEAT_INTERVAL_SEC", 5)
	if err != nil {
		return nil, fmt.Errorf("invalid WORKER_HEARTBEAT_INTERVAL_SEC: %w", err)
	}
	cfg.HeartbeatInterval = time.Duration(heartbeatIntervalSec) * time.Second

	workerStaleAfterSec, err := getEnvInt("WORKER_STALE_AFTER_SEC", 20)
	if err != nil {
		return nil, fmt.Errorf("invalid WORKER_STALE_AFTER_SEC: %w", err)
	}
	cfg.WorkerStaleAfter = time.Duration(workerStaleAfterSec) * time.Second

	schedulePollSec, err := getEnvInt("SCHEDULE_POLL_SEC", 2)
	if err != nil {
		return nil, fmt.Errorf("invalid SCHEDULE_POLL_SEC: %w", err)
	}
	cfg.SchedulePollEvery = time.Duration(schedulePollSec) * time.Second

	webhookTimeoutSec, err := getEnvInt("WEBHOOK_TIMEOUT_SEC", 5)
	if err != nil {
		return nil, fmt.Errorf("invalid WEBHOOK_TIMEOUT_SEC: %w", err)
	}
	cfg.WebhookTimeout = time.Duration(webhookTimeoutSec) * time.Second

	retryBaseDelaySec, err := getEnvInt("RETRY_BASE_DELAY_SEC", 2)
	if err != nil {
		return nil, fmt.Errorf("invalid RETRY_BASE_DELAY_SEC: %w", err)
	}
	cfg.RetryBaseDelay = time.Duration(retryBaseDelaySec) * time.Second

	retryMaxDelaySec, err := getEnvInt("RETRY_MAX_DELAY_SEC", 60)
	if err != nil {
		return nil, fmt.Errorf("invalid RETRY_MAX_DELAY_SEC: %w", err)
	}
	cfg.RetryMaxDelay = time.Duration(retryMaxDelaySec) * time.Second

	shutdownTimeoutSec, err := getEnvInt("SHUTDOWN_TIMEOUT_SEC", 30)
	if err != nil {
		return nil, fmt.Errorf("invalid SHUTDOWN_TIMEOUT_SEC: %w", err)
	}
	cfg.ShutdownTimeout = time.Duration(shutdownTimeoutSec) * time.Second

	cfg.AuthEnabled, err = getEnvBool("AUTH_ENABLED", false)
	if err != nil {
		return nil, fmt.Errorf("invalid AUTH_ENABLED: %w", err)
	}
	if cfg.AuthEnabled {
		if cfg.AuthSessionSecret == "" {
			return nil, fmt.Errorf("AUTH_SESSION_SECRET is required when AUTH_ENABLED=true")
		}
	}

	return cfg, nil
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal, nil
	}
	return strconv.Atoi(v)
}

func getEnvBool(key string, defaultVal bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal, nil
	}
	return strconv.ParseBool(v)
}
