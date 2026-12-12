package entity

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
)

type Hashtag struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	Name      string    `gorm:"column:name"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (h *Hashtag) TableName() string {
	return table.Hashtag
}

type HashtagList []Hashtag

type ImageHashtag struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	ImageID   int64     `gorm:"column:image_id"`
	HashtagID int64     `gorm:"column:hashtag_id"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (i *ImageHashtag) TableName() string {
	return table.ImageHashtag
}

type ImageHashtagList []ImageHashtag
