package storyusecase

import (
	"context"
	"errors"
	"net/http"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/bucketname"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"gorm.io/gorm"
)

func (u *StoryUsecaseImpl) Delete(ctx context.Context, req dto.DeleteStoryRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Delete")
	}

	userAuth := ctxuserauth.Get(ctx)

	story := entity.Story{}
	err = u.StoryRepository.FindByID(ctx, u.DB, &story, req.ID)
	if err != nil {
		return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Delete")
	}

	if userAuth == nil || story.UserID != userAuth.ID {
		err := errors.New("only the owner may delete this story")
		err = errkit.SetCode(err, http.StatusForbidden)
		return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Delete")
	}

	// The row and its object go together: a storage failure rolls the soft
	// delete back, so deleting never leaks an object with no row pointing at it.
	err = u.DB.Transaction(func(tx *gorm.DB) error {
		err := u.StoryRepository.DeleteByID(ctx, tx, &story)
		if err != nil {
			return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Delete")
		}

		_, err = u.S3Client.DeleteObject(ctx, dto.S3DeleteObjectRequest{
			Bucket: bucketname.Image,
			Key:    s3key.KeyFromImageURL(u.Cfg.GetAWSBaseEndpoint(), story.ImageURL),
		})
		if err != nil {
			return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Delete")
		}

		return nil
	})
	if err != nil {
		return err
	}

	return nil
}
