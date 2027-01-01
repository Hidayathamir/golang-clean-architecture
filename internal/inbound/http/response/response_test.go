package response_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/http/response"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newErrorApp(cfg *config.Config, err error) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: response.NewErrorHandler(cfg)})
	app.Get("/", func(ctx *fiber.Ctx) error { return err })
	return app
}

func TestErrorHandlerHidesDetailOn5xx(t *testing.T) {
	cfg := config.NewConfig()
	cfg.SetWebExposeErrorDetail(false)

	app := newErrorApp(cfg, errors.New("pq: relation \"users\" does not exist"))
	res, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	require.NoError(t, err)

	require.Equal(t, http.StatusInternalServerError, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "relation")
	assert.Contains(t, string(body), "internal server error")
}

func TestErrorHandlerHidesDetailOn4xx(t *testing.T) {
	cfg := config.NewConfig()
	cfg.SetWebExposeErrorDetail(false)

	errNotFound := errkit.SetCode(errors.New("image 42 not found"), http.StatusNotFound)
	app := newErrorApp(cfg, errNotFound)

	res, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, res.StatusCode)

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "image 42 not found")
	assert.NotContains(t, string(body), "internal server error")
	assert.Contains(t, string(body), `"error_message":"Not Found"`)
}

func TestErrorHandlerTranslatesFiberErrors(t *testing.T) {
	cfg := config.NewConfig()
	cfg.SetWebExposeErrorDetail(false)
	app := newErrorApp(cfg, fiber.NewError(fiber.StatusUnauthorized, "canary upgrade detail"))
	res, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "canary")
	assert.Contains(t, string(body), "Unauthorized")
}

func TestErrorHandlerShowsDetailOn5xxWhenEnabled(t *testing.T) {
	cfg := config.NewConfig()
	cfg.SetWebExposeErrorDetail(true)

	app := newErrorApp(cfg, errors.New("boom detail"))
	res, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	require.NoError(t, err)

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), "boom detail")
}
