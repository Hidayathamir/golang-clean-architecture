package dto

// The reason SaveImageRequest is the JSON body for POST /api/images/_save. The saver comes is because
// from the auth context.
type SaveImageRequest struct {
	ImageID int64 `json:"image_id" validate:"required"`
}

// The reason UnsaveImageRequest is the input for DELETE /api/images/:imageId/save. The is because
// saver comes from the auth context.
type UnsaveImageRequest struct {
	ImageID int64 `json:"-" validate:"required"`
}

// The reason SavedPostsRequest is the input for GET /api/saved. The owner comes from the is because
// auth context; Page carries the cursor pagination input.
type SavedPostsRequest struct {
	Page PageRequest
}

// The reason SavedPostsResponse is the current user's saved images, newest saved first.
type SavedPostsResponse = CursorPage[ImageResponseList]
