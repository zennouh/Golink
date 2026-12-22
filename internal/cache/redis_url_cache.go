package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"golink/internal/config"
	"golink/internal/domain/entity"

	"github.com/redis/go-redis/v9"
)

const (
	keyPrefix    = "url:"
	pingTimeout  = 2 * time.Second
	cacheTimeout = 1 * time.Second
)

type cachedURL struct {
	ID          string     `json:"id"`
	OriginalURL string     `json:"original_url"`
	ShortCode   string     `json:"short_code"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// NewRedisClient creates a Redis client and logs a warning if Redis is unreachable at startup.
func NewRedisClient(ctx context.Context, cfg config.RedisConfig, logger *slog.Logger) *redis.Client {
	client := redis.NewClient(&redis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  pingTimeout,
		ReadTimeout:  cacheTimeout,
		WriteTimeout: cacheTimeout,
	})

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	if err := client.Ping(pingCtx).Err(); err != nil {
		logger.Warn("redis unavailable at startup, running without cache until it reconnects", "addr", cfg.Addr, "error", err)
	} else {
		logger.Info("redis connected", "addr", cfg.Addr)
	}

	return client
}

type RedisURLCache struct {
	client *redis.Client
	ttl    time.Duration
	logger *slog.Logger
}

func NewRedisURLCache(client *redis.Client, ttl time.Duration, logger *slog.Logger) *RedisURLCache {
	return &RedisURLCache{
		client: client,
		ttl:    ttl,
		logger: logger,
	}
}

func (c *RedisURLCache) Get(ctx context.Context, code string) (*entity.URL, bool) {
	opCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()

	raw, err := c.client.Get(opCtx, cacheKey(code)).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			c.logger.Warn("redis get failed, falling back to database", "short_code", code, "error", err)
		}
		return nil, false
	}

	var payload cachedURL
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		c.logger.Warn("invalid cached url payload, ignoring entry", "short_code", code, "error", err)
		return nil, false
	}

	return &entity.URL{
		ID:          payload.ID,
		OriginalURL: payload.OriginalURL,
		ShortCode:   payload.ShortCode,
		ExpiresAt:   payload.ExpiresAt,
	}, true
}

func (c *RedisURLCache) Set(ctx context.Context, u *entity.URL) {
	ttl := c.effectiveTTL(u.ExpiresAt)
	if ttl <= 0 {
		return
	}

	payload, err := json.Marshal(cachedURL{
		ID:          u.ID,
		OriginalURL: u.OriginalURL,
		ShortCode:   u.ShortCode,
		ExpiresAt:   u.ExpiresAt,
	})
	if err != nil {
		c.logger.Warn("failed to marshal url for cache", "short_code", u.ShortCode, "error", err)
		return
	}

	opCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()

	if err := c.client.Set(opCtx, cacheKey(u.ShortCode), payload, ttl).Err(); err != nil {
		c.logger.Warn("redis set failed", "short_code", u.ShortCode, "error", err)
	}
}

func (c *RedisURLCache) Delete(ctx context.Context, codes ...string) {
	if len(codes) == 0 {
		return
	}

	keys := make([]string, 0, len(codes))
	for _, code := range codes {
		if code != "" {
			keys = append(keys, cacheKey(code))
		}
	}
	if len(keys) == 0 {
		return
	}

	opCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()

	if err := c.client.Del(opCtx, keys...).Err(); err != nil {
		c.logger.Warn("redis delete failed", "keys", keys, "error", err)
	}
}

func (c *RedisURLCache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

func (c *RedisURLCache) effectiveTTL(expiresAt *time.Time) time.Duration {
	if expiresAt == nil {
		return c.ttl
	}

	remaining := time.Until(*expiresAt)
	if remaining <= 0 {
		return 0
	}
	if remaining < c.ttl {
		return remaining
	}
	return c.ttl
}

func cacheKey(code string) string {
	return keyPrefix + code
}
