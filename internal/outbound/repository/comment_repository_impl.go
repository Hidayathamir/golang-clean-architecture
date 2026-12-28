package repository

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/column"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/table"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *CommentRepositoryImpl) Create(ctx context.Context, db *gorm.DB, comment *entity.Comment) error {
	err := db.WithContext(ctx).Create(comment).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*CommentRepositoryImpl).Create")
	}
	return nil
}

func (r *CommentRepositoryImpl) FindByID(ctx context.Context, db *gorm.DB, comment *entity.Comment, id int64) error {
	err := db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where(column.ID.Eq(id)).Take(comment).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = errkit.SetCode(err, http.StatusNotFound)
		}
		return errkit.AddFuncName(err, "repository.(*CommentRepositoryImpl).FindByID")
	}
	return nil
}

func (r *CommentRepositoryImpl) FindTopLevelByImageID(ctx context.Context, db *gorm.DB, commentList *entity.CommentList, imageID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	query := db.WithContext(ctx).
		Where("EXISTS (SELECT 1 FROM "+table.Image+" WHERE "+column.ID.Str()+" = ? AND "+column.DeletedAt.Str()+" IS NULL)", imageID).
		Where(column.ImageID.Eq(imageID)).
		Where(column.ParentCommentID.IsNull()).
		Order(column.CreatedAt.Desc()).
		Order(column.ID.Desc()).
		Limit(limit)

	if cursorID > 0 {
		whereKeyset, argCreatedAt, argID := column.KeysetBefore(cursorCreatedAt, cursorID)
		query = query.Where(whereKeyset, argCreatedAt, argID)
	}

	err := query.Find(commentList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*CommentRepositoryImpl).FindTopLevelByImageID")
	}
	return nil
}

func (r *CommentRepositoryImpl) FindRepliesByParentIDs(ctx context.Context, db *gorm.DB, commentList *entity.CommentList, parentIDs []int64) error {
	if len(parentIDs) == 0 {
		return nil
	}

	whereParentIDs, argParentIDs := column.ParentCommentID.In(parentIDs)

	err := db.WithContext(ctx).
		Where(whereParentIDs, argParentIDs).
		Where("EXISTS (SELECT 1 FROM " + table.Image + " WHERE " + table.Image + "." + column.ID.Str() + " = " + table.Comment + "." + column.ImageID.Str() + " AND " + column.DeletedAt.Str() + " IS NULL)").
		Order(column.CreatedAt.Str()).
		Order(column.ID.Str()).
		Find(commentList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*CommentRepositoryImpl).FindRepliesByParentIDs")
	}
	return nil
}

// FindReplyPreviews returns up to perParent oldest replies of each parent.
func (r *CommentRepositoryImpl) FindReplyPreviews(ctx context.Context, db *gorm.DB, commentList *entity.CommentList, parentIDs []int64, perParent int) error {
	if len(parentIDs) == 0 {
		return nil
	}

	whereParentIDs, argParentIDs := column.ParentCommentID.In(parentIDs)
	ranked := db.WithContext(ctx).
		Model(&entity.Comment{}).
		Select("*, row_number() OVER (PARTITION BY "+column.ParentCommentID.Str()+" ORDER BY "+column.CreatedAt.Str()+", "+column.ID.Str()+") AS place").
		Where(whereParentIDs, argParentIDs)
	err := db.WithContext(ctx).
		Table("(?) AS ranked", ranked).
		Where("place <= ?", perParent).
		Order(column.CreatedAt.Str()).
		Order(column.ID.Str()).
		Find(commentList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*CommentRepositoryImpl).FindReplyPreviews")
	}
	return nil
}

func (r *CommentRepositoryImpl) FindReplies(ctx context.Context, db *gorm.DB, commentList *entity.CommentList, parentID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	query := db.WithContext(ctx).
		Where(column.ParentCommentID.Eq(parentID)).
		Order(column.CreatedAt.Str()).
		Order(column.ID.Str()).
		Limit(limit)

	if cursorID > 0 {
		whereKeyset, argCreatedAt, argID := column.KeysetAfter(cursorCreatedAt, cursorID)
		query = query.Where(whereKeyset, argCreatedAt, argID)
	}

	err := query.Find(commentList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*CommentRepositoryImpl).FindReplies")
	}
	return nil
}

func (r *CommentRepositoryImpl) CountRepliesByParentIDs(ctx context.Context, db *gorm.DB, parentIDs []int64) (map[int64]int64, error) {
	counts := map[int64]int64{}
	if len(parentIDs) == 0 {
		return counts, nil
	}

	type replyCount struct {
		ParentCommentID int64
		Total           int64
	}

	whereParentIDs, argParentIDs := column.ParentCommentID.In(parentIDs)
	rows := []replyCount{}
	err := db.WithContext(ctx).
		Model(&entity.Comment{}).
		Select(column.ParentCommentID.Str()+", count(*) AS total").
		Where(whereParentIDs, argParentIDs).
		Group(column.ParentCommentID.Str()).
		Scan(&rows).Error
	if err != nil {
		return nil, errkit.AddFuncName(err, "repository.(*CommentRepositoryImpl).CountRepliesByParentIDs")
	}

	for _, row := range rows {
		counts[row.ParentCommentID] = row.Total
	}
	return counts, nil
}

func (r *CommentRepositoryImpl) DeleteByID(ctx context.Context, db *gorm.DB, comment *entity.Comment) error {
	res := db.WithContext(ctx).Delete(comment)
	if res.Error != nil {
		return errkit.AddFuncName(res.Error, "repository.(*CommentRepositoryImpl).DeleteByID")
	}
	if res.RowsAffected == 0 {
		err := errkit.SetCode(gorm.ErrRecordNotFound, http.StatusNotFound)
		return errkit.AddFuncName(err, "repository.(*CommentRepositoryImpl).DeleteByID")
	}
	return nil
}

func (r *CommentRepositoryImpl) DeleteRepliesByParentID(ctx context.Context, db *gorm.DB, parentCommentID int64) (int64, error) {
	whereParentCommentID, argParentCommentID := column.ParentCommentID.Eq(parentCommentID)

	res := db.WithContext(ctx).
		Where(whereParentCommentID, argParentCommentID).
		Delete(&entity.Comment{})
	if res.Error != nil {
		return 0, errkit.AddFuncName(res.Error, "repository.(*CommentRepositoryImpl).DeleteRepliesByParentID")
	}
	return res.RowsAffected, nil
}

func (r *CommentRepositoryImpl) UpdateCommentByID(ctx context.Context, db *gorm.DB, id int64, text string) error {
	whereID, argID := column.ID.Eq(id)

	res := db.WithContext(ctx).
		Model(&entity.Comment{}).
		Where(whereID, argID).
		Update(column.Comment.Str(), text)
	if res.Error != nil {
		return errkit.AddFuncName(res.Error, "repository.(*CommentRepositoryImpl).UpdateCommentByID")
	}
	return nil
}
