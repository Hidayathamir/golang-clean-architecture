package dto

import "time"

type CreateStoryRequest struct {
	Key string `json:"key" validate:"required,max=1024"`
}

type StoryResponse struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	ImageURL  string    `json:"image_url"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Seen      bool      `json:"seen"`
}

type StoryResponseList []StoryResponse

type MarkStorySeenRequest struct {
	ID int64 `json:"-" validate:"required"`
}

type StoryViewersRequest struct {
	StoryID int64 `validate:"required"`
	Page    PageRequest
}

type StoryViewerResponse struct {
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	AvatarURL string    `json:"avatar_url"`
	SeenAt    time.Time `json:"seen_at"`
}

type StoryViewerResponseList []StoryViewerResponse

type StoryViewersResponse = CursorPage[StoryViewerResponseList]

type StoryGroup struct {
	UserID   int64             `json:"user_id"`
	Username string            `json:"username"`
	Stories  StoryResponseList `json:"stories"`
}

type StoryGroupList []StoryGroup

type StoriesResponse struct {
	Groups StoryGroupList `json:"groups"`
}

type GetUserStoriesRequest struct {
	UserID int64 `json:"-" validate:"required"`
}

type UserStoriesResponse struct {
	Stories StoryResponseList `json:"stories"`
}

type DeleteStoryRequest struct {
	ID int64 `json:"-" validate:"required"`
}
