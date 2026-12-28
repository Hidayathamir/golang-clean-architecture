package repository

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/column"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"gorm.io/gorm"
)

func (r *UserStatRepositoryImpl) FindByUserID(ctx context.Context, db *gorm.DB, userStat *entity.UserStat, userID int64) error {
	err := db.WithContext(ctx).Where(column.UserID.Eq(userID)).Limit(1).Find(userStat).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*UserStatRepositoryImpl).FindByUserID")
	}
	return nil
}

func (r *UserStatRepositoryImpl) IncrementFollowerCountByID(ctx context.Context, db *gorm.DB, id int64, count int) error {
	err := r.upsert(ctx, db, id, count, 0)
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*UserStatRepositoryImpl).IncrementFollowerCountByID")
	}
	return nil
}

func (r *UserStatRepositoryImpl) IncrementFollowingCountByID(ctx context.Context, db *gorm.DB, id int64, count int) error {
	err := r.upsert(ctx, db, id, 0, count)
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*UserStatRepositoryImpl).IncrementFollowingCountByID")
	}
	return nil
}

func (r *UserStatRepositoryImpl) IncrementFollowerCountAndFollowingCountByID(ctx context.Context, db *gorm.DB, id int64, followerCount int, followingCount int) error {
	err := r.upsert(ctx, db, id, followerCount, followingCount)
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*UserStatRepositoryImpl).IncrementFollowerCountAndFollowingCountByID")
	}
	return nil
}

func (r *UserStatRepositoryImpl) upsert(ctx context.Context, db *gorm.DB, id int64, followerCount int, followingCount int) error {
	followers := "(SELECT count(*) FROM " + table.Follow + " WHERE " + column.FollowingID.Str() + " = ? AND " + column.DeletedAt.Str() + " IS NULL)"
	following := "(SELECT count(*) FROM " + table.Follow + " WHERE " + column.FollowerID.Str() + " = ? AND " + column.DeletedAt.Str() + " IS NULL)"
	update := column.FollowerCount.Str() + " = EXCLUDED." + column.FollowerCount.Str() + ", " +
		column.FollowingCount.Str() + " = EXCLUDED." + column.FollowingCount.Str()
	if followerCount == 0 && followingCount != 0 {
		update = column.FollowingCount.Str() + " = EXCLUDED." + column.FollowingCount.Str()
	} else if followerCount != 0 && followingCount == 0 {
		update = column.FollowerCount.Str() + " = EXCLUDED." + column.FollowerCount.Str()
	}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The reason the user row is locked is because the first recount has no statistics row to lock.
		if err := tx.Exec("SELECT 1 FROM "+table.User+" WHERE "+column.ID.Str()+" = ? FOR NO KEY UPDATE", id).Error; err != nil {
			return errkit.AddFuncName(err, "repository.(*UserStatRepositoryImpl).upsert")
		}
		return tx.Exec(
			`INSERT INTO `+table.UserStat+` (`+column.UserID.Str()+`, `+column.FollowerCount.Str()+`, `+column.FollowingCount.Str()+`)
			 VALUES (?, `+followers+`, `+following+`)
			 ON CONFLICT (`+column.UserID.Str()+`) DO UPDATE SET
			   `+update+`,
			   `+column.UpdatedAt.Str()+` = now()`,
			id, id, id,
		).Error
	})
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*UserStatRepositoryImpl).upsert")
	}
	return nil
}
