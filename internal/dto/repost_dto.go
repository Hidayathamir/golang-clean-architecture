package dto

type RepostImageRequest struct {
	ImageID int64 `json:"-" validate:"required"`
}

type UnrepostImageRequest struct {
	ImageID int64 `json:"-" validate:"required"`
}

type RepostsRequest struct {
	UserID int64
	Page   PageRequest
}

type RepostsResponse = CursorPage[ImageResponseList]
