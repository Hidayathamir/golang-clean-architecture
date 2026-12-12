package entity

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
)

// StoryView is one viewer having seen one story. The (story_id,
// viewer_user_id) pair is unique, so a repeat view is a no-op.
type StoryView struct {
	ID           int64     `gorm:"column:id;primaryKey"`
	StoryID      int64     `gorm:"column:story_id"`
	ViewerUserID int64     `gorm:"column:viewer_user_id"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (s *StoryView) TableName() string {
	return table.StoryView
}

type StoryViewList []StoryView

type StoryViewer struct {
	UserID      int64     `gorm:"column:user_id"`
	Username    string    `gorm:"column:username"`
	Name        string    `gorm:"column:name"`
	AvatarURL   string    `gorm:"column:avatar_url"`
	StoryViewID int64     `gorm:"column:story_view_id"`
	SeenAt      time.Time `gorm:"column:seen_at"`
}

type StoryViewerList []StoryViewer
