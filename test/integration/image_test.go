package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/messaging"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/testkit"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/imageusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/repostusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/savedusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/topic"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func imageFixture(t *testing.T) (context.Context, *imageusecase.ImageUsecaseImpl) {
	t.Helper()
	cfg, db := testkit.DisposableSchema(t)
	cfg.Set(config.KafkaProducerEnabled, true)
	validatorkit.SetupValidator(cfg)
	for _, table := range []string{"images", "comments", "likes", "comment_likes", "outboxes"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (LIKE public."+table+" INCLUDING DEFAULTS)").Error)
	}
	require.NoError(t, db.Create(&entity.Image{ID: 1, UserID: 7, URL: "fixture", CommentCount: 2}).Error)
	parent := int64(2)
	require.NoError(t, db.Create(&entity.Comment{ID: parent, UserID: 7, ImageID: 1, Comment: "root"}).Error)
	require.NoError(t, db.Create(&entity.Comment{ID: 3, UserID: 7, ImageID: 1, ParentCommentID: &parent, Comment: "reply"}).Error)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctxuserauth.Set(ctx, &dto.UserAuth{ID: 7}), &imageusecase.ImageUsecaseImpl{
		Cfg: cfg, DB: db, ImageRepository: repository.NewImageRepository(cfg),
		CommentRepository:     repository.NewCommentRepository(cfg),
		LikeRepository:        repository.NewLikeRepository(cfg),
		CommentLikeRepository: repository.NewCommentLikeRepository(cfg),
		ImageProducer:         messaging.NewImageProducer(cfg, repository.NewOutboxRepository(cfg)),
	}
}

type observingImages struct {
	repository.ImageRepository
	started chan struct{}
}

func (r observingImages) FindByID(ctx context.Context, db *gorm.DB, image *entity.Image, id int64) error {
	r.started <- struct{}{}
	return r.ImageRepository.FindByID(ctx, db, image, id)
}

func TestConcurrentCommentDeletionPostgres(t *testing.T) {
	ctx, u := imageFixture(t)
	tx := u.DB.Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	require.NoError(t, u.ImageRepository.FindByID(ctx, tx, &entity.Image{}, 1))
	started := make(chan struct{}, 2)
	deleting := *u
	deleting.ImageRepository = observingImages{u.ImageRepository, started}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			results <- deleting.DeleteImageComment(ctx, dto.DeleteImageCommentRequest{ImageID: 1, CommentID: 2})
		}()
	}
	for range 2 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	require.NoError(t, tx.Commit().Error)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.Error(t, second)
	require.Equal(t, http.StatusNotFound, errkit.GetHTTPError(second).HTTPCode)
	var rows []entity.Outbox
	require.NoError(t, u.DB.Where("topic = ?", topic.ImageCommented.Primary).Find(&rows).Error)
	require.Len(t, rows, 1)
	var event dto.ImageCommentedEvent
	require.NoError(t, json.Unmarshal(rows[0].Payload, &event))
	require.Equal(t, -2, event.Count)
	require.NoError(t, u.BatchUpdateImageCommentCount(ctx, dto.BatchUpdateImageCommentCountRequest{
		ImageIncreaseCommentCountList: dto.ImageIncreaseCommentCountList{{ImageID: event.ImageID, Count: event.Count}},
	}))
	var image entity.Image
	require.NoError(t, u.ImageRepository.FindByID(ctx, u.DB, &image, 1))
	require.Zero(t, image.CommentCount)
	var live int64
	require.NoError(t, u.DB.Model(&entity.Comment{}).Count(&live).Error)
	require.Zero(t, live)
}

func TestDeletedImagePostgres(t *testing.T) {
	ctx, u := imageFixture(t)
	require.NoError(t, u.DB.Create(&entity.Like{ID: 1, UserID: 7, ImageID: 1}).Error)
	missing := func(err error) {
		t.Helper()
		require.Error(t, err)
		require.Equal(t, http.StatusNotFound, errkit.GetHTTPError(err).HTTPCode)
	}
	tx := u.DB.Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	require.NoError(t, u.ImageRepository.DeleteByID(ctx, tx, &entity.Image{ID: 1}))
	started := make(chan struct{}, 1)
	concurrent := *u
	concurrent.ImageRepository = observingImages{u.ImageRepository, started}
	done := make(chan error, 1)
	go func() { done <- concurrent.Comment(ctx, dto.CommentImageRequest{ImageID: 1, Comment: "late"}) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.NoError(t, tx.Commit().Error)
	missing(<-done)
	_, err := u.GetLike(ctx, dto.GetLikeRequest{ImageID: 1})
	missing(err)
	_, err = u.GetComment(ctx, dto.GetCommentRequest{ImageID: 1})
	missing(err)
	missing(u.Like(ctx, dto.LikeImageRequest{ImageID: 1}))
	missing(u.Unlike(ctx, dto.UnlikeImageRequest{ImageID: 1}))
	parent := int64(2)
	missing(u.Comment(ctx, dto.CommentImageRequest{ImageID: 1, ParentCommentID: &parent, Comment: "late reply"}))
	missing(u.UpdateImageComment(ctx, dto.UpdateImageCommentRequest{ImageID: 1, CommentID: 2, Comment: "changed"}))
	missing(u.DeleteImageComment(ctx, dto.DeleteImageCommentRequest{ImageID: 1, CommentID: 2}))
	_, err = u.LikeComment(ctx, dto.LikeCommentRequest{ImageID: 1, CommentID: 2})
	missing(err)
	_, err = u.UnlikeComment(ctx, dto.UnlikeCommentRequest{ImageID: 1, CommentID: 2})
	missing(err)
	for model, expected := range map[any]int64{&entity.Comment{}: 2, &entity.Like{}: 1, &entity.CommentLike{}: 0, &entity.Outbox{}: 0} {
		var count int64
		require.NoError(t, u.DB.Model(model).Count(&count).Error)
		require.Equal(t, expected, count)
	}
}

type deletingImages struct {
	repository.ImageRepository
	other   *gorm.DB
	deleted *error
}

func (r deletingImages) FindByID(ctx context.Context, db *gorm.DB, image *entity.Image, id int64) error {
	err := r.ImageRepository.FindByID(ctx, db, image, id)
	*r.deleted = r.other.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL lock_timeout = '200ms'").Error; err != nil {
			return err
		}
		return r.ImageRepository.DeleteByID(ctx, tx, &entity.Image{ID: id})
	})
	return err
}

func TestImageCheckHoldsUntilWritePostgres(t *testing.T) {
	ctx, u := imageFixture(t)
	for _, table := range []string{"reposts", "saved_posts"} {
		require.NoError(t, u.DB.Exec("CREATE TABLE "+table+" (LIKE public."+table+" INCLUDING DEFAULTS)").Error)
	}
	var deleted error
	images := deletingImages{u.ImageRepository, u.DB, &deleted}
	u.HashtagUsecase = &mock.HashtagUsecaseMock{SyncImageHashtagsFunc: func(context.Context, *gorm.DB, dto.SyncImageHashtagsRequest) error {
		return nil
	}}
	editing := *u
	editing.ImageRepository = images
	reposts := repostusecase.NewRepostUsecase(u.Cfg, u.DB, repository.NewRepostRepository(u.Cfg), images, nil, nil)
	saves := savedusecase.NewSavedUsecase(u.Cfg, u.DB, repository.NewSavedRepository(u.Cfg), images, nil)

	for name, write := range map[string]func() error{
		"edit":   func() error { return editing.UpdateImage(ctx, dto.UpdateImageRequest{ID: 1, Caption: "changed"}) },
		"repost": func() error { return reposts.Repost(ctx, dto.RepostImageRequest{ImageID: 1}) },
		"save":   func() error { return saves.Save(ctx, dto.SaveImageRequest{ImageID: 1}) },
	} {
		deleted = nil
		require.NoError(t, write(), name)
		require.ErrorContains(t, deleted, "lock timeout", name)
	}

	require.NoError(t, u.ImageRepository.DeleteByID(ctx, u.DB, &entity.Image{ID: 1}))
	for name, err := range map[string]error{
		"edit":   u.UpdateImage(ctx, dto.UpdateImageRequest{ID: 1, Caption: "late"}),
		"repost": reposts.Repost(ctx, dto.RepostImageRequest{ImageID: 1}),
		"save":   saves.Save(ctx, dto.SaveImageRequest{ImageID: 1}),
	} {
		require.Error(t, err, name)
		require.Equal(t, http.StatusNotFound, errkit.GetHTTPError(err).HTTPCode, name)
	}
}

func TestCommentLimitsPostgres(t *testing.T) {
	ctx, u := imageFixture(t)
	count := func(model any) (total int64) {
		require.NoError(t, u.DB.Model(model).Count(&total).Error)
		return total
	}
	for _, text := range []string{strings.Repeat("é", 2201), " \n "} {
		for _, err := range []error{
			u.Comment(ctx, dto.CommentImageRequest{ImageID: 1, Comment: text}),
			u.UpdateImageComment(ctx, dto.UpdateImageCommentRequest{ImageID: 1, CommentID: 2, Comment: text}),
		} {
			require.Error(t, err)
			require.Equal(t, http.StatusBadRequest, errkit.GetHTTPError(err).HTTPCode)
		}
	}
	require.Equal(t, int64(2), count(&entity.Comment{}))
	require.Zero(t, count(&entity.Outbox{}))

	longest := strings.Repeat("é", 2200)
	require.NoError(t, u.Comment(ctx, dto.CommentImageRequest{ImageID: 1, Comment: longest}))
	require.NoError(t, u.UpdateImageComment(ctx, dto.UpdateImageCommentRequest{ImageID: 1, CommentID: 2, Comment: longest}))
	require.Equal(t, int64(3), count(&entity.Comment{}))
}
