package dto

type HashtagImagesRequest struct {
	Tag  string `validate:"required,max=100"`
	Page PageRequest
}

type HashtagImagesResponse struct {
	Tag string `json:"tag"`
	CursorPage[ImageResponseList]
}

type SyncImageHashtagsRequest struct {
	ImageID int64
	Caption string
}

type RemoveImageHashtagsRequest struct {
	ImageID int64
}
