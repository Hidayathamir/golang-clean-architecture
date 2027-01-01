package provider

import (
	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/http/response"
	"github.com/gofiber/fiber/v2"
)

func NewFiber(cfg *config.Config) *fiber.App {
	// The reason BodyLimit derives from the upload cap is because a fixed larger limit buffers oversized proxy bodies before the usecase limit applies.
	bodyLimit := int(cfg.GetEffectiveImageMaxUploadBytes()) + 1024*1024
	app := fiber.New(fiber.Config{
		AppName:      cfg.GetAppName(),
		ErrorHandler: response.NewErrorHandler(cfg),
		Prefork:      cfg.GetWebPrefork(),
		BodyLimit:    bodyLimit,
		// The reason only listed proxies are believed is because a client could otherwise send a new address with each request and pass every limit.
		EnableTrustedProxyCheck: true,
		TrustedProxies:          cfg.GetWebTrustedProxies(),
		ProxyHeader:             cfg.GetWebProxyHeader(),
	})

	return app
}
