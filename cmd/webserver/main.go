package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dependency_injection"
	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/http/route"
	"github.com/Hidayathamir/golang-clean-architecture/internal/provider"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/otelkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/shutdown"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/telemetry"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"github.com/gofiber/fiber/v2"
)

//	@title	Golang Clean Architecture

//	@securityDefinitions.apikey	SimpleApiKeyAuth
//	@in							header
//	@name						Authorization
//	@description				Simple token authorization

func main() {
	cfg := config.NewConfig()

	if err := cfg.ValidateAuthJWTSecret(); err != nil {
		fmt.Fprintf(os.Stderr, "refusing to start: %v\n", err)
		os.Exit(1)
	}

	if err := cfg.ValidateVerificationDelivery(); err != nil {
		fmt.Fprintf(os.Stderr, "refusing to start: %v\n", err)
		os.Exit(1)
	}

	if cfg.UsesDerivedDevelopmentSecret() {
		fmt.Fprintln(os.Stderr, "auth.jwt.secret is not set: using the derived development key; set AUTH_JWT_SECRET for a deployment")
	}

	logkit.SetupLogger(cfg)
	validatorkit.SetupValidator(cfg)

	db := provider.NewDatabase(cfg)
	awsS3Client := provider.NewAWSS3Client(cfg)
	redisClient := provider.NewRedisClient(cfg)
	elasticsearchClient := provider.NewElasticsearchClient(cfg)

	repositories := dependency_injection.SetupRepositories(cfg)
	messagings := dependency_injection.SetupMessagings(cfg, repositories)
	caches := dependency_injection.SetupCaches(redisClient)
	searches := dependency_injection.SetupSearches(elasticsearchClient)
	storages := dependency_injection.SetupStorages(cfg, awsS3Client)
	emails := dependency_injection.SetupEmails(cfg)
	hubs := dependency_injection.SetupHubs()

	usecases := dependency_injection.SetupUsecases(cfg, db, caches, messagings, repositories, searches, storages, emails)

	controllers := dependency_injection.SetupControllers(cfg, redisClient, hubs, usecases)
	middlewares := dependency_injection.SetupMiddlewares(cfg, redisClient, usecases)

	stopTraceProvider := telemetry.InitTraceProvider(cfg)
	defer stopTraceProvider()

	otelkit.ValidateAbleToExportSpan()

	stopLogProvider := telemetry.InitLogProvider(cfg)
	defer stopLogProvider()

	runHTTPServer(cfg, controllers, middlewares)
}

func runHTTPServer(cfg *config.Config, controllers *dependency_injection.Controllers, middlewares *dependency_injection.Middlewares) {
	app := provider.NewFiber(cfg)
	route.Setup(app, controllers, middlewares, cfg.GetAWSProxyEndpoint(), cfg.GetEffectiveImageMaxUploadBytes())

	ctx, cancel := shutdown.Signal()
	defer cancel()

	socketsClosed := make(chan struct{})
	go func() {
		defer close(socketsClosed)
		controllers.NotificationSubscriber.Run(ctx)
	}()

	webPort := cfg.GetWebPort()
	fmt.Printf("Go to swagger http://localhost:%s/swagger\n", webPort)
	err := serve(ctx, app, ":"+webPort, shutdown.Drain)
	errkit.PanicIfErr(err)
	<-socketsClosed
}

// serve handles requests until ctx ends, then gives open requests the budget.
func serve(ctx context.Context, app *fiber.App, address string, budget time.Duration) error {
	listen := func() error { return app.Listen(address) }
	closePort := func() {}
	if !app.Config().Prefork {
		// The reason the port is opened first is because a stop signal before Listen starts would otherwise find nothing to close.
		listener, err := net.Listen(app.Config().Network, address)
		if err != nil {
			return errkit.AddFuncName(err, "main.serve")
		}
		listen = func() error { return app.Listener(listener) }
		closePort = func() { _ = listener.Close() }
	}

	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		err := app.ShutdownWithTimeout(budget)
		if err != nil {
			logkit.Logger.WithError(err).Warn("open requests did not finish in time")
		}
		closePort()
	}()

	err := listen()
	if err != nil && ctx.Err() == nil {
		return errkit.AddFuncName(err, "main.serve")
	}
	// The reason the drain is awaited is because listening ends as soon as the port closes, while requests are still running.
	<-drained
	return nil
}
