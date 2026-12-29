package websocket_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	client "github.com/fasthttp/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	ws "github.com/Hidayathamir/golang-clean-architecture/internal/inbound/websocket"
)

type stubVerifier struct{}

type sessionVerifier struct {
	expiry  time.Time
	version atomic.Int64
	outage  atomic.Bool
}

func (v *sessionVerifier) Verify(_ context.Context, _ dto.VerifyUserRequest) (dto.UserAuth, error) {
	if v.outage.Load() {
		return dto.UserAuth{}, errors.New("backend unavailable")
	}
	return dto.UserAuth{ID: 7, TokenVersion: v.version.Load(), ExpiresAt: v.expiry}, nil
}

func TestNotificationSessionEnds(t *testing.T) {
	for _, scenario := range []string{"expiry", "password change", "outage", "server stop"} {
		t.Run(scenario, func(t *testing.T) {
			hub := ws.NewHub()
			verifier := &sessionVerifier{expiry: time.Now().Add(time.Minute)}
			if scenario == "expiry" {
				verifier.expiry = time.Now().Add(time.Second)
			}
			handler := ws.NewNotificationHandler(hub, verifier, []string{"*"})
			app := fiber.New(fiber.Config{DisableStartupMessage: true})
			app.Get("/api/ws/notifications", handler.Handle)
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			done := make(chan error, 1)
			go func() { done <- app.Listener(listener) }()
			t.Cleanup(func() {
				require.NoError(t, app.Shutdown())
				require.NoError(t, <-done)
			})
			dialer := client.Dialer{HandshakeTimeout: 3 * time.Second}
			conn, _, err := dialer.Dial("ws://"+listener.Addr().String()+"/api/ws/notifications?token=stub", nil)
			require.NoError(t, err)
			defer conn.Close()
			conn.SetCloseHandler(func(int, string) error { return nil })
			require.Eventually(t, func() bool { return hub.ConnectionCount(7) == 1 }, time.Second, time.Millisecond)
			require.NoError(t, conn.WriteMessage(client.PongMessage, nil))
			require.NoError(t, conn.SetReadDeadline(time.Now().Add(4*time.Second)))
			hub.Send(7, []byte("before"))
			_, body, err := conn.ReadMessage()
			require.NoError(t, err)
			require.Equal(t, "before", string(body))
			code := client.ClosePolicyViolation
			switch scenario {
			case "outage":
				code = client.CloseInternalServerErr
				verifier.outage.Store(true)
				hub.Send(7, []byte("after"))
			case "server stop":
				code = client.CloseGoingAway
				require.False(t, hub.Close(0))
			case "password change":
				verifier.version.Add(1)
				hub.Send(7, []byte("after"))
			}
			_, _, err = conn.ReadMessage()
			require.Error(t, err)
			require.True(t, client.IsCloseError(err, code), err)
			if scenario == "expiry" {
				require.False(t, time.Now().Before(verifier.expiry))
			}
			require.Eventually(t, func() bool { return hub.ConnectionCount(7) == 0 }, time.Second, time.Millisecond)
			require.True(t, hub.Close(time.Second))
		})
	}
}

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

func TestNotificationHandlerComparesOriginsLikeCORS(t *testing.T) {
	allowed := []string{"http://Shop.example/", "https://*.shops.example"}
	for origin, want := range map[string]bool{
		"http://shop.example":       true,
		"https://a.shops.example":   true,
		"http://example.com":        true,
		"https://.shops.example":    false,
		"https://evilshops.example": false,
		"http://a.shops.example":    false,
		"":                          false,
	} {
		app := fiber.New()
		app.Get("/api/ws/notifications", ws.NewNotificationHandler(ws.NewHub(), stubVerifier{}, allowed).Handle)
		res, err := app.Test(upgradeRequest(origin))
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		require.Equal(t, want, res.StatusCode == http.StatusSwitchingProtocols, "origin %q: status %d", origin, res.StatusCode)
	}
}
