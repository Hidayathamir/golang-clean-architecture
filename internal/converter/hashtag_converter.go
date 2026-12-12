package converter

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
)

// The reason DtoHashtagNamesToEntityHashtagList turns parsed tag names into the rows to is because
// upsert. Names are already normalized by pkg/hashtag.
func DtoHashtagNamesToEntityHashtagList(names []string, hashtagList *entity.HashtagList) {
	for _, name := range names {
		*hashtagList = append(*hashtagList, entity.Hashtag{Name: name})
	}
}

// The reason EntityImageListToDtoHashtagImagesResponse builds the tag page envelope. The is because
// cursor is taken from the last image, so pages stay ordered by post time.
func EntityImageListToDtoHashtagImagesResponse(imageList entity.ImageList, tag string, hasMore bool, lastCreatedAt time.Time, lastID int64, res *dto.HashtagImagesResponse) {
	imageResponseList := dto.ImageResponseList{}
	EntityImageListToDtoImageResponseList(imageList, &imageResponseList)

	res.Tag = tag
	res.CursorPage = dto.PageFrom(imageResponseList, hasMore, lastCreatedAt, lastID)
}
