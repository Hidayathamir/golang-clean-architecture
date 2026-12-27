package websocket_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	ws "github.com/Hidayathamir/golang-clean-architecture/internal/inbound/websocket"
)

type stubVerifier struct{}

func (stubVerifier) Verify(_ context.Context, _ dto.VerifyUserRequest) (dto.UserAuth, error) {
	return dto.UserAuth{ID: 7, ExpiresAt: time.Now().Add(time.Minute)}, nil
}

func upgradeRequest(origin string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/ws/notifications?token=stub", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	return req
}

// TestNotificationHandlerRejectsDisallowedOrigin guards the fail-closed path: an
// empty allow-list must reject every origin, not fall back to the upgrader's "*".
func TestNotificationHandlerRejectsDisallowedOrigin(t *testing.T) {
	handler := ws.NewNotificationHandler(ws.NewHub(), stubVerifier{}, nil)
	app := fiber.New()
	app.Get("/api/ws/notifications", handler.Handle)

	res, err := app.Test(upgradeRequest("https://evil.example.com"))
	require.NoError(t, err)
	assert.NotEqual(t, http.StatusSwitchingProtocols, res.StatusCode)
}

func TestNotificationHandlerRejectsUnlistedOrigin(t *testing.T) {
	handler := ws.NewNotificationHandler(ws.NewHub(), stubVerifier{}, []string{"http://localhost:5173"})
	app := fiber.New()
	app.Get("/api/ws/notifications", handler.Handle)

	res, err := app.Test(upgradeRequest("https://evil.example.com"))
	require.NoError(t, err)
	assert.NotEqual(t, http.StatusSwitchingProtocols, res.StatusCode)
}

func TestNotificationHandlerAllowsListedOrigin(t *testing.T) {
	handler := ws.NewNotificationHandler(ws.NewHub(), stubVerifier{}, []string{"*"})
	app := fiber.New()
	app.Get("/api/ws/notifications", handler.Handle)

	res, err := app.Test(upgradeRequest("http://localhost:5173"))
	require.NoError(t, err)
	// The reason only a substring is asserted is because app.Test cannot hold the upgraded connection open.
	assert.True(t, strings.Contains(res.Header.Get("Upgrade"), "websocket") || res.StatusCode == http.StatusSwitchingProtocols,
		"expected upgrade acceptance, got status %d", res.StatusCode)
}
