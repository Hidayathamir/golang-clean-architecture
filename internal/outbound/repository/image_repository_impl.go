package repository

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/column"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *ImageRepositoryImpl) RetireUnusedObject(ctx context.Context, db *gorm.DB, key string) (bool, error) {
	// The reason the owner's avatar is checked is because a user can keep a picture as avatar after deleting its post.
	avatar := db.WithContext(ctx).Table(table.User).Select("1").
		Where(column.ID.Eq(s3key.OwnerID(key))).
		Where(column.DeletedAt.IsNull()).
		Where("media_object_key("+column.AvatarURL.Str()+") = ?", key)
	result := db.WithContext(ctx).Table(table.MediaObject).
		Where(column.ObjectKey.Eq(key)).Where(column.LiveRefs.Eq(0)).
		Where("NOT EXISTS (?)", avatar).
		Update(column.Retired.Str(), true)
	if result.Error != nil {
		return false, errkit.AddFuncName(result.Error, "repository.(*ImageRepositoryImpl).RetireUnusedObject")
	}
	return result.RowsAffected == 1, nil
}

// retiredUploadAsConflict maps the media reference trigger's rejection of a
// deleted upload to 409, and returns every other error unchanged.
func retiredUploadAsConflict(err error) error {
	var stateErr interface{ SQLState() string }
	if errors.As(err, &stateErr) && stateErr.SQLState() == "P0001" {
		err = errkit.SetMessage(err, "upload was already deleted, request a new upload")
		return errkit.SetCode(err, http.StatusConflict)
	}
	return err
}

func (r *ImageRepositoryImpl) Create(ctx context.Context, db *gorm.DB, image *entity.Image) error {
	err := db.WithContext(ctx).Create(image).Error
	if err != nil {
		err = retiredUploadAsConflict(err)
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).Create")
	}
	return nil
}

func (r *ImageRepositoryImpl) FindByID(ctx context.Context, db *gorm.DB, image *entity.Image, id int64) error {
	query := db.WithContext(ctx)
	// The reason only transactions lock the row is because a check must hold until the write commits, while a plain read must not wait for writers.
	if _, inTransaction := db.Statement.ConnPool.(gorm.TxCommitter); inTransaction {
		query = query.Clauses(clause.Locking{Strength: "NO KEY UPDATE"})
	}
	err := query.Where(column.ID.Eq(id)).Take(image).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = errkit.SetCode(err, http.StatusNotFound)
		}
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).FindByID")
	}
	return nil
}

func (r *ImageRepositoryImpl) FindByIDs(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, ids []int64) error {
	err := db.WithContext(ctx).Where(column.ID.In(ids)).Find(imageList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).FindByIDs")
	}
	return nil
}

func (r *ImageRepositoryImpl) FindByIDWithDeleted(ctx context.Context, db *gorm.DB, image *entity.Image, id int64) error {
	err := db.WithContext(ctx).Unscoped().Where(column.ID.Eq(id)).Take(image).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = errkit.SetCode(err, http.StatusNotFound)
		}
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).FindByIDWithDeleted")
	}
	return nil
}

func (r *ImageRepositoryImpl) FindFeedByFollowerID(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, followerID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	following := db.WithContext(ctx).
		Table(table.Follow).
		Select(column.FollowingID.Str()).
		Where(column.FollowerID.Eq(followerID)).
		Where(column.DeletedAt.IsNull())

	whereIn, argsIn := column.UserID.InSubquery(following)
	query := db.WithContext(ctx).
		Where(whereIn, argsIn).
		Order(column.CreatedAt.Desc()).
		Order(column.ID.Desc()).
		Limit(limit)

	if cursorID > 0 {
		whereKeyset, argCreatedAt, argID := column.KeysetBefore(cursorCreatedAt, cursorID)
		query = query.Where(whereKeyset, argCreatedAt, argID)
	}

	err := query.Find(imageList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).FindFeedByFollowerID")
	}
	return nil
}

func (r *ImageRepositoryImpl) FindByUserID(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	query := db.WithContext(ctx).
		Where(column.UserID.Eq(userID)).
		Order(column.CreatedAt.Desc()).
		Order(column.ID.Desc()).
		Limit(limit)

	if cursorID > 0 {
		whereKeyset, argCreatedAt, argID := column.KeysetBefore(cursorCreatedAt, cursorID)
		query = query.Where(whereKeyset, argCreatedAt, argID)
	}

	err := query.Find(imageList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).FindByUserID")
	}
	return nil
}

func (r *ImageRepositoryImpl) DeleteByID(ctx context.Context, db *gorm.DB, image *entity.Image) error {
	err := db.WithContext(ctx).Delete(image).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).DeleteByID")
	}
	return nil
}

func (r *ImageRepositoryImpl) UpdateCaptionByID(ctx context.Context, db *gorm.DB, id int64, caption string) error {
	err := db.WithContext(ctx).
		Model(&entity.Image{}).
		Where(column.ID.Eq(id)).
		Updates(map[string]any{
			column.Caption.Str(): caption,
			// The reason the time never goes back is because it orders search updates, and server clocks can differ.
			column.UpdatedAt.Str(): gorm.Expr("GREATEST(now(), " + column.UpdatedAt.Str() + " + interval '1 microsecond')"),
		}).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).UpdateCaptionByID")
	}
	return nil
}

func (r *ImageRepositoryImpl) IncrementCommentCountByID(ctx context.Context, db *gorm.DB, id int64, count int) error {
	err := recountImage(ctx, db, id, table.Comment, column.CommentCount)
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).IncrementCommentCountByID")
	}
	return nil
}

func (r *ImageRepositoryImpl) IncrementLikeCountByID(ctx context.Context, db *gorm.DB, id int64, count int) error {
	err := recountImage(ctx, db, id, table.Like, column.LikeCount)
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).IncrementLikeCountByID")
	}
	return nil
}

func recountImage(ctx context.Context, db *gorm.DB, id int64, child string, counter column.Column) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The reason locking precedes counting is because a waiting UPDATE can retain a stale statement snapshot.
		if err := tx.Exec("SELECT 1 FROM "+table.Image+" WHERE "+column.ID.Str()+" = ? FOR NO KEY UPDATE", id).Error; err != nil {
			return errkit.AddFuncName(err, "repository.recountImage")
		}
		return tx.Table(table.Image).Where(column.ID.Eq(id)).Updates(map[string]any{
			counter.Str(): gorm.Expr("(SELECT count(*) FROM "+child+" WHERE "+column.ImageID.Str()+" = ? AND "+column.DeletedAt.Str()+" IS NULL)", id),
		}).Error
	})
}

// FindCelebrityPostsForFollower lists recent posts by authors the follower
// follows whose follower count is at or above threshold. Posts that already
// have a notification row for this follower are excluded so the read merge
// never shows the same post twice.
func (r *ImageRepositoryImpl) FindCelebrityPostsForFollower(ctx context.Context, db *gorm.DB, imageList *entity.ImageList, followerID int64, threshold int64, since time.Time, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	authors := db.WithContext(ctx).
		Table(table.Follow).
		Select(table.Follow+"."+column.FollowingID.Str()).
		Joins("JOIN "+table.UserStat+" ON "+table.UserStat+"."+column.UserID.Str()+" = "+table.Follow+"."+column.FollowingID.Str()).
		Where(table.Follow+"."+column.FollowerID.Str()+" = ?", followerID).
		Where(table.Follow+"."+column.DeletedAt.Str()+" IS NULL").
		Where(table.UserStat+"."+column.FollowerCount.Str()+" >= ?", threshold).
		Where(table.UserStat + "." + column.DeletedAt.Str() + " IS NULL")

	whereIn, argsIn := column.UserID.InSubquery(authors)
	whereSince, argSince := column.CreatedAt.Gt(since)
	notifTable := table.Notification
	dedupe := "NOT EXISTS (SELECT 1 FROM " + notifTable + " WHERE " + notifTable + "." + column.UserID.Str() + " = ? AND " + notifTable + "." + column.ActorID.Str() + " = " + table.Image + "." + column.UserID.Str() + " AND " + notifTable + "." + column.ImageID.Str() + " = " + table.Image + "." + column.ID.Str() + " AND " + notifTable + "." + column.DeletedAt.Str() + " IS NULL)"

	query := db.WithContext(ctx).
		Where(whereIn, argsIn).
		Where(whereSince, argSince).
		Where(dedupe, followerID).
		Order(column.CreatedAt.Desc()).
		Order(column.ID.Desc()).
		Limit(limit)

	if cursorID != 0 {
		// The reason negative cursor ids are translated is because they encode
		// celebrity items, so they must become the positive image id. Positive
		// ids mean the page ended on a row, so every image at that timestamp
		// is still ahead on the pull stream.
		if cursorID < 0 {
			whereKeyset, argCreatedAt, argID := column.KeysetBefore(cursorCreatedAt, -cursorID)
			query = query.Where(whereKeyset, argCreatedAt, argID)
		} else {
			whereTs, argTs := column.CreatedAt.Lte(cursorCreatedAt)
			query = query.Where(whereTs, argTs)
		}
	}

	err := query.Find(imageList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).FindCelebrityPostsForFollower")
	}
	return nil
}

// CountUnseenCelebrityPostsForFollower counts pull-stream posts newer than
// since, with the same author and dedupe rules as the list query.
func (r *ImageRepositoryImpl) CountUnseenCelebrityPostsForFollower(ctx context.Context, db *gorm.DB, followerID int64, threshold int64, since time.Time) (int64, error) {
	authors := db.WithContext(ctx).
		Table(table.Follow).
		Select(table.Follow+"."+column.FollowingID.Str()).
		Joins("JOIN "+table.UserStat+" ON "+table.UserStat+"."+column.UserID.Str()+" = "+table.Follow+"."+column.FollowingID.Str()).
		Where(table.Follow+"."+column.FollowerID.Str()+" = ?", followerID).
		Where(table.Follow+"."+column.DeletedAt.Str()+" IS NULL").
		Where(table.UserStat+"."+column.FollowerCount.Str()+" >= ?", threshold).
		Where(table.UserStat + "." + column.DeletedAt.Str() + " IS NULL")

	whereIn, argsIn := column.UserID.InSubquery(authors)
	whereSince, argSince := column.CreatedAt.Gt(since)
	notifTable := table.Notification
	dedupe := "NOT EXISTS (SELECT 1 FROM " + notifTable + " WHERE " + notifTable + "." + column.UserID.Str() + " = ? AND " + notifTable + "." + column.ActorID.Str() + " = " + table.Image + "." + column.UserID.Str() + " AND " + notifTable + "." + column.ImageID.Str() + " = " + table.Image + "." + column.ID.Str() + " AND " + notifTable + "." + column.DeletedAt.Str() + " IS NULL)"

	var total int64
	err := db.WithContext(ctx).
		Model(&entity.Image{}).
		Where(whereIn, argsIn).
		Where(whereSince, argSince).
		Where(dedupe, followerID).
		Count(&total).Error
	if err != nil {
		return 0, errkit.AddFuncName(err, "repository.(*ImageRepositoryImpl).CountUnseenCelebrityPostsForFollower")
	}
	return total, nil
}
