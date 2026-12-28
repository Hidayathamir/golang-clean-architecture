package repository

import (
	"context"
	"net/http"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/column"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"gorm.io/gorm"
)

func (r *StoryRepositoryImpl) Create(ctx context.Context, db *gorm.DB, story *entity.Story) error {
	err := db.WithContext(ctx).Create(story).Error
	if err != nil {
		err = retiredUploadAsConflict(err)
		return errkit.AddFuncName(err, "repository.(*StoryRepositoryImpl).Create")
	}
	return nil
}

func (r *StoryRepositoryImpl) FindByID(ctx context.Context, db *gorm.DB, story *entity.Story, id int64) error {
	err := db.WithContext(ctx).Where(column.ID.Eq(id)).Take(story).Error
	if err != nil {
		err = errkit.SetCode(err, http.StatusNotFound)
		return errkit.AddFuncName(err, "repository.(*StoryRepositoryImpl).FindByID")
	}
	return nil
}

func (r *StoryRepositoryImpl) FindActiveByUserID(ctx context.Context, db *gorm.DB, storyList *entity.StoryList, userID int64, now time.Time, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	whereExpires, argExpires := column.ExpiresAt.Gt(now)
	query := db.WithContext(ctx).
		Where(column.UserID.Eq(userID)).
		Where(whereExpires, argExpires)
	err := newestPage(query, cursorCreatedAt, cursorID, limit).Find(storyList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*StoryRepositoryImpl).FindActiveByUserID")
	}
	return nil
}

// newestPage orders a query from newest to oldest and continues after a cursor.
func newestPage(query *gorm.DB, cursorCreatedAt time.Time, cursorID int64, limit int) *gorm.DB {
	if cursorID > 0 {
		whereKeyset, argCreatedAt, argID := column.KeysetBefore(cursorCreatedAt, cursorID)
		query = query.Where(whereKeyset, argCreatedAt, argID)
	}
	return query.Order(column.CreatedAt.Desc()).Order(column.ID.Desc()).Limit(limit)
}

func (r *StoryRepositoryImpl) FindFeedAuthorsLatest(ctx context.Context, db *gorm.DB, storyList *entity.StoryList, followerID int64, now time.Time, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	following := db.WithContext(ctx).
		Table(table.Follow).
		Select(column.FollowingID.Str()).
		Where(column.FollowerID.Eq(followerID)).
		Where(column.DeletedAt.IsNull())

	whereIn, argsIn := column.UserID.InSubquery(following)
	authors := db.WithContext(ctx).
		Where(column.UserID.Eq(followerID)).
		Or(whereIn, argsIn)

	whereExpires, argExpires := column.ExpiresAt.Gt(now)
	latest := db.WithContext(ctx).
		Model(&entity.Story{}).
		Select("DISTINCT ON ("+column.UserID.Str()+") *").
		Where(whereExpires, argExpires).
		Where(authors).
		Order(column.UserID.Str()).
		Order(column.CreatedAt.Desc()).
		Order(column.ID.Desc())

	query := db.WithContext(ctx).Table("(?) AS latest", latest)
	err := newestPage(query, cursorCreatedAt, cursorID, limit).Find(storyList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*StoryRepositoryImpl).FindFeedAuthorsLatest")
	}
	return nil
}

// FindActivePreviews returns up to perUser newest active stories of each user.
func (r *StoryRepositoryImpl) FindActivePreviews(ctx context.Context, db *gorm.DB, storyList *entity.StoryList, userIDs []int64, now time.Time, perUser int) error {
	if len(userIDs) == 0 {
		return nil
	}

	whereIn, argsIn := column.UserID.In(userIDs)
	whereExpires, argExpires := column.ExpiresAt.Gt(now)
	ranked := db.WithContext(ctx).
		Model(&entity.Story{}).
		Select("*, row_number() OVER (PARTITION BY "+column.UserID.Str()+" ORDER BY "+column.CreatedAt.Str()+" DESC, "+column.ID.Str()+" DESC) AS place").
		Where(whereIn, argsIn).
		Where(whereExpires, argExpires)
	err := db.WithContext(ctx).
		Table("(?) AS ranked", ranked).
		Where("place <= ?", perUser).
		Order(column.CreatedAt.Desc()).
		Order(column.ID.Desc()).
		Find(storyList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*StoryRepositoryImpl).FindActivePreviews")
	}
	return nil
}

func (r *StoryRepositoryImpl) DeleteByID(ctx context.Context, db *gorm.DB, story *entity.Story) error {
	err := db.WithContext(ctx).Delete(story).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*StoryRepositoryImpl).DeleteByID")
	}
	return nil
}
