package main

import (
	"sync"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dependency_injection"
	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/messaging/route"
	"github.com/Hidayathamir/golang-clean-architecture/internal/provider"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/otelkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/shutdown"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/telemetry"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	cfg := config.NewConfig()

	logkit.SetupLogger(cfg)
	validatorkit.SetupValidator(cfg)

	db := provider.NewDatabase(cfg)
	s3Client := provider.NewAWSS3Client(cfg)
	producer := provider.NewKafkaClientProducer(cfg)
	redisClient := provider.NewRedisClient(cfg)
	elasticsearchClient := provider.NewElasticsearchClient(cfg)

	repositories := dependency_injection.SetupRepositories(cfg)
	messagings := dependency_injection.SetupMessagings(cfg, repositories)
	caches := dependency_injection.SetupCaches(redisClient)
	searches := dependency_injection.SetupSearches(elasticsearchClient)
	storages := dependency_injection.SetupStorages(cfg, s3Client)
	emails := dependency_injection.SetupEmails(cfg)

	usecases := dependency_injection.SetupUsecases(cfg, db, caches, messagings, repositories, searches, storages, emails)

	consumers := dependency_injection.SetupConsumers(cfg, usecases)

	stopTraceProvider := telemetry.InitTraceProvider(cfg)
	defer stopTraceProvider()

	otelkit.ValidateAbleToExportSpan()

	stopLogProvider := telemetry.InitLogProvider(cfg)
	defer stopLogProvider()

	runConsumers(cfg, producer, consumers, usecases)
}

func runConsumers(cfg *config.Config, producer *kgo.Client, consumers *dependency_injection.Consumers, usecases *dependency_injection.Usecases) {
	ctx, cancel := shutdown.Signal()
	defer cancel()
	wg := &sync.WaitGroup{}
	budget := shutdown.Drain

	logkit.Logger.Info("starting worker service")

	route.Setup(ctx, cfg, producer, consumers, usecases, wg)

	<-ctx.Done()
	logkit.Logger.Info("got a stop signal, shutting down worker")
	if !shutdown.Wait(wg, budget) {
		logkit.Logger.Warn("worker did not finish in time, unfinished work is left for the next start")
		return
	}

	logkit.Logger.Info("end process of worker")
}
