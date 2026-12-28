package savedusecase

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/converter"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"gorm.io/gorm"
)

func (u *SavedUsecaseImpl) List(ctx context.Context, req dto.SavedPostsRequest) (dto.SavedPostsResponse, error) {
	userAuth := ctxuserauth.Get(ctx)

	cursor, hasCursor, err := req.Page.DecodeCursor()
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.SavedPostsResponse{}, errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).List")
	}

	var cursorCreatedAt time.Time
	var cursorID int64
	if hasCursor {
		cursorCreatedAt = cursor.CreatedAt
		cursorID = cursor.ID
	}

	limit := req.Page.NormalizedLimit()

	savedImageList := entity.SavedImageList{}
	err = u.SavedRepository.FindImagesByUserID(ctx, u.DB, &savedImageList, userAuth.ID, cursorCreatedAt, cursorID, limit+1)
	if err != nil {
		return dto.SavedPostsResponse{}, errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).List")
	}

	hasMore := len(savedImageList) > limit
	if hasMore {
		savedImageList = savedImageList[:limit]
	}

	res := dto.ImageResponseList{}
	converter.EntitySavedImageListToDtoImageResponseList(savedImageList, &res)

	err = u.MediaUsecase.SignReadURLs(ctx, res.URLs())
	if err != nil {
		return dto.SavedPostsResponse{}, errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).List")
	}

	var lastCreatedAt time.Time
	var lastID int64
	if len(savedImageList) > 0 {
		last := savedImageList[len(savedImageList)-1]
		lastCreatedAt = last.SavedAt
		lastID = last.SavedPostID
	}

	return dto.PageFrom(res, hasMore, lastCreatedAt, lastID), nil
}

func (u *SavedUsecaseImpl) Save(ctx context.Context, req dto.SaveImageRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Save")
	}

	savedPost := entity.SavedPost{}
	converter.DtoSaveImageRequestToEntitySavedPost(ctx, req, &savedPost)

	err = u.DB.Transaction(func(tx *gorm.DB) error {
		err := u.ImageRepository.FindByID(ctx, tx, &entity.Image{}, req.ImageID)
		if err != nil {
			return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Save")
		}

		err = u.SavedRepository.Create(ctx, tx, &savedPost)
		if err != nil {
			return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Save")
		}

		return nil
	})
	if errors.Is(err, repository.ErrAlreadyExists) {
		return nil
	}
	if err != nil {
		return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Save")
	}

	return nil
}

func (u *SavedUsecaseImpl) Unsave(ctx context.Context, req dto.UnsaveImageRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Unsave")
	}

	userAuth := ctxuserauth.Get(ctx)

	_, err = u.SavedRepository.DeleteByUserIDAndImageID(ctx, u.DB, userAuth.ID, req.ImageID)
	if err != nil {
		return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Unsave")
	}

	return nil
}
