package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv          string
	AppPort         string
	BaseURL         string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	Database        DatabaseConfig
	JWT             JWTConfig
	Redis           RedisConfig
	Worker          WorkerConfig
	RateLimit       RateLimitConfig
}

type JWTConfig struct {
	Secret string
	Expiry time.Duration
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
	CacheTTL time.Duration
}

type WorkerConfig struct {
	Count     int
	QueueSize int
}

type RateLimitConfig struct {
	Requests int
	Window   time.Duration
}

type DatabaseConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

// DSN builds a PostgreSQL connection URL, safely escaping credentials.
func (d DatabaseConfig) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(d.User, d.Password),
		Host:   fmt.Sprintf("%s:%s", d.Host, d.Port),
		Path:   d.Name,
	}
	query := u.Query()
	query.Set("sslmode", d.SSLMode)
	u.RawQuery = query.Encode()

	return u.String()
}

// Load reads configuration from environment variables (and an optional .env file).
func Load() (*Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load .env file: %w", err)
	}

	readTimeout, err := getDurationEnv("READ_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}

	writeTimeout, err := getDurationEnv("WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}

	idleTimeout, err := getDurationEnv("IDLE_TIMEOUT", 60*time.Second)
	if err != nil {
		return nil, err
	}

	shutdownTimeout, err := getDurationEnv("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}

	dbCfg, err := loadDatabaseConfig()
	if err != nil {
		return nil, err
	}

	jwtCfg, err := loadJWTConfig()
	if err != nil {
		return nil, err
	}

	redisCfg, err := loadRedisConfig()
	if err != nil {
		return nil, err
	}

	workerCfg, err := loadWorkerConfig()
	if err != nil {
		return nil, err
	}

	rateLimitCfg, err := loadRateLimitConfig()
	if err != nil {
		return nil, err
	}

	appPort := getEnv("APP_PORT", "8080")
	baseURL := strings.TrimRight(getEnv("BASE_URL", "http://localhost:"+appPort), "/")

	cfg := &Config{
		AppEnv:          getEnv("APP_ENV", "development"),
		AppPort:         appPort,
		BaseURL:         baseURL,
		ReadTimeout:     readTimeout,
		WriteTimeout:    writeTimeout,
		IdleTimeout:     idleTimeout,
		ShutdownTimeout: shutdownTimeout,
		Database:        dbCfg,
		JWT:             jwtCfg,
		Redis:           redisCfg,
		Worker:          workerCfg,
		RateLimit:       rateLimitCfg,
	}

	if cfg.AppPort == "" {
		return nil, errors.New("APP_PORT cannot be empty")
	}

	return cfg, nil
}

func loadDatabaseConfig() (DatabaseConfig, error) {
	maxConns, err := getInt32Env("DB_MAX_CONNS", 10)
	if err != nil {
		return DatabaseConfig{}, err
	}

	minConns, err := getInt32Env("DB_MIN_CONNS", 2)
	if err != nil {
		return DatabaseConfig{}, err
	}

	maxConnLifetime, err := getDurationEnv("DB_MAX_CONN_LIFETIME", 30*time.Minute)
	if err != nil {
		return DatabaseConfig{}, err
	}

	maxConnIdleTime, err := getDurationEnv("DB_MAX_CONN_IDLE_TIME", 5*time.Minute)
	if err != nil {
		return DatabaseConfig{}, err
	}

	dbCfg := DatabaseConfig{
		Host:            getEnv("DB_HOST", "localhost"),
		Port:            getEnv("DB_PORT", "5432"),
		User:            getEnv("DB_USER", ""),
		Password:        os.Getenv("DB_PASSWORD"),
		Name:            getEnv("DB_NAME", ""),
		SSLMode:         getEnv("DB_SSLMODE", "disable"),
		MaxConns:        maxConns,
		MinConns:        minConns,
		MaxConnLifetime: maxConnLifetime,
		MaxConnIdleTime: maxConnIdleTime,
	}

	if dbCfg.User == "" {
		return DatabaseConfig{}, errors.New("DB_USER is required")
	}
	if dbCfg.Name == "" {
		return DatabaseConfig{}, errors.New("DB_NAME is required")
	}
	if dbCfg.MinConns < 0 || dbCfg.MaxConns <= 0 || dbCfg.MinConns > dbCfg.MaxConns {
		return DatabaseConfig{}, fmt.Errorf("invalid pool size: min=%d max=%d", dbCfg.MinConns, dbCfg.MaxConns)
	}

	return dbCfg, nil
}

const minJWTSecretLength = 32

func loadJWTConfig() (JWTConfig, error) {
	secret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(secret) < minJWTSecretLength {
		return JWTConfig{}, fmt.Errorf("JWT_SECRET must be at least %d characters", minJWTSecretLength)
	}

	expiry, err := getDurationEnv("JWT_EXPIRY", 24*time.Hour)
	if err != nil {
		return JWTConfig{}, err
	}

	return JWTConfig{
		Secret: secret,
		Expiry: expiry,
	}, nil
}

func loadRedisConfig() (RedisConfig, error) {
	dbNum, err := getInt32Env("REDIS_DB", 0)
	if err != nil {
		return RedisConfig{}, err
	}
	if dbNum < 0 {
		return RedisConfig{}, fmt.Errorf("REDIS_DB must be non-negative, got %d", dbNum)
	}

	cacheTTL, err := getDurationEnv("REDIS_CACHE_TTL", time.Hour)
	if err != nil {
		return RedisConfig{}, err
	}

	return RedisConfig{
		Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       int(dbNum),
		CacheTTL: cacheTTL,
	}, nil
}

func loadWorkerConfig() (WorkerConfig, error) {
	count, err := getInt32Env("WORKER_COUNT", 4)
	if err != nil {
		return WorkerConfig{}, err
	}
	if count <= 0 {
		return WorkerConfig{}, fmt.Errorf("WORKER_COUNT must be positive, got %d", count)
	}

	queueSize, err := getInt32Env("WORKER_QUEUE_SIZE", 1024)
	if err != nil {
		return WorkerConfig{}, err
	}
	if queueSize <= 0 {
		return WorkerConfig{}, fmt.Errorf("WORKER_QUEUE_SIZE must be positive, got %d", queueSize)
	}

	return WorkerConfig{
		Count:     int(count),
		QueueSize: int(queueSize),
	}, nil
}

func loadRateLimitConfig() (RateLimitConfig, error) {
	requests, err := getInt32Env("RATE_LIMIT_REQUESTS", 100)
	if err != nil {
		return RateLimitConfig{}, err
	}
	if requests <= 0 {
		return RateLimitConfig{}, fmt.Errorf("RATE_LIMIT_REQUESTS must be positive, got %d", requests)
	}

	window, err := getDurationEnv("RATE_LIMIT_WINDOW", time.Minute)
	if err != nil {
		return RateLimitConfig{}, err
	}

	return RateLimitConfig{
		Requests: int(requests),
		Window:   window,
	}, nil
}

func getEnv(key, defaultValue string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return defaultValue
	}
	return value
}

func getInt32Env(key string, defaultValue int32) (int32, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultValue, nil
	}

	val, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid integer for %s (%q): %w", key, raw, err)
	}

	return int32(val), nil
}

func getDurationEnv(key string, defaultValue time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultValue, nil
	}

	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %s (%q): %w", key, raw, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %s", key, d)
	}

	return d, nil
}
