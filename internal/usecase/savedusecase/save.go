package savedusecase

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
)

func (u *SavedUsecaseImpl) Save(ctx context.Context, req dto.SaveImageRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Save")
	}

	image := entity.Image{}
	err = u.ImageRepository.FindByID(ctx, u.DB, &image, req.ImageID)
	if err != nil {
		return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Save")
	}

	savedPost := entity.SavedPost{}
	converter.DtoSaveImageRequestToEntitySavedPost(ctx, req, &savedPost)

	err = u.SavedRepository.Create(ctx, u.DB, &savedPost)
	if errors.Is(err, repository.ErrAlreadyExists) {
		// Already saved: the unique constraint made the insert a no-op, which is
		// the desired idempotent result.
		return nil
	}
	if err != nil {
		return errkit.AddFuncName(err, "savedusecase.(*SavedUsecaseImpl).Save")
	}

	return nil
}
