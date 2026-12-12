package messaging

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"gorm.io/gorm"
)

//go:generate moq -out=../../mock/MockProducerNotif2.go -pkg=mock . NotifProducer

type NotifProducer interface {
	SendNotif(ctx context.Context, db *gorm.DB, event *dto.NotifEvent) error
}
