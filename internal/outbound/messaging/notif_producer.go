package messaging

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockProducerNotif2.go -pkg=mock . NotifProducer

type NotifProducer interface {
	SendNotif(ctx context.Context, db *gorm.DB, event *dto.NotifEvent) error
}

var _ NotifProducer = &NotifProducerImpl{}

type NotifProducerImpl struct {
	Cfg              *config.Config
	OutboxRepository repository.OutboxRepository
}

func NewNotifProducer(cfg *config.Config, outboxRepository repository.OutboxRepository) *NotifProducerImpl {
	return &NotifProducerImpl{
		Cfg:              cfg,
		OutboxRepository: outboxRepository,
	}
}
