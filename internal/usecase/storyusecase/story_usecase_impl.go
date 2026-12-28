package storyusecase

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/converter"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"gorm.io/gorm"
)

// storyTTL is how long a story stays visible; Instagram-style stories expire
// after a day.
const storyTTL = 24 * time.Hour

func (u *StoryUsecaseImpl) Create(ctx context.Context, req dto.CreateStoryRequest) (dto.StoryResponse, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}

	userAuth := ctxuserauth.Get(ctx)
	if userAuth == nil || userAuth.ID <= 0 {
		err := errors.New("unauthenticated")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}

	if !s3key.OwnedBy(req.Key, userAuth.ID) {
		err := errors.New("upload key does not belong to the authenticated user")
		err = errkit.SetCode(err, http.StatusForbidden)
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}

	exists, err := u.StoryStorage.ObjectExists(ctx, dto.S3ObjectExistsRequest(req))
	if err != nil {
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}
	if !exists.Exists {
		err = errkit.SetCode(errors.New("upload not found in storage"), http.StatusBadRequest)
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}
	if exists.Size > u.Cfg.GetEffectiveImageMaxUploadBytes() {
		err := errors.New("uploaded object exceeds the maximum size")
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}
	if !exists.ValidImage {
		err := errors.New("uploaded file is not a valid image of its declared type")
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}

	story := entity.Story{
		UserID:    userAuth.ID,
		ImageURL:  s3key.ImageURL(u.Cfg.GetAWSBrowserEndpoint(), req.Key),
		ExpiresAt: time.Now().Add(storyTTL),
	}

	err = u.StoryRepository.Create(ctx, u.DB, &story)
	if err != nil {
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}

	res := dto.StoryResponse{}
	converter.EntityStoryToDtoStoryResponse(story, &res)

	err = u.MediaUsecase.SignReadURLs(ctx, []*string{&res.ImageURL})
	if err != nil {
		return dto.StoryResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Create")
	}
	res.Seen = true

	return res, nil
}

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

	err = u.DB.Transaction(func(tx *gorm.DB) error {
		err := u.StoryRepository.DeleteByID(ctx, tx, &story)
		if err != nil {
			return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).Delete")
		}

		err = u.ImageProducer.SendImageDeleted(ctx, tx, &dto.ImageDeletedEvent{ID: -story.ID, URL: story.ImageURL})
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

	err = u.MediaUsecase.SignReadURLs(ctx, res.URLs())
	if err != nil {
		return dto.UserStoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetByUserID")
	}

	seen, err := u.seenStoryIDs(ctx, ctxuserauth.Get(ctx), storyList)
	if err != nil {
		return dto.UserStoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetByUserID")
	}
	for i := range res {
		_, res[i].Seen = seen[res[i].ID]
	}

	return dto.UserStoriesResponse{Stories: res}, nil
}

func (u *StoryUsecaseImpl) GetViewers(ctx context.Context, req dto.StoryViewersRequest) (dto.StoryViewersResponse, error) {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.StoryViewersResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetViewers")
	}

	userAuth := ctxuserauth.Get(ctx)
	if userAuth == nil {
		err := errors.New("unauthenticated")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return dto.StoryViewersResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetViewers")
	}

	cursor, hasCursor, err := req.Page.DecodeCursor()
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.StoryViewersResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetViewers")
	}

	story := entity.Story{}
	err = u.StoryRepository.FindByID(ctx, u.DB, &story, req.StoryID)
	if err != nil {
		return dto.StoryViewersResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetViewers")
	}
	if story.UserID != userAuth.ID {
		err := errors.New("only the owner may list viewers of this story")
		err = errkit.SetCode(err, http.StatusForbidden)
		return dto.StoryViewersResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetViewers")
	}

	var cursorCreatedAt time.Time
	var cursorID int64
	if hasCursor {
		cursorCreatedAt = cursor.CreatedAt
		cursorID = cursor.ID
	}

	limit := req.Page.NormalizedLimit()
	storyViewerList := entity.StoryViewerList{}
	err = u.StoryViewRepository.FindViewersByStoryID(ctx, u.DB, &storyViewerList, story.ID, cursorCreatedAt, cursorID, limit+1)
	if err != nil {
		return dto.StoryViewersResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetViewers")
	}

	hasMore := len(storyViewerList) > limit
	if hasMore {
		storyViewerList = storyViewerList[:limit]
	}

	res := dto.StoryViewerResponseList{}
	converter.EntityStoryViewerListToDtoStoryViewerResponseList(storyViewerList, &res)

	err = u.MediaUsecase.SignAvatarURLs(ctx, res.AvatarURLs())
	if err != nil {
		return dto.StoryViewersResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetViewers")
	}

	var lastCreatedAt time.Time
	var lastID int64
	if len(storyViewerList) > 0 {
		last := storyViewerList[len(storyViewerList)-1]
		lastCreatedAt = last.SeenAt
		lastID = last.StoryViewID
	}
	return dto.PageFrom(res, hasMore, lastCreatedAt, lastID), nil
}

func (u *StoryUsecaseImpl) List(ctx context.Context) (dto.StoriesResponse, error) {
	userAuth := ctxuserauth.Get(ctx)
	if userAuth == nil {
		return u.groupByUser(ctx, entity.StoryList{})
	}

	storyList := entity.StoryList{}
	err := u.StoryRepository.FindActiveFeedByFollowerID(ctx, u.DB, &storyList, userAuth.ID, time.Now())
	if err != nil {
		return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).List")
	}

	return u.groupByUser(ctx, storyList)
}

// groupByUser collapses the flat, newest-first story list into one group per
// author while preserving that order, so the most recently posting author is
// first in the tray.
func (u *StoryUsecaseImpl) groupByUser(ctx context.Context, storyList entity.StoryList) (dto.StoriesResponse, error) {
	res := dto.StoriesResponse{Groups: dto.StoryGroupList{}}
	if len(storyList) == 0 {
		return res, nil
	}

	seen, err := u.seenStoryIDs(ctx, ctxuserauth.Get(ctx), storyList)
	if err != nil {
		return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).groupByUser")
	}

	userIDs := []int64{}
	seenUserID := map[int64]struct{}{}
	for _, story := range storyList {
		if _, ok := seenUserID[story.UserID]; ok {
			continue
		}
		seenUserID[story.UserID] = struct{}{}
		userIDs = append(userIDs, story.UserID)
	}

	userList := entity.UserList{}
	err = u.UserRepository.FindByIDs(ctx, u.DB, &userList, userIDs)
	if err != nil {
		return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).groupByUser")
	}

	usernameByID := map[int64]string{}
	for _, user := range userList {
		usernameByID[user.ID] = user.Username
	}

	groupIndexByID := map[int64]int{}
	for _, story := range storyList {
		groupIndex, ok := groupIndexByID[story.UserID]
		if !ok {
			res.Groups = append(res.Groups, dto.StoryGroup{
				UserID:   story.UserID,
				Username: usernameByID[story.UserID],
			})
			groupIndex = len(res.Groups) - 1
			groupIndexByID[story.UserID] = groupIndex
		}

		storyRes := dto.StoryResponse{}
		converter.EntityStoryToDtoStoryResponse(story, &storyRes)
		_, storyRes.Seen = seen[story.ID]
		res.Groups[groupIndex].Stories = append(res.Groups[groupIndex].Stories, storyRes)
	}

	urls := []*string{}
	for _, group := range res.Groups {
		urls = append(urls, group.Stories.URLs()...)
	}
	err = u.MediaUsecase.SignReadURLs(ctx, urls)
	if err != nil {
		return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).groupByUser")
	}

	return res, nil
}

func (u *StoryUsecaseImpl) MarkSeen(ctx context.Context, req dto.MarkStorySeenRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).MarkSeen")
	}

	userAuth := ctxuserauth.Get(ctx)
	if userAuth == nil {
		err := errors.New("unauthenticated")
		err = errkit.SetCode(err, http.StatusUnauthorized)
		return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).MarkSeen")
	}

	story := entity.Story{}
	err = u.StoryRepository.FindByID(ctx, u.DB, &story, req.ID)
	if err != nil {
		return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).MarkSeen")
	}

	if story.UserID == userAuth.ID {
		return nil
	}

	if !story.ExpiresAt.After(time.Now()) {
		err := errors.New("story is no longer active")
		err = errkit.SetCode(err, http.StatusNotFound)
		return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).MarkSeen")
	}

	storyView := entity.StoryView{
		StoryID:      story.ID,
		ViewerUserID: userAuth.ID,
	}
	_, err = u.StoryViewRepository.CreateIfAbsent(ctx, u.DB, &storyView)
	if err != nil {
		return errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).MarkSeen")
	}
	return nil
}

func (u *StoryUsecaseImpl) seenStoryIDs(ctx context.Context, viewer *dto.UserAuth, storyList entity.StoryList) (map[int64]struct{}, error) {
	seen := make(map[int64]struct{}, len(storyList))
	if viewer == nil || len(storyList) == 0 {
		return seen, nil
	}

	storyIDs := make([]int64, 0, len(storyList))
	for i := range storyList {
		if storyList[i].UserID == viewer.ID {
			seen[storyList[i].ID] = struct{}{}
			continue
		}
		storyIDs = append(storyIDs, storyList[i].ID)
	}
	if len(storyIDs) == 0 {
		return seen, nil
	}

	seenStoryIDs, err := u.StoryViewRepository.FindSeenStoryIDsByViewerID(ctx, u.DB, storyIDs, viewer.ID)
	if err != nil {
		return nil, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).seenStoryIDs")
	}
	for _, storyID := range seenStoryIDs {
		seen[storyID] = struct{}{}
	}
	return seen, nil
}
