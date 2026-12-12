package dto

import (
	"time"

	"gorm.io/gorm"
)

type ImageResponse struct {
	ID           int64                  `json:"id"`
	UserID       int64                  `json:"user_id"`
	Caption      string                 `json:"caption"`
	URL          string                 `json:"url"`
	LikeCount    int                    `json:"like_count"`
	CommentCount int                    `json:"comment_count"`
	TaggedUsers  TaggedUserResponseList `json:"tagged_users"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    time.Time              `json:"updated_at"`
	DeletedAt    gorm.DeletedAt         `json:"deleted_at"`
	// The reason RepostedBy is set only when the item reached the viewer through a repost; is because
	// the image itself is always the original post, never a copy.
	RepostedBy *PublicUserResponse `json:"reposted_by,omitempty"`
}

type TaggedUserResponse struct {
	UserID    int64    `json:"user_id"`
	Username  string   `json:"username"`
	Name      string   `json:"name"`
	AvatarURL string   `json:"avatar_url"`
	X         *float64 `json:"x"`
	Y         *float64 `json:"y"`
}

type TaggedUserResponseList []TaggedUserResponse

type ImageTagInput struct {
	UserID int64    `json:"user_id" validate:"required,gt=0"`
	X      *float64 `json:"x"       validate:"omitempty,min=0,max=1"`
	Y      *float64 `json:"y"       validate:"omitempty,min=0,max=1"`
}

type ImageTagInputList []ImageTagInput

type PresignUploadImageRequest struct {
	Filename    string `json:"filename"     validate:"required"`
	ContentType string `json:"content_type" validate:"required"`
	Size        int64  `json:"size"         validate:"omitempty,min=1"`
}

type PresignUploadImageResponse struct {
	UploadURL string `json:"upload_url"`
	Key       string `json:"key"`
	URL       string `json:"url"`
}

type ConfirmUploadImageRequest struct {
	Key           string            `json:"key"             validate:"required,max=1024"`
	Caption       string            `json:"caption"         validate:"omitempty,max=2200"`
	TaggedUserIDs []int64           `json:"tagged_user_ids" validate:"omitempty,max=50,dive,gt=0"`
	Tags          ImageTagInputList `json:"tags"            validate:"omitempty,max=50,dive"`
}

type LikeImageRequest struct {
	ImageID int64 `json:"image_id" validate:"required"`
}

type UnlikeImageRequest struct {
	ImageID int64 `json:"-" validate:"required"`
}

type LikeCommentRequest struct {
	ImageID   int64 `json:"-" validate:"required"`
	CommentID int64 `json:"-" validate:"required"`
}

type UnlikeCommentRequest struct {
	ImageID   int64 `json:"-" validate:"required"`
	CommentID int64 `json:"-" validate:"required"`
}

type CommentLikeResponse struct {
	LikeCount int  `json:"like_count"`
	Liked     bool `json:"liked"`
}

type DeleteImageCommentRequest struct {
	ImageID   int64 `json:"-" validate:"required"`
	CommentID int64 `json:"-" validate:"required"`
}

type CommentImageRequest struct {
	ImageID         int64  `json:"image_id"          validate:"required"`
	Comment         string `json:"comment"           validate:"required"`
	ParentCommentID *int64 `json:"parent_comment_id" validate:"omitempty,gt=0"`
}

type UpdateImageCommentRequest struct {
	ImageID   int64  `json:"-"       validate:"required"`
	CommentID int64  `json:"-"       validate:"required"`
	Comment   string `json:"comment" validate:"required,max=2200"`
}

type GetImageRequest struct {
	ID int64 `validate:"required"`
}

type DeleteImageRequest struct {
	ID int64 `json:"-" validate:"required"`
}

type UpdateImageRequest struct {
	ID            int64             `json:"-"               validate:"required"`
	Caption       string            `json:"caption"         validate:"required,max=2200"`
	TaggedUserIDs []int64           `json:"tagged_user_ids" validate:"omitempty,max=50,dive,gt=0"`
	Tags          ImageTagInputList `json:"tags"            validate:"omitempty,max=50,dive"`
}

type CleanupDeletedImageStorageRequest struct {
	ID  int64
	URL string
}

type LikeResponse struct {
	ID        int64          `json:"id"`
	UserID    int64          `json:"user_id"`
	ImageID   int64          `json:"image_id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"deleted_at"`
}

type LikeResponseList []LikeResponse

type LikesResponse = CursorPage[LikeResponseList]

type CommentResponse struct {
	ID              int64                    `json:"id"`
	UserID          int64                    `json:"user_id"`
	ImageID         int64                    `json:"image_id"`
	ParentCommentID *int64                   `json:"parent_comment_id"`
	Comment         string                   `json:"comment"`
	CreatedAt       time.Time                `json:"created_at"`
	UpdatedAt       time.Time                `json:"updated_at"`
	DeletedAt       gorm.DeletedAt           `json:"deleted_at"`
	Replies         CommentReplyResponseList `json:"replies"`
	LikeCount       int                      `json:"like_count"`
	Liked           bool                     `json:"liked"`
}

type CommentResponseList []CommentResponse

// The reason CommentReplyResponse is a one-level reply nested under its top-level comment; is because
// it intentionally carries no Replies field so nesting cannot go deeper.
type CommentReplyResponse struct {
	ID              int64          `json:"id"`
	UserID          int64          `json:"user_id"`
	ImageID         int64          `json:"image_id"`
	ParentCommentID *int64         `json:"parent_comment_id"`
	Comment         string         `json:"comment"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `json:"deleted_at"`
	LikeCount       int            `json:"like_count"`
	Liked           bool           `json:"liked"`
}

type CommentReplyResponseList []CommentReplyResponse

type CommentsResponse = CursorPage[CommentResponseList]

type FeedRequest struct {
	Page PageRequest
}

type ImageResponseList []ImageResponse

type FeedResponse = CursorPage[ImageResponseList]

type UserImagesRequest struct {
	UserID int64
	Page   PageRequest
}

type UserImagesResponse = CursorPage[ImageResponseList]

type TaggedImagesRequest struct {
	UserID int64 `validate:"required"`
	Page   PageRequest
}

type TaggedImagesResponse = CursorPage[ImageResponseList]

type ExploreRequest struct {
	Page PageRequest
}

type ExploreResponse = CursorPage[ImageResponseList]

type SearchImagesRequest struct {
	Query string `validate:"required"`
	Page  PageRequest
}

type SearchImagesResponse = CursorPage[ImageResponseList]

type GetLikeRequest struct {
	ImageID int64
	Page    PageRequest
}

type GetCommentRequest struct {
	ImageID int64
	Page    PageRequest
}

type NotifyFollowerOnUploadRequest struct {
	UserID int64
	URL    string
}

type SyncImageToElasticsearchRequest struct {
	ID           int64
	UserID       int64
	Caption      string
	URL          string
	LikeCount    int
	CommentCount int
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    gorm.DeletedAt
}

type NotifyUserImageCommentedRequest struct {
	ImageID         int64
	CommenterUserID int64
}

type BatchUpdateImageCommentCountRequest struct {
	ImageIncreaseCommentCountList ImageIncreaseCommentCountList
}

type ImageIncreaseCommentCount struct {
	ImageID int64
	Count   int
}

type ImageIncreaseCommentCountList []ImageIncreaseCommentCount

type NotifyUserImageLikedRequest struct {
	ImageID     int64
	LikerUserID int64
}

type BatchUpdateImageLikeCountRequest struct {
	ImageIncreaseLikeCountList ImageIncreaseLikeCountList
}

type ImageIncreaseLikeCount struct {
	ImageID int64
	Count   int
}

type ImageIncreaseLikeCountList []ImageIncreaseLikeCount

type ImageUploadedEvent struct {
	ID           int64          `json:"id"`
	UserID       int64          `json:"user_id"`
	Caption      string         `json:"caption"`
	URL          string         `json:"url"`
	LikeCount    int            `json:"like_count"`
	CommentCount int            `json:"comment_count"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `json:"deleted_at"`
}

type ImageDocument struct {
	ID           int64          `json:"id"`
	UserID       int64          `json:"user_id"`
	Caption      string         `json:"caption"`
	URL          string         `json:"url"`
	LikeCount    int            `json:"like_count"`
	CommentCount int            `json:"comment_count"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `json:"deleted_at"`
}

type ImageLikedEvent struct {
	ID        int64          `json:"id"`
	UserID    int64          `json:"user_id"`
	ImageID   int64          `json:"image_id"`
	Count     int            `json:"count"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"deleted_at"`
}

type ImageCommentedEvent struct {
	ID        int64          `json:"id"`
	UserID    int64          `json:"user_id"`
	ImageID   int64          `json:"image_id"`
	Comment   string         `json:"comment"`
	Count     int            `json:"count"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"deleted_at"`
}

type ImageDeletedEvent struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}
