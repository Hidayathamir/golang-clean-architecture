package storyusecase

import (
	"context"
	"net/http"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/converter"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
)

func (u *StoryUsecaseImpl) GetByUserID(ctx context.Context, req dto.GetUserStoriesRequest) (dto.UserStoriesResponse, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.UserStoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetByUserID")
	}

	storyList := entity.StoryList{}
	err = u.StoryRepository.FindActiveByUserID(ctx, u.DB, &storyList, req.UserID, time.Now())
	if err != nil {
		return dto.UserStoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetByUserID")
	}

	res := dto.StoryResponseList{}
	converter.EntityStoryListToDtoStoryResponseList(storyList, &res)

	seen, err := u.seenStoryIDs(ctx, ctxuserauth.Get(ctx), storyList)
	if err != nil {
		return dto.UserStoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetByUserID")
	}
	for i := range res {
		_, res[i].Seen = seen[res[i].ID]
	}

	return dto.UserStoriesResponse{Stories: res}, nil
}
