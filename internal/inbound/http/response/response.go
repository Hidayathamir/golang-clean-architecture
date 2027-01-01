package response

import (
	"errors"
	"net/http"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/gofiber/fiber/v2"
)

type WebResponse[T any] struct {
	Data         T             `json:"data"`
	Paging       *PageMetadata `json:"paging"`
	ErrorMessage string        `json:"error_message"`
	ErrorDetail  string        `json:"error_detail"`
}

type PageMetadata struct {
	Page      int   `json:"page"`
	Size      int   `json:"size"`
	TotalItem int64 `json:"total_item"`
	TotalPage int64 `json:"total_page"`
}

func Data(ctx *fiber.Ctx, status int, data any) error {
	res := WebResponse[any]{}
	res.Data = data
	return ctx.Status(status).JSON(res)
}

func DataPaging(ctx *fiber.Ctx, status int, data any, paging *PageMetadata) error {
	res := WebResponse[any]{}
	res.Data = data
	res.Paging = paging
	return ctx.Status(status).JSON(res)
}

// NewErrorHandler hides internal error chains (SQL, file paths, call sites)
// from 5xx responses unless explicitly enabled via config.
func NewErrorHandler(cfg *config.Config) func(*fiber.Ctx, error) error {
	return func(ctx *fiber.Ctx, err error) error {
		if err == nil {
			return ctx.Status(http.StatusInternalServerError).SendString("something wrong")
		}

		var fiberErr *fiber.Error
		if errors.As(err, &fiberErr) {
			status := fiberErr.Code
			if status < http.StatusBadRequest || status > 599 {
				status = http.StatusInternalServerError
			}
			message := http.StatusText(status)
			if message == "" {
				message = "request failed"
			}
			res := WebResponse[any]{ErrorMessage: message}
			if cfg.GetWebExposeErrorDetail() {
				res.ErrorDetail = fiberErr.Message
			}
			return ctx.Status(status).JSON(res)
		}

		httpErr := errkit.GetHTTPError(err)

		res := WebResponse[any]{}
		res.ErrorMessage = httpErr.Message
		// The reason the status text replaces the default is because a request fault must not look like a fault of the server.
		if httpErr.HTTPCode < http.StatusInternalServerError && httpErr.Message == errkit.DefaultMessage {
			res.ErrorMessage = http.StatusText(httpErr.HTTPCode)
		}
		if cfg.GetWebExposeErrorDetail() {
			res.ErrorDetail = err.Error()
		}

		return ctx.Status(httpErr.HTTPCode).JSON(res)
	}
}
