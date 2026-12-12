package converter

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
)

func DtoHashtagNamesToEntityHashtagList(names []string, hashtagList *entity.HashtagList) {
	for _, name := range names {
		*hashtagList = append(*hashtagList, entity.Hashtag{Name: name})
	}
}

func EntityImageListToDtoHashtagImagesResponse(imageList entity.ImageList, tag string, hasMore bool, lastCreatedAt time.Time, lastID int64, res *dto.HashtagImagesResponse) {
	imageResponseList := dto.ImageResponseList{}
	EntityImageListToDtoImageResponseList(imageList, &imageResponseList)

	res.Tag = tag
	res.CursorPage = dto.PageFrom(imageResponseList, hasMore, lastCreatedAt, lastID)
}
