package entity

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
)

type Repost struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	UserID    int64     `gorm:"column:user_id"`
	ImageID   int64     `gorm:"column:image_id"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (r *Repost) TableName() string {
	return table.Repost
}

type RepostList []Repost

type ImageActivity struct {
	Image
	RepostID          int64      `gorm:"column:repost_id"`
	RepostedByUserID  int64      `gorm:"column:reposted_by_user_id"`
	RepostedAt        *time.Time `gorm:"column:reposted_at"`
	ActivityCreatedAt time.Time  `gorm:"column:activity_created_at"`
	ActivityID        int64      `gorm:"column:activity_id"`
}

type ImageActivityList []ImageActivity
