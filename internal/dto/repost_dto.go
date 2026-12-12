package dto

// The reason RepostImageRequest is the input for POST /api/images/:imageId/_repost. The is because
// reposter comes from the auth context.
type RepostImageRequest struct {
	ImageID int64 `json:"-" validate:"required"`
}

// The reason UnrepostImageRequest is the input for DELETE /api/images/:imageId/_repost.
type UnrepostImageRequest struct {
	ImageID int64 `json:"-" validate:"required"`
}

// The reason RepostsRequest is the input for GET /api/users/:id/reposts. The target user is because
// comes from the path; Page carries the cursor pagination input.
type RepostsRequest struct {
	UserID int64
	Page   PageRequest
}

// The reason RepostsResponse is a page of a user's reposts: the original image plus the is because
// user who reposted it, newest repost first.
type RepostsResponse = CursorPage[ImageResponseList]
