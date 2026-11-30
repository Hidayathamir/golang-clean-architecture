package dto

import "time"

// CreateStoryRequest is the input for POST /api/stories. The key is the one
// returned by the existing POST /api/images presign step, so a story reuses the
// same client-side upload path as a normal image post.
type CreateStoryRequest struct {
	Key string `json:"key" validate:"required,max=1024"`
}

type StoryResponse struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	ImageURL  string    `json:"image_url"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type StoryResponseList []StoryResponse

// StoryGroup is one author's active stories, newest first.
type StoryGroup struct {
	UserID   int64             `json:"user_id"`
	Username string            `json:"username"`
	Stories  StoryResponseList `json:"stories"`
}

type StoryGroupList []StoryGroup

// StoriesResponse is the story tray: active stories of the caller and of the
// users they follow, grouped by author, most recent author first.
type StoriesResponse struct {
	Groups StoryGroupList `json:"groups"`
}

// GetUserStoriesRequest is the input for GET /api/stories/:userId. The target
// user comes from the path.
type GetUserStoriesRequest struct {
	UserID int64 `json:"-" validate:"required"`
}

// UserStoriesResponse is one author's active stories, newest first.
type UserStoriesResponse struct {
	Stories StoryResponseList `json:"stories"`
}

// DeleteStoryRequest is the input for DELETE /api/stories/:id. The caller
// (owner check) comes from the auth context.
type DeleteStoryRequest struct {
	ID int64 `json:"-" validate:"required"`
}
