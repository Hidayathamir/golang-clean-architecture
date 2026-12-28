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
	RepostedBy   *PublicUserResponse    `json:"reposted_by,omitempty"`
}

// TaggedUserResponse is one user tagged in an image, with the optional
// normalized position of the tag marker.
type TaggedUserResponse struct {
	UserID    int64    `json:"user_id"`
	Username  string   `json:"username"`
	Name      string   `json:"name"`
	AvatarURL string   `json:"avatar_url"`
	X         *float64 `json:"x"`
	Y         *float64 `json:"y"`
}

type TaggedUserResponseList []TaggedUserResponse

// AvatarURLs returns the avatar URL of each tagged user.
func (l TaggedUserResponseList) AvatarURLs() AvatarURLList {
	avatars := make(AvatarURLList, len(l))
	for i := range l {
		avatars[i] = AvatarURL{UserID: l[i].UserID, URL: &l[i].AvatarURL}
	}
	return avatars
}

// ImageTagInput is one tagged user in a create/update request. Coordinates are
// optional and normalized to 0..1 of the image bounds.
type ImageTagInput struct {
	UserID int64    `json:"user_id" validate:"required,gt=0"`
	X      *float64 `json:"x"       validate:"omitempty,min=0,max=1"`
	Y      *float64 `json:"y"       validate:"omitempty,min=0,max=1"`
}

type ImageTagInputList []ImageTagInput

// PresignUploadImageRequest is the JSON body for POST /api/images. It starts a
// client-side upload: the server returns a short-lived presigned S3 PUT URL
// instead of receiving the bytes itself.
//
// Size is the byte count the client intends to upload. When it is present the
// presigned PUT is signed for exactly that length and the cap is checked before
// the URL is minted; the object HEAD at confirm stays authoritative either way.
type PresignUploadImageRequest struct {
	Filename    string `json:"filename"     validate:"required"`
	ContentType string `json:"content_type" validate:"required"`
	Size        int64  `json:"size"         validate:"omitempty,min=1"`
}

// PresignUploadImageResponse tells the client where to upload. URL identifies
// the upload and is not readable: use the signed URL that confirmation returns.
type PresignUploadImageResponse struct {
	UploadURL     string            `json:"upload_url"`
	Key           string            `json:"key"`
	URL           string            `json:"url"`
	UploadHeaders map[string]string `json:"upload_headers"`
}

// ConfirmUploadImageRequest finalizes a client-side upload after the bytes have
// landed in S3. The key is the one returned by the presign step.
type ConfirmUploadImageRequest struct {
	Key           string            `json:"key"             validate:"required,max=1024"`
	Caption       string            `json:"caption"         validate:"omitempty,max=2200"`
	TaggedUserIDs []int64           `json:"tagged_user_ids" validate:"omitempty,max=50,dive,gt=0"`
	Tags          ImageTagInputList `json:"tags"            validate:"omitempty,max=50,dive"`
}

type LikeImageRequest struct {
	ImageID int64 `json:"image_id" validate:"required"`
}

// UnlikeImageRequest is the input for DELETE /api/images/:imageId/like. The
// liker comes from the auth context.
type UnlikeImageRequest struct {
	ImageID int64 `json:"-" validate:"required"`
}

// LikeCommentRequest is the input for POST /api/images/:imageId/comments/:commentId/like.
// Both ids come from the path; the liker comes from the auth context.
type LikeCommentRequest struct {
	ImageID   int64 `json:"-" validate:"required"`
	CommentID int64 `json:"-" validate:"required"`
}

// UnlikeCommentRequest is the input for DELETE /api/images/:imageId/comments/:commentId/like.
type UnlikeCommentRequest struct {
	ImageID   int64 `json:"-" validate:"required"`
	CommentID int64 `json:"-" validate:"required"`
}

// CommentLikeResponse reports the comment's like state after a like/unlike:
// total like_count plus whether the current user has liked it.
type CommentLikeResponse struct {
	LikeCount int  `json:"like_count"`
	Liked     bool `json:"liked"`
}

// DeleteImageCommentRequest is the input for
// DELETE /api/images/:imageId/comments/:commentId. Both ids come from the path;
// the caller (owner check) comes from the auth context.
type DeleteImageCommentRequest struct {
	ImageID   int64 `json:"-" validate:"required"`
	CommentID int64 `json:"-" validate:"required"`
}

type CommentImageRequest struct {
	ImageID         int64  `json:"image_id"          validate:"required,gt=0"`
	Comment         string `json:"comment"           validate:"required,max=2200"`
	ParentCommentID *int64 `json:"parent_comment_id" validate:"omitempty,gt=0"`
}

// UpdateImageCommentRequest is the input for
// PATCH /api/images/:imageId/comments/:commentId. Both ids come from the path;
// the owner check comes from the auth context.
type UpdateImageCommentRequest struct {
	ImageID   int64  `json:"-"       validate:"required"`
	CommentID int64  `json:"-"       validate:"required"`
	Comment   string `json:"comment" validate:"required,max=2200"`
}

type GetImageRequest struct {
	ID int64 `validate:"required"`
}

// DeleteImageRequest is the input for DELETE /api/images/:imageId. The caller
// (owner check) comes from the auth context.
type DeleteImageRequest struct {
	ID int64 `json:"-" validate:"required"`
}

// UpdateImageRequest is the input for PATCH /api/images/:imageId. The caller
// (owner check) comes from the auth context.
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

// LikesResponse is a page of an image's likes, newest first.
type LikesResponse = CursorPage[LikeResponseList]

// ReplyPreviewLimit is the number of replies shown under each listed comment.
const ReplyPreviewLimit = 10

// CommentResponse is a top-level comment with its oldest replies.
// RepliesNextCursor continues them through
// GET /api/images/:imageId/comments/:commentId/replies.
type CommentResponse struct {
	ID                int64                    `json:"id"`
	UserID            int64                    `json:"user_id"`
	ImageID           int64                    `json:"image_id"`
	ParentCommentID   *int64                   `json:"parent_comment_id"`
	Comment           string                   `json:"comment"`
	CreatedAt         time.Time                `json:"created_at"`
	UpdatedAt         time.Time                `json:"updated_at"`
	DeletedAt         gorm.DeletedAt           `json:"deleted_at"`
	Replies           CommentReplyResponseList `json:"replies"`
	ReplyCount        int64                    `json:"reply_count"`
	RepliesNextCursor string                   `json:"replies_next_cursor"`
	LikeCount         int                      `json:"like_count"`
	Liked             bool                     `json:"liked"`
}

type CommentResponseList []CommentResponse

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

// CommentsResponse is a page of an image's comments, newest first.
type CommentsResponse = CursorPage[CommentResponseList]

// FeedRequest is the input for GET /api/feed. The user is taken from auth
// context; Page carries the cursor pagination input.
type FeedRequest struct {
	Page PageRequest
}

type ImageResponseList []ImageResponse

// URLs returns a pointer to the media URL of each image.
func (l ImageResponseList) URLs() []*string {
	urls := make([]*string, len(l))
	for i := range l {
		urls[i] = &l[i].URL
	}
	return urls
}

// FeedResponse is the feed page: images from followed users, newest first.
type FeedResponse = CursorPage[ImageResponseList]

// UserImagesRequest is the input for GET /api/users/:id/images. The target user
// comes from the path; Page carries the cursor pagination input.
type UserImagesRequest struct {
	UserID int64
	Page   PageRequest
}

// UserImagesResponse is the user's post grid page, newest first.
type UserImagesResponse = CursorPage[ImageResponseList]

// TaggedImagesRequest is the input for GET /api/users/:id/tagged. The target
// user comes from the path; Page carries the cursor pagination input.
type TaggedImagesRequest struct {
	UserID int64 `validate:"required"`
	Page   PageRequest
}

// TaggedImagesResponse is the photos the user is tagged in, newest first.
type TaggedImagesResponse = CursorPage[ImageResponseList]

// ExploreRequest is the input for GET /api/explore. Page carries the cursor
// pagination input; discovery order is newest first.
type ExploreRequest struct {
	Page PageRequest
}

// ExploreResponse is a page of discovered posts, newest first.
type ExploreResponse = CursorPage[ImageResponseList]

// SearchImagesRequest is the input for GET /api/images/_search. Query is the
// caption text to match; Page carries the cursor pagination input. Results are
// ordered by relevance, then newest first.
type SearchImagesRequest struct {
	Query string `validate:"required"`
	Page  PageRequest
}

// SearchImagesResponse is a page of caption-matched posts.
type SearchImagesResponse = CursorPage[ImageResponseList]

type GetLikeRequest struct {
	ImageID int64
	Page    PageRequest
}

type GetCommentRequest struct {
	ImageID int64
	Page    PageRequest
}

// GetCommentRepliesRequest is the input for
// GET /api/images/:imageId/comments/:commentId/replies.
type GetCommentRepliesRequest struct {
	ImageID   int64 `validate:"required,gt=0"`
	CommentID int64 `validate:"required,gt=0"`
	Page      PageRequest
}

// CommentRepliesResponse is a page of the replies to one comment, oldest first.
type CommentRepliesResponse = CursorPage[CommentReplyResponseList]

type NotifyFollowerOnUploadRequest struct {
	UserID      int64
	ImageID     int64
	URL         string
	RecipientID int64
}

type SyncImageToElasticsearchRequest struct {
	ID int64
}

type NotifyUserImageCommentedRequest struct {
	ImageID         int64
	CommenterUserID int64
	Count           int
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
	Count       int
}

type BatchUpdateImageLikeCountRequest struct {
	ImageIncreaseLikeCountList ImageIncreaseLikeCountList
}

type ImageIncreaseLikeCount struct {
	ImageID int64
	Count   int
}

type ImageIncreaseLikeCountList []ImageIncreaseLikeCount

// ImageUploadedEvent announces a new image. RecipientID is set only when the
// event repairs the notification of one follower.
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
	RecipientID  int64          `json:"recipient_id,omitempty"`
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

type ImageUpdatedEvent struct {
	ID int64 `json:"id"`
}

type ImageDeletedEvent struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}
