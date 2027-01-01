package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

type limiterRedisStorage struct {
	client   *redis.Client
	failOpen bool
}

func (s *limiterRedisStorage) Get(key string) ([]byte, error) {
	b, err := s.client.Get(context.Background(), key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		s.signalFailure(err)
		if s.failOpen {
			return nil, nil
		}
		return nil, err
	}
	return b, nil
}

func (s *limiterRedisStorage) Set(key string, val []byte, exp time.Duration) error {
	if err := s.client.Set(context.Background(), key, val, exp).Err(); err != nil {
		s.signalFailure(err)
		if s.failOpen {
			return nil
		}
		return err
	}
	return nil
}

func (s *limiterRedisStorage) Delete(key string) error {
	if err := s.client.Del(context.Background(), key).Err(); err != nil {
		s.signalFailure(err)
		if s.failOpen {
			return nil
		}
		return err
	}
	return nil
}

func (s *limiterRedisStorage) signalFailure(err error) {
	logkit.Logger.WithError(err).Warn("rate limit backend unavailable")
}

func (s *limiterRedisStorage) Reset() error { return nil }

func (s *limiterRedisStorage) Close() error { return nil }

// NewRateLimitGuest limits unauthenticated requests per client IP. The counter
// lives in redis so the limit is shared by every webserver instance.
func NewRateLimitGuest(cfg *config.Config, redisClient *redis.Client) fiber.Handler {
	if !cfg.GetRateLimitEnabled() {
		return func(ctx *fiber.Ctx) error { return ctx.Next() }
	}
	return NewRateLimit(
		cfg.GetRateLimitGuestMax(),
		time.Duration(cfg.GetRateLimitGuestWindowSeconds())*time.Second,
		func(ctx *fiber.Ctx) string { return "ratelimit:guest:" + ctx.IP() },
		&limiterRedisStorage{client: redisClient, failOpen: true},
	)
}

// NewRateLimit builds a limiter over an explicit storage backend so the
// behaviour can be exercised without redis.
func NewRateLimit(max int, expiration time.Duration, keyGenerator func(*fiber.Ctx) string, storage fiber.Storage) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        max,
		Expiration: expiration,
		// The reason the key is copied is because Fiber uses the memory of a request again, and a stored key would then change to the key of another client.
		KeyGenerator: func(ctx *fiber.Ctx) string { return strings.Clone(keyGenerator(ctx)) },
		Storage:      storage,
		LimitReached: func(ctx *fiber.Ctx) error {
			err := errkit.SetCode(errors.New("too many requests"), http.StatusTooManyRequests)
			return errkit.AddFuncName(err, "middleware.NewRateLimit")
		},
	})
}

var loginBackendFailures atomic.Uint64

// LoginBackendFailures returns the number of logins denied due to backend errors since startup.
func LoginBackendFailures() uint64 {
	return loginBackendFailures.Load()
}

func denyUnavailableLogin() error {
	count := loginBackendFailures.Add(1)
	logkit.Logger.WithField("fields", logrus.Fields{"count": count}).Warn("login backend unavailable; denying login")
	return errkit.SetCode(errors.New("login temporarily unavailable"), http.StatusServiceUnavailable)
}

// NewRateLimitLogin throttles login attempts per (client IP, username) so
// password spraying from one host and brute force against one account are both
// covered. The body is read, not consumed — Fiber caches it for the handler.
func NewRateLimitLogin(cfg *config.Config, redisClient *redis.Client) fiber.Handler {
	if !cfg.GetRateLimitEnabled() {
		return func(ctx *fiber.Ctx) error {
			if redisClient != nil {
				_, err := redisClient.Get(ctx.UserContext(), "ratelimit:login:health").Result()
				if err != nil && !errors.Is(err, redis.Nil) {
					return errkit.AddFuncName(denyUnavailableLogin(), "middleware.NewRateLimitLogin")
				}
			}
			return ctx.Next()
		}
	}
	if redisClient != nil {
		return newLoginRedisRateLimit(cfg, redisClient)
	}
	return NewRateLimit(
		cfg.GetRateLimitLoginMax(),
		time.Duration(cfg.GetRateLimitLoginWindowSeconds())*time.Second,
		func(ctx *fiber.Ctx) string {
			username := ""
			var body struct {
				Username string `json:"username"`
			}
			if err := json.Unmarshal(ctx.Body(), &body); err == nil {
				username = strings.ToLower(strings.TrimSpace(body.Username))
			}
			return "ratelimit:login:" + ctx.IP() + ":" + username
		},
		nil,
	)
}

func newLoginRedisRateLimit(cfg *config.Config, redisClient *redis.Client) fiber.Handler {
	max := cfg.GetRateLimitLoginMax()
	window := time.Duration(cfg.GetRateLimitLoginWindowSeconds()) * time.Second
	return func(ctx *fiber.Ctx) error {
		username := ""
		var body struct {
			Username string `json:"username"`
		}
		if err := json.Unmarshal(ctx.Body(), &body); err == nil {
			username = strings.ToLower(strings.TrimSpace(body.Username))
		}
		if window <= 0 {
			return errkit.AddFuncName(errkit.SetCode(errors.New("invalid login window"), http.StatusServiceUnavailable), "middleware.newLoginRedisRateLimit")
		}
		// The reason the key includes the window is because failed expiry must never block a later window.
		key := fmt.Sprintf("ratelimit:login:%d:%s:%s", time.Now().UnixNano()/int64(window), ctx.IP(), username)
		count, err := redisClient.Incr(ctx.UserContext(), key).Result()
		if err != nil {
			return errkit.AddFuncName(denyUnavailableLogin(), "middleware.newLoginRedisRateLimit")
		}
		if err := redisClient.Expire(ctx.UserContext(), key, window).Err(); err != nil {
			return errkit.AddFuncName(denyUnavailableLogin(), "middleware.newLoginRedisRateLimit")
		}
		if count > int64(max) {
			left := int64(window) - time.Now().UnixNano()%int64(window)
			ctx.Set(fiber.HeaderRetryAfter, strconv.FormatInt(left/int64(time.Second)+1, 10))
			return errkit.AddFuncName(errkit.SetCode(fmt.Errorf("too many requests"), http.StatusTooManyRequests), "middleware.newLoginRedisRateLimit")
		}
		return ctx.Next()
	}
}
