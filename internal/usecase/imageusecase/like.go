package imageusecase

import (
	"context"
	"errors"
	"net/http"

	"github.com/Hidayathamir/golang-clean-architecture/internal/converter"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"gorm.io/gorm"
)

func (u *ImageUsecaseImpl) Like(ctx context.Context, req dto.LikeImageRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "imageusecase.(*ImageUsecaseImpl).Like")
	}

	like := entity.Like{}
	converter.DtoLikeImageRequestToEntityLike(ctx, req, &like)

	event := dto.ImageLikedEvent{}
	converter.EntityLikeToDtoImageLikedEvent(like, &event)

	err = u.DB.Transaction(func(tx *gorm.DB) error {
		err := u.LikeRepository.Create(ctx, tx, &like)
		if errors.Is(err, repository.ErrAlreadyExists) {
			// Already liked: nothing was inserted, so publishing the counter
			// event would inflate like_count a second time for one edge.
			return nil
		}
		if err != nil {
			return errkit.AddFuncName(err, "imageusecase.(*ImageUsecaseImpl).Like")
		}

		err = u.ImageProducer.SendImageLiked(ctx, tx, &event)
		if err != nil {
			return errkit.AddFuncName(err, "imageusecase.(*ImageUsecaseImpl).Like")
		}

		return nil
	})
	if err != nil {
		return err
	}

	return nil
}
