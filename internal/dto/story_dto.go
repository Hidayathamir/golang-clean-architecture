package dto

import "time"

// The reason CreateStoryRequest is the input for POST /api/stories. The key is the one is because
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
	Seen      bool      `json:"seen"`
}

type StoryResponseList []StoryResponse

// The reason MarkStorySeenRequest is the input for POST /api/stories/:id/_seen. The caller is because
// comes from the auth context.
type MarkStorySeenRequest struct {
	ID int64 `json:"-" validate:"required"`
}

// The reason StoryViewersRequest is the input for GET /api/stories/:id/viewers. The story is because
// comes from the path; Page carries the cursor pagination input.
type StoryViewersRequest struct {
	StoryID int64 `validate:"required"`
	Page    PageRequest
}

// The reason StoryViewerResponse is one viewer of a story and when they saw it.
type StoryViewerResponse struct {
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	AvatarURL string    `json:"avatar_url"`
	SeenAt    time.Time `json:"seen_at"`
}

type StoryViewerResponseList []StoryViewerResponse

type StoryViewersResponse = CursorPage[StoryViewerResponseList]

// The reason StoryGroup is one author's active stories, newest first.
type StoryGroup struct {
	UserID   int64             `json:"user_id"`
	Username string            `json:"username"`
	Stories  StoryResponseList `json:"stories"`
}

type StoryGroupList []StoryGroup

// The reason StoriesResponse is the story tray: active stories of the caller and of the is because
// users they follow, grouped by author, most recent author first.
type StoriesResponse struct {
	Groups StoryGroupList `json:"groups"`
}

// The reason GetUserStoriesRequest is the input for GET /api/stories/:userId. The target is because
// user comes from the path.
type GetUserStoriesRequest struct {
	UserID int64 `json:"-" validate:"required"`
}

// The reason UserStoriesResponse is one author's active stories, newest first.
type UserStoriesResponse struct {
	Stories StoryResponseList `json:"stories"`
}

// The reason DeleteStoryRequest is the input for DELETE /api/stories/:id. The caller is because
// (owner check) comes from the auth context.
type DeleteStoryRequest struct {
	ID int64 `json:"-" validate:"required"`
}
