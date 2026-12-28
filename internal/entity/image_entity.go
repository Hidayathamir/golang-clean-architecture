package entity

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
	"gorm.io/gorm"
)

type Image struct {
	ID           int64          `gorm:"column:id;primaryKey"`
	UserID       int64          `gorm:"column:user_id"`
	Caption      string         `gorm:"column:caption"`
	URL          string         `gorm:"column:url"`
	LikeCount    int            `gorm:"column:like_count"`
	CommentCount int            `gorm:"column:comment_count"`
	CreatedAt    time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt    time.Time      `gorm:"column:updated_at;autoUpdateTime"`
	DeletedAt    gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (i *Image) TableName() string {
	return table.Image
}

// Version returns a number that grows with every edit and with deletion.
func (i *Image) Version() int64 {
	version := i.UpdatedAt.UnixMicro()
	if i.DeletedAt.Valid {
		version = max(version, i.DeletedAt.Time.UnixMicro()) + 1
	}
	return version
}

type ImageList []Image

// ImageHit is one relevance search result with its score.
type ImageHit struct {
	Image

	Score float64
}

type ImageHitList []ImageHit

// Images returns the hits without their scores.
func (l ImageHitList) Images() ImageList {
	images := make(ImageList, len(l))
	for i, hit := range l {
		images[i] = hit.Image
	}
	return images
}
