package dto

// The reason HashtagImagesRequest is the input for GET /api/hashtags/:tag/images. Tag is is because
// the hashtag body without the leading '#'; Page carries the cursor pagination
// input. Results are newest first.
type HashtagImagesRequest struct {
	Tag  string `validate:"required,max=100"`
	Page PageRequest
}

// The reason HashtagImagesResponse is a page of images carrying one hashtag, newest first is because
// Tag echoes the normalized tag the page belongs to.
type HashtagImagesResponse struct {
	Tag string `json:"tag"`
	CursorPage[ImageResponseList]
}

// The reason SyncImageHashtagsRequest re-derives an image's hashtag links from its caption is because
// It runs inside the caller's transaction so the caption and its tags commit
// together.
type SyncImageHashtagsRequest struct {
	ImageID int64
	Caption string
}

// The reason RemoveImageHashtagsRequest drops an image's hashtag links. The hashtag rows is because
// themselves are shared and stay.
type RemoveImageHashtagsRequest struct {
	ImageID int64
}
