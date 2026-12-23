// Package redis provides Redis caching, rate limiting, and token revocation storage.
package redis

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/security"
	"github.com/redis/go-redis/v9"
)

// ErrLockNotAcquired is returned when a distributed Redis lock is already held.
var ErrLockNotAcquired = errors.New("distributed lock not acquired")

var unlockScript = redis.NewScript(`
if redis.call("get", KEYS[1]) == ARGV[1] then
	return redis.call("del", KEYS[1])
end
return 0
`)

var rateLimitScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
	redis.call("EXPIRE", KEYS[1], ARGV[1])
end
return current
`)

// Client wraps go-redis with enterprise primitives: rate limiting, distributed locks,
// refresh-token session management, and JSON response caching.
type Client struct {
	rdb *redis.Client
}

// NewClient initializes and pings the Redis connection with brief startup retries.
func NewClient(ctx context.Context, cfg config.RedisConfig) (*Client, error) {
	opts := &redis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	}
	if cfg.TLS {
		opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}

	var lastErr error
	for attempt := 0; attempt < 10; attempt++ {
		rdb := redis.NewClient(opts)
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := rdb.Ping(pingCtx).Err()
		cancel()
		if err == nil {
			return &Client{rdb: rdb}, nil
		}
		_ = rdb.Close()
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}

	return nil, fmt.Errorf("ping redis after retries: %w", lastErr)
}

// Close closes the underlying Redis client connection pool.
func (c *Client) Close() error {
	return c.rdb.Close()
}

// Ping verifies Redis connectivity for readiness probes.
func (c *Client) Ping(ctx context.Context) error {
	return c.rdb.Ping(ctx).Err()
}

// AllowRate checks and increments a fixed-window counter for key within windowSeconds.
// Returns (allowed, remaining, err).
func (c *Client) AllowRate(ctx context.Context, key string, limit int, window time.Duration) (bool, int, error) {
	windowSec := max(int(window.Seconds()), 1)
	res, err := rateLimitScript.Run(ctx, c.rdb, []string{key}, windowSec).Int()
	if err != nil {
		return false, 0, fmt.Errorf("rate limit script: %w", err)
	}
	remaining := max(limit-res, 0)
	return res <= limit, remaining, nil
}

// AcquireLock attempts to acquire a distributed lock using SET NX PX.
func (c *Client) AcquireLock(ctx context.Context, key, token string, ttl time.Duration) error {
	ok, err := c.rdb.SetNX(ctx, "lock:"+key, token, ttl).Result()
	if err != nil {
		return fmt.Errorf("acquire lock: %w", err)
	}
	if !ok {
		return ErrLockNotAcquired
	}
	return nil
}

// ReleaseLock safely releases a distributed lock only if the caller owns token.
func (c *Client) ReleaseLock(ctx context.Context, key, token string) error {
	_, err := unlockScript.Run(ctx, c.rdb, []string{"lock:" + key}, token).Result()
	return err
}

// StoreRefreshToken stores a SHA-256 hashed refresh token ID mapped to a user ID.
func (c *Client) StoreRefreshToken(ctx context.Context, rawToken, userID string, ttl time.Duration) error {
	return c.rdb.Set(ctx, "refresh:"+security.HashToken(rawToken), userID, ttl).Err()
}

// ValidateAndRotateRefreshToken atomically verifies and deletes an existing hashed refresh token.
func (c *Client) ValidateAndRotateRefreshToken(ctx context.Context, rawToken string) (string, error) {
	userID, err := c.rdb.GetDel(ctx, "refresh:"+security.HashToken(rawToken)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("getdel refresh token: %w", err)
	}
	return userID, nil
}

// RevokeRefreshToken deletes a hashed refresh token from Redis.
func (c *Client) RevokeRefreshToken(ctx context.Context, rawToken string) error {
	return c.rdb.Del(ctx, "refresh:"+security.HashToken(rawToken)).Err()
}

// RevokeAccessTokenJTI places an access token JTI on the short-lived revocation blocklist.
func (c *Client) RevokeAccessTokenJTI(ctx context.Context, jti string, ttl time.Duration) error {
	if jti == "" || ttl <= 0 {
		return nil
	}
	return c.rdb.Set(ctx, "revoked_jti:"+jti, "1", ttl).Err()
}

// IsAccessTokenRevoked checks whether an access token JTI has been revoked.
func (c *Client) IsAccessTokenRevoked(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	n, err := c.rdb.Exists(ctx, "revoked_jti:"+jti).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// IsLoginLocked checks whether an email has exceeded max failed login attempts.
func (c *Client) IsLoginLocked(ctx context.Context, email string, maxAttempts int) (bool, error) {
	val, err := c.rdb.Get(ctx, "login_fail:"+security.HashToken(email)).Int()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return val >= maxAttempts, nil
}

// RecordFailedLogin increments the failed login counter for an email with a cooldown TTL.
func (c *Client) RecordFailedLogin(ctx context.Context, email string, window time.Duration) error {
	key := "login_fail:" + security.HashToken(email)
	_, err := rateLimitScript.Run(ctx, c.rdb, []string{key}, max(int(window.Seconds()), 60)).Result()
	return err
}

// ClearFailedLogins resets the failed login counter on successful authentication.
func (c *Client) ClearFailedLogins(ctx context.Context, email string) error {
	return c.rdb.Del(ctx, "login_fail:"+security.HashToken(email)).Err()
}

// SetJSON caches a JSON-serializable value with TTL.
func (c *Client) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, "cache:"+key, b, ttl).Err()
}

// GetJSON retrieves a cached JSON value into dst. Returns (true, nil) on cache hit.
func (c *Client) GetJSON(ctx context.Context, key string, dst any) (bool, error) {
	b, err := c.rdb.Get(ctx, "cache:"+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return false, err
	}
	return true, nil
}

// DeleteCache invalidates a cached key.
func (c *Client) DeleteCache(ctx context.Context, key string) error {
	return c.rdb.Del(ctx, "cache:"+key).Err()
}

// Publish broadcasts a real-time event payload to a Redis Pub/Sub channel.
func (c *Client) Publish(ctx context.Context, channel string, payload any) error {
	return c.rdb.Publish(ctx, channel, payload).Err()
}

// Subscribe opens a Redis Pub/Sub subscription for SSE streaming.
func (c *Client) Subscribe(ctx context.Context, channel string) *redis.PubSub {
	return c.rdb.Subscribe(ctx, channel)
}

// ClaimIdempotencyKey atomically claims a webhook/operation key with TTL.
// Returns true if claimed (first time seen), false if already processed (duplicate/replay).
func (c *Client) ClaimIdempotencyKey(ctx context.Context, scope, id string, ttl time.Duration) (bool, error) {
	if id == "" {
		return true, nil
	}
	return c.rdb.SetNX(ctx, "idem:"+scope+":"+security.HashToken(id), "1", ttl).Result()
}
