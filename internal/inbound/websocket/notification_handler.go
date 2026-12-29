package websocket

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
)

type TokenVerifier interface {
	Verify(ctx context.Context, req dto.VerifyUserRequest) (dto.UserAuth, error)
}

type NotificationHandler struct {
	Hub           *Hub
	TokenVerifier TokenVerifier
	Origins       []string
}

func NewNotificationHandler(hub *Hub, tokenVerifier TokenVerifier, origins []string) *NotificationHandler {
	return &NotificationHandler{
		Hub:           hub,
		TokenVerifier: tokenVerifier,
		Origins:       origins,
	}
}

func (h *NotificationHandler) Handle(ctx *fiber.Ctx) error {
	token := strings.Clone(ctx.Query("token"))
	userAuth, err := h.TokenVerifier.Verify(ctx.UserContext(), dto.VerifyUserRequest{Token: token})
	if err != nil {
		if errkit.GetHTTPError(err).HTTPCode >= fiber.StatusInternalServerError {
			return fiber.NewError(fiber.StatusServiceUnavailable, "authorization unavailable")
		}
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	if userAuth.ExpiresAt.IsZero() || !userAuth.ExpiresAt.After(time.Now()) {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	userID := userAuth.ID

	return websocket.New(func(conn *websocket.Conn) {
		client := NewClient(userID)
		writerCtx, stopWriter := context.WithCancel(context.Background())
		writerDone := make(chan struct{})
		var deadlineMu sync.Mutex
		refreshDeadline := func(string) error {
			deadlineMu.Lock()
			defer deadlineMu.Unlock()
			if writerCtx.Err() != nil {
				return writerCtx.Err()
			}
			return conn.SetReadDeadline(time.Now().Add(pongWait))
		}
		_ = refreshDeadline("")
		conn.SetPongHandler(refreshDeadline)
		h.Hub.Register(userID, client)
		defer func() {
			h.Hub.Unregister(userID, client)
			stopWriter()
			client.Close()
			_ = conn.Close()
			// The reason we wait is because the connection wrapper can be reused as soon as the handler returns.
			<-writerDone
		}()

		go func() {
			defer close(writerDone)
			defer func() {
				// The reason we interrupt the reader is because the server can defer socket closure until this handler returns.
				stopWriter()
				deadlineMu.Lock()
				defer deadlineMu.Unlock()
				_ = conn.UnderlyingConn().SetReadDeadline(time.Now())
			}()
			closeSession := func(code int, reason string) {
				_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
				_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason))
			}
			authorized := func() bool {
				checkCtx, cancel := context.WithTimeout(writerCtx, 5*time.Second)
				defer cancel()
				current, err := h.TokenVerifier.Verify(checkCtx, dto.VerifyUserRequest{Token: token})
				now := time.Now()
				if err != nil && errkit.GetHTTPError(err).HTTPCode >= fiber.StatusInternalServerError {
					closeSession(websocket.CloseInternalServerErr, "authorization ended")
					return false
				}
				if err != nil || current.ID != userID || current.TokenVersion != userAuth.TokenVersion ||
					!userAuth.ExpiresAt.After(now) || !current.ExpiresAt.After(now) {
					closeSession(websocket.ClosePolicyViolation, "authorization ended")
					return false
				}
				return true
			}
			ticker := time.NewTicker(pingPeriod)
			defer ticker.Stop()
			recheck := time.NewTicker(15 * time.Second)
			defer recheck.Stop()
			expiry := time.NewTimer(time.Until(userAuth.ExpiresAt))
			defer expiry.Stop()
			for {
				select {
				case <-writerCtx.Done():
					return
				case <-h.Hub.Closed():
					closeSession(websocket.CloseGoingAway, "server stops")
					return
				case payload, ok := <-client.Send:
					if !ok || writerCtx.Err() != nil {
						return
					}
					if !authorized() {
						return
					}
					_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
					if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
						return
					}
				case <-ticker.C:
					_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
					if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
						return
					}
				case <-recheck.C:
					if !authorized() {
						return
					}
				case <-expiry.C:
					closeSession(websocket.ClosePolicyViolation, "authorization ended")
					return
				}
			}
		}()

		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}, websocket.Config{Origins: h.allowedOrigin(ctx)})(ctx)
}

// allowedOrigin returns the origin of the request when it can connect: an origin of the
// CORS list, compared in the same way, or this server itself.
func (h *NotificationHandler) allowedOrigin(ctx *fiber.Ctx) []string {
	origin := strings.Clone(ctx.Get(fiber.HeaderOrigin))
	allowed := append(slices.Clone(h.Origins), "https://"+ctx.Hostname(), "http://"+ctx.Hostname())
	if slices.ContainsFunc(allowed, func(pattern string) bool { return matchesOrigin(pattern, origin) }) {
		return []string{origin}
	}
	// The reason a refused request gets an origin that never matches is because the upgrader treats an empty list as "*", which would reopen hijacking exactly when HTTP fails closed.
	return []string{"https://invalid.invalid"}
}

func matchesOrigin(pattern string, origin string) bool {
	pattern = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(pattern)), "/")
	origin = strings.ToLower(origin)
	if pattern == "*" {
		return true
	}
	scheme, domain, isWildcard := strings.Cut(pattern, "://*.")
	if !isWildcard {
		return pattern == origin
	}
	prefix, suffix := scheme+"://", "."+domain
	return len(origin) > len(prefix)+len(suffix) && strings.HasPrefix(origin, prefix) && strings.HasSuffix(origin, suffix)
}
