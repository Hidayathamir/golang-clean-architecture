package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/http/middleware"
	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/http/response"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
)

// TestRateLimitTellsTheClientToWait uses the real error handler, because it writes what the client reads.
func TestRateLimitTellsTheClientToWait(t *testing.T) {
	cfg := config.NewConfig()
	cfg.SetRateLimitEnabled(true)
	cfg.SetRateLimitLoginMax(1)
	cfg.SetRateLimitLoginWindowSeconds(60)
	for name, limit := range map[string]fiber.Handler{
		"general": middleware.NewRateLimit(1, time.Minute, func(*fiber.Ctx) string { return "k" }, newMemoryStorage()),
		"login":   middleware.NewRateLimitLogin(cfg, nil),
	} {
		t.Run(name, func(t *testing.T) {
			app := fiber.New(fiber.Config{ErrorHandler: response.NewErrorHandler(cfg)})
			app.Post("/", limit, func(ctx *fiber.Ctx) error { return ctx.SendString("ok") })
			for _, code := range []int{http.StatusOK, http.StatusTooManyRequests} {
				res, err := app.Test(httptest.NewRequest(http.MethodPost, "/", nil))
				require.NoError(t, err)
				body, err := io.ReadAll(res.Body)
				require.NoError(t, err)
				require.NoError(t, res.Body.Close())
				require.Equal(t, code, res.StatusCode)
				if code == http.StatusTooManyRequests {
					requireWait(t, 60, res.Header.Get("Retry-After"))
					require.Contains(t, string(body), `"error_message":"Too Many Requests"`)
				}
			}
		})
	}
}

// requireWait allows a few seconds less than the window, because the clock of the limiter goes on between two requests.
func requireWait(t *testing.T, window int, header string) {
	t.Helper()
	wait, err := strconv.Atoi(header)
	require.NoError(t, err)
	require.LessOrEqual(t, wait, window)
	require.Greater(t, wait, window-10)
}
