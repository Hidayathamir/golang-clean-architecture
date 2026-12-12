package entity

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
)

// The reason ImageTag links an image to a user tagged in it. The optional coordinates are is because
// normalized to the image bounds, so a client can render the tag marker over
// the photo at the same spot on any screen size.
type ImageTag struct {
	ID           int64     `gorm:"column:id;primaryKey"`
	ImageID      int64     `gorm:"column:image_id"`
	TaggedUserID int64     `gorm:"column:tagged_user_id"`
	X            *float64  `gorm:"column:x"`
	Y            *float64  `gorm:"column:y"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (t *ImageTag) TableName() string {
	return table.ImageTag
}

type ImageTagList []ImageTag
