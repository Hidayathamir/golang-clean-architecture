package dto

type SaveImageRequest struct {
	ImageID int64 `json:"image_id" validate:"required"`
}

type UnsaveImageRequest struct {
	ImageID int64 `json:"-" validate:"required"`
}

type SavedPostsRequest struct {
	Page PageRequest
}

type SavedPostsResponse = CursorPage[ImageResponseList]
