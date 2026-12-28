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
	"github.com/Hidayathamir/golang-clean-architecture/pkg/pagination"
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

	cursor, _, err := req.Page.DecodeCursor()
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.UserStoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetByUserID")
	}

	limit := req.Page.NormalizedLimit()
	storyList := entity.StoryList{}
	err = u.StoryRepository.FindActiveByUserID(ctx, u.DB, &storyList, req.UserID, time.Now(), cursor.CreatedAt, cursor.ID, limit+1)
	if err != nil {
		return dto.UserStoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).GetByUserID")
	}
	storyList, nextCursor := pageStories(storyList, limit)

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

	return dto.UserStoriesResponse{Stories: res, NextCursor: nextCursor}, nil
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

func (u *StoryUsecaseImpl) List(ctx context.Context, req dto.ListStoriesRequest) (dto.StoriesResponse, error) {
	cursor, _, err := req.Page.DecodeCursor()
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).List")
	}

	userAuth := ctxuserauth.Get(ctx)
	if userAuth == nil {
		return dto.StoriesResponse{Groups: dto.StoryGroupList{}}, nil
	}

	now := time.Now()
	limit := req.Page.NormalizedLimit()
	latest := entity.StoryList{}
	err = u.StoryRepository.FindFeedAuthorsLatest(ctx, u.DB, &latest, userAuth.ID, now, cursor.CreatedAt, cursor.ID, limit+1)
	if err != nil {
		return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).List")
	}
	latest, nextCursor := pageStories(latest, limit)

	userIDs := make([]int64, 0, len(latest))
	for _, story := range latest {
		userIDs = append(userIDs, story.UserID)
	}

	storyList := entity.StoryList{}
	if len(userIDs) > 0 {
		err = u.StoryRepository.FindActivePreviews(ctx, u.DB, &storyList, userIDs, now, dto.StoryPreviewLimit+1)
		if err != nil {
			return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).List")
		}
	}

	res, err := u.groupByUser(ctx, userIDs, storyList)
	if err != nil {
		return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).List")
	}
	res.NextCursor = nextCursor

	return res, nil
}

// pageStories drops the extra story that was read to detect a further page and
// returns the cursor of that page.
func pageStories(storyList entity.StoryList, limit int) (entity.StoryList, string) {
	if len(storyList) <= limit {
		return storyList, ""
	}
	storyList = storyList[:limit]
	last := storyList[limit-1]
	return storyList, pagination.Encode(pagination.Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
}

// groupByUser collapses the flat, newest-first story list into one group per
// author while preserving that order, so the most recently posting author is
// first in the tray.
func (u *StoryUsecaseImpl) groupByUser(ctx context.Context, userIDs []int64, storyList entity.StoryList) (dto.StoriesResponse, error) {
	res := dto.StoriesResponse{Groups: dto.StoryGroupList{}}
	if len(storyList) == 0 {
		return res, nil
	}

	byUser := make(map[int64]entity.StoryList, len(userIDs))
	for _, story := range storyList {
		byUser[story.UserID] = append(byUser[story.UserID], story)
	}
	nextCursors := make(map[int64]string, len(userIDs))
	shown := entity.StoryList{}
	for _, userID := range userIDs {
		byUser[userID], nextCursors[userID] = pageStories(byUser[userID], dto.StoryPreviewLimit)
		shown = append(shown, byUser[userID]...)
	}

	seen, err := u.seenStoryIDs(ctx, ctxuserauth.Get(ctx), shown)
	if err != nil {
		return dto.StoriesResponse{}, errkit.AddFuncName(err, "storyusecase.(*StoryUsecaseImpl).groupByUser")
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

	for _, userID := range userIDs {
		if len(byUser[userID]) == 0 {
			continue
		}
		stories := dto.StoryResponseList{}
		converter.EntityStoryListToDtoStoryResponseList(byUser[userID], &stories)
		for i := range stories {
			_, stories[i].Seen = seen[stories[i].ID]
		}
		res.Groups = append(res.Groups, dto.StoryGroup{
			UserID:     userID,
			Username:   usernameByID[userID],
			Stories:    stories,
			NextCursor: nextCursors[userID],
		})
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
