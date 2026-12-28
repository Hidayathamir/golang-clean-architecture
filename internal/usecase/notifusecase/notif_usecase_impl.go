package notifusecase

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/converter"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxtx"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/pagination"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
)

// createAndPush persists the notification then best-effort pushes it to any
// live connection. Self-actions are dropped here so every call site gets the
// rule for free.
func (u *NotifUsecaseImpl) createAndPush(ctx context.Context, req dto.NotifyRequest) error {
	if req.ActorID == req.UserID {
		return nil
	}
	notification := entity.Notification{}
	notification.UserID = req.UserID
	notification.ActorID = req.ActorID
	notification.Type = req.Type
	notification.ImageID = req.ImageID
	if !notification.IsValid() {
		err := errors.New("unknown notification type")
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).createAndPush")
	}
	err := u.NotificationRepository.Create(ctx, ctxtx.DB(ctx, u.DB), &notification)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).createAndPush")
	}
	actor := entity.User{}
	err = u.UserRepository.FindByID(ctx, ctxtx.DB(ctx, u.DB), &actor, req.ActorID)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).createAndPush")
	}
	res := dto.NotificationResponse{}
	res.ID = notification.ID
	res.ActorID = notification.ActorID
	res.ActorName = actor.Name
	res.Type = notification.Type
	res.ImageID = notification.ImageID
	res.IsRead = notification.IsRead
	res.CreatedAt = notification.CreatedAt
	ctxtx.AfterCommit(ctx, func() {
		if err := u.NotifNotificationPublisher.Publish(ctx, notification.UserID, res); err != nil {
			// The reason a post-commit push failure must never surface is because
			// the row is durable; returning the error would redeliver under a new
			// dedupe scope and duplicate the row. Log-only per decision \u00a77 Q3.
			logkit.Logger.WithContext(ctx).WithError(err).WithField("notification_id", notification.ID).WithField("user_id", notification.UserID).Error("notification publish failed after commit")
			return
		}
		logkit.Logger.WithContext(ctx).Debug("notification published")
	})
	return nil
}

func (u *NotifUsecaseImpl) List(ctx context.Context, req dto.NotificationsRequest) (dto.NotificationsResponse, error) {
	userAuth := ctxuserauth.Get(ctx)
	cursor, hasCursor, err := req.Page.DecodeCursor()
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return dto.NotificationsResponse{}, errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).List")
	}
	var cursorCreatedAt time.Time
	var cursorID int64
	if hasCursor {
		cursorCreatedAt = cursor.CreatedAt
		cursorID = cursor.ID
	}
	limit := req.Page.NormalizedLimit()
	notificationList := entity.NotificationList{}
	err = u.NotificationRepository.FindByUserID(ctx, u.DB, &notificationList, userAuth.ID, cursorCreatedAt, cursorID, limit+1)
	if err != nil {
		return dto.NotificationsResponse{}, errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).List")
	}
	res := dto.NotificationResponseList{}
	converter.EntityNotificationListToDtoNotificationResponseList(notificationList, &res)

	if u.ImageRepository != nil {
		pullRes, pullErr := u.pullCelebrityItems(ctx, userAuth.ID, cursorCreatedAt, cursorID, limit+1)
		if pullErr != nil {
			return dto.NotificationsResponse{}, errkit.AddFuncName(pullErr, "notifusecase.(*NotifUsecaseImpl).List")
		}
		res = append(res, pullRes...)
		sort.SliceStable(res, func(i, j int) bool {
			if !res[i].CreatedAt.Equal(res[j].CreatedAt) {
				return res[i].CreatedAt.After(res[j].CreatedAt)
			}
			if res[i].ID < 0 && res[j].ID < 0 {
				// The reason pulled items compare in reverse is because their ids are negated image ids, and the query pages images by descending image id.
				return res[i].ID < res[j].ID
			}
			return res[i].ID > res[j].ID
		})
	}

	hasMore := len(res) > limit
	if hasMore {
		res = res[:limit]
	}
	err = u.attachActorNames(ctx, &res)
	if err != nil {
		return dto.NotificationsResponse{}, errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).List")
	}
	page := dto.NotificationsResponse{Data: res}
	if hasMore && len(res) > 0 {
		last := res[len(res)-1]
		page.NextCursor = pagination.Encode(pagination.Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return page, nil
}

// pullCelebrityItems builds synthetic notification items for recent posts by
// followed celebrity authors. Negative ids mark pull items; is_read compares
// the post time to the user watermark.
func (u *NotifUsecaseImpl) pullCelebrityItems(ctx context.Context, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) (dto.NotificationResponseList, error) {
	watermark, err := u.loadPullWatermark(ctx, userID)
	if err != nil {
		return nil, err
	}
	imageList := entity.ImageList{}
	err = u.ImageRepository.FindCelebrityPostsForFollower(ctx, u.DB, &imageList, userID, u.celebrityThreshold(), u.pullWindowStart(), cursorCreatedAt, cursorID, limit)
	if err != nil {
		return nil, err
	}
	res := make(dto.NotificationResponseList, 0, len(imageList))
	for i := range imageList {
		res = append(res, dto.NotificationResponse{
			ID:        -imageList[i].ID,
			ActorID:   imageList[i].UserID,
			Type:      entity.NotificationTypeNewPost,
			ImageID:   imageList[i].ID,
			IsRead:    !imageList[i].CreatedAt.After(watermark),
			CreatedAt: imageList[i].CreatedAt,
		})
	}
	return res, nil
}

// loadPullWatermark reads the user pull watermark; a missing value is the
// zero time, meaning every in-window celebrity post is unread.
func (u *NotifUsecaseImpl) loadPullWatermark(ctx context.Context, userID int64) (time.Time, error) {
	user := entity.User{}
	err := u.UserRepository.FindByID(ctx, u.DB, &user, userID)
	if err != nil {
		return time.Time{}, err
	}
	if user.NotificationPullSeenAt != nil {
		return *user.NotificationPullSeenAt, nil
	}
	return time.Time{}, nil
}

func (u *NotifUsecaseImpl) celebrityThreshold() int64 {
	if u.Config == nil {
		return 10000
	}
	return u.Config.GetNotificationsCelebrityFollowerThreshold()
}

func (u *NotifUsecaseImpl) pullWindowStart() time.Time {
	days := 30
	if u.Config != nil {
		days = u.Config.GetNotificationsCelebrityRecentDays()
	}
	return time.Now().UTC().AddDate(0, 0, -days)
}

// attachActorNames batch-loads the distinct actors so the list is one extra
// query regardless of page size.
func (u *NotifUsecaseImpl) attachActorNames(ctx context.Context, res *dto.NotificationResponseList) error {
	seen := map[int64]struct{}{}
	ids := make([]int64, 0, len(*res))
	for i := range *res {
		actorID := (*res)[i].ActorID
		if _, ok := seen[actorID]; ok {
			continue
		}
		seen[actorID] = struct{}{}
		ids = append(ids, actorID)
	}
	if len(ids) == 0 {
		return nil
	}
	userList := entity.UserList{}
	err := u.UserRepository.FindByIDs(ctx, u.DB, &userList, ids)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).attachActorNames")
	}
	nameByID := make(map[int64]string, len(userList))
	for i := range userList {
		nameByID[userList[i].ID] = userList[i].Name
	}
	for i := range *res {
		(*res)[i].ActorName = nameByID[(*res)[i].ActorID]
	}
	return nil
}

func (u *NotifUsecaseImpl) MarkRead(ctx context.Context, req dto.MarkNotificationReadRequest) error {
	err := validatorkit.Validate.Struct(&req)
	if err != nil {
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).MarkRead")
	}
	userAuth := ctxuserauth.Get(ctx)
	if req.NotificationID < 0 {
		if u.ImageRepository == nil {
			err := errors.New("notification not found")
			err = errkit.SetCode(err, http.StatusNotFound)
			return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).MarkRead")
		}
		image := entity.Image{}
		err = u.ImageRepository.FindCelebrityPostForFollower(ctx, u.DB, &image, userAuth.ID, u.celebrityThreshold(), u.pullWindowStart(), -req.NotificationID)
		if err != nil {
			return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).MarkRead")
		}
		err = u.UserRepository.SetNotificationPullSeenAtByID(ctx, u.DB, userAuth.ID, image.CreatedAt)
		if err != nil {
			return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).MarkRead")
		}
		return nil
	}
	affected, err := u.NotificationRepository.MarkReadByID(ctx, u.DB, userAuth.ID, req.NotificationID)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).MarkRead")
	}
	if affected == 0 {
		err := errors.New("notification not found")
		err = errkit.SetCode(err, http.StatusNotFound)
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).MarkRead")
	}
	return nil
}

func (u *NotifUsecaseImpl) MarkAllRead(ctx context.Context) error {
	userAuth := ctxuserauth.Get(ctx)
	_, err := u.NotificationRepository.MarkAllReadByUserID(ctx, u.DB, userAuth.ID)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).MarkAllRead")
	}
	if u.UserRepository != nil {
		err = u.UserRepository.SetNotificationPullSeenAtByID(ctx, u.DB, userAuth.ID, time.Now().UTC())
		if err != nil {
			return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).MarkAllRead")
		}
	}
	return nil
}

func (u *NotifUsecaseImpl) CountUnread(ctx context.Context) (dto.UnreadCountResponse, error) {
	userAuth := ctxuserauth.Get(ctx)
	count, err := u.NotificationRepository.CountUnreadByUserID(ctx, u.DB, userAuth.ID)
	if err != nil {
		return dto.UnreadCountResponse{}, errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).CountUnread")
	}
	if u.ImageRepository != nil {
		watermark, err := u.loadPullWatermark(ctx, userAuth.ID)
		if err != nil {
			return dto.UnreadCountResponse{}, errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).CountUnread")
		}
		since := u.pullWindowStart()
		if watermark.After(since) {
			since = watermark
		}
		pullCount, err := u.ImageRepository.CountUnseenCelebrityPostsForFollower(ctx, u.DB, userAuth.ID, u.celebrityThreshold(), since)
		if err != nil {
			return dto.UnreadCountResponse{}, errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).CountUnread")
		}
		count += pullCount
	}
	return dto.UnreadCountResponse{UnreadCount: count}, nil
}

func (u *NotifUsecaseImpl) Notify(ctx context.Context, req dto.NotifyRequest) error {
	err := u.createAndPush(ctx, req)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).Notify")
	}
	return nil
}

func (u *NotifUsecaseImpl) SyncMentions(ctx context.Context, req dto.SyncNotificationMentionsRequest) error {
	switch req.SourceType {
	case entity.NotificationSourceImage, entity.NotificationSourceComment:
	default:
		err := errors.New("unknown mention source type")
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncMentions")
	}

	desired := mentionedUserIDs(req.UserIDs, req.ActorID)

	existing, err := u.NotificationRepository.FindMentionedUserIDsBySource(ctx, ctxtx.DB(ctx, u.DB), req.SourceType, req.SourceID)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncMentions")
	}

	err = u.NotificationRepository.DeleteMentionsExceptUsers(ctx, ctxtx.DB(ctx, u.DB), req.SourceType, req.SourceID, desired)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncMentions")
	}

	toAdd := difference(desired, existing)
	if len(toAdd) == 0 {
		return nil
	}

	actor := entity.User{}
	err = u.UserRepository.FindByID(ctx, ctxtx.DB(ctx, u.DB), &actor, req.ActorID)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncMentions")
	}

	for _, userID := range toAdd {
		notification := entity.Notification{
			UserID:     userID,
			ActorID:    req.ActorID,
			Type:       entity.NotificationTypeMention,
			ImageID:    req.ImageID,
			SourceType: req.SourceType,
			SourceID:   req.SourceID,
		}
		inserted, err := u.NotificationRepository.CreateMentionIfAbsent(ctx, ctxtx.DB(ctx, u.DB), &notification)
		if err != nil {
			return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncMentions")
		}
		if !inserted {
			continue
		}

		res := dto.NotificationResponse{
			ID:        notification.ID,
			ActorID:   notification.ActorID,
			ActorName: actor.Name,
			Type:      notification.Type,
			ImageID:   notification.ImageID,
			IsRead:    notification.IsRead,
			CreatedAt: notification.CreatedAt,
		}
		ctxtx.AfterCommit(ctx, func() {
			if err := u.NotifNotificationPublisher.Publish(ctx, notification.UserID, res); err != nil {
				// The reason this publish failure is log-only is because it follows
				// the same post-commit rule as createAndPush.
				logkit.Logger.WithContext(ctx).WithError(err).WithField("notification_id", notification.ID).WithField("user_id", notification.UserID).Error("mention notification publish failed after commit")
				return
			}
			logkit.Logger.WithContext(ctx).Debug("mention notification published")
		})
	}

	return nil
}

// mentionedUserIDs drops empty, self and repeated targets while keeping the
// first-seen order.
func mentionedUserIDs(userIDs []int64, actorID int64) []int64 {
	result := make([]int64, 0, len(userIDs))
	seen := make(map[int64]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if userID == 0 || userID == actorID {
			continue
		}
		if _, exists := seen[userID]; exists {
			continue
		}
		seen[userID] = struct{}{}
		result = append(result, userID)
	}
	return result
}

// difference returns the values in want that are not present in have.
func difference(want []int64, have []int64) []int64 {
	haveSet := make(map[int64]struct{}, len(have))
	for _, value := range have {
		haveSet[value] = struct{}{}
	}

	result := make([]int64, 0, len(want))
	for _, value := range want {
		if _, exists := haveSet[value]; exists {
			continue
		}
		result = append(result, value)
	}
	return result
}

// SyncTags makes the tag notification set for an image match the resolved
// user ids: newly tagged users get one notification and users no longer tagged
// lose theirs. An empty set clears the image's tag notifications, which is how
// a delete path removes them.
func (u *NotifUsecaseImpl) SyncTags(ctx context.Context, req dto.SyncNotificationTagsRequest) error {
	if req.ImageID <= 0 {
		err := errors.New("image id is required")
		err = errkit.SetCode(err, http.StatusBadRequest)
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncTags")
	}

	desired := mentionedUserIDs(req.UserIDs, req.ActorID)

	existing, err := u.NotificationRepository.FindTaggedUserIDsByImageID(ctx, ctxtx.DB(ctx, u.DB), req.ImageID)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncTags")
	}

	err = u.NotificationRepository.DeleteTagsExceptUsers(ctx, ctxtx.DB(ctx, u.DB), req.ImageID, desired)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncTags")
	}

	toAdd := difference(desired, existing)
	if len(toAdd) == 0 {
		return nil
	}

	actor := entity.User{}
	err = u.UserRepository.FindByID(ctx, ctxtx.DB(ctx, u.DB), &actor, req.ActorID)
	if err != nil {
		return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncTags")
	}

	for _, userID := range toAdd {
		notification := entity.Notification{
			UserID:  userID,
			ActorID: req.ActorID,
			Type:    entity.NotificationTypeTag,
			ImageID: req.ImageID,
		}
		inserted, err := u.NotificationRepository.CreateTagIfAbsent(ctx, ctxtx.DB(ctx, u.DB), &notification)
		if err != nil {
			return errkit.AddFuncName(err, "notifusecase.(*NotifUsecaseImpl).SyncTags")
		}
		if !inserted {
			continue
		}

		res := dto.NotificationResponse{
			ID:        notification.ID,
			ActorID:   notification.ActorID,
			ActorName: actor.Name,
			Type:      notification.Type,
			ImageID:   notification.ImageID,
			IsRead:    notification.IsRead,
			CreatedAt: notification.CreatedAt,
		}
		ctxtx.AfterCommit(ctx, func() {
			if err := u.NotifNotificationPublisher.Publish(ctx, notification.UserID, res); err != nil {
				// The reason this publish failure is log-only is because it follows
				// the same post-commit rule as createAndPush.
				logkit.Logger.WithContext(ctx).WithError(err).WithField("notification_id", notification.ID).WithField("user_id", notification.UserID).Error("tag notification publish failed after commit")
				return
			}
			logkit.Logger.WithContext(ctx).Debug("tag notification published")
		})
	}

	return nil
}
