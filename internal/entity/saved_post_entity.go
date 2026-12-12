package entity

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
)

type SavedPost struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	UserID    int64     `gorm:"column:user_id"`
	ImageID   int64     `gorm:"column:image_id"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (s *SavedPost) TableName() string {
	return table.SavedPost
}

type SavedPostList []SavedPost

type SavedImage struct {
	Image
	SavedPostID int64     `gorm:"column:saved_post_id"`
	SavedAt     time.Time `gorm:"column:saved_at"`
}

type SavedImageList []SavedImage
