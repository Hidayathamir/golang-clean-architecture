package messaging

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockProducerEmail.go -pkg=mock . EmailProducer

type EmailProducer interface {
	SendVerificationEmail(ctx context.Context, db *gorm.DB, event *dto.EmailVerificationEvent) error
}

var _ EmailProducer = &EmailProducerImpl{}

type EmailProducerImpl struct {
	Cfg              *config.Config
	OutboxRepository repository.OutboxRepository
}

func NewEmailProducer(cfg *config.Config, outboxRepository repository.OutboxRepository) *EmailProducerImpl {
	return &EmailProducerImpl{
		Cfg:              cfg,
		OutboxRepository: outboxRepository,
	}
}
