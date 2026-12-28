package integration_test

import (
	"context"
	"net/http"
	"os"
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
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/storyusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestMediaCleanupPostgres(t *testing.T) {
	cfg, db := testkit.DisposableSchema(t)
	cfg.Set(config.KafkaProducerEnabled, true)
	validatorkit.SetupValidator(cfg)
	for _, table := range []string{"images", "stories", "outboxes", "users"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (LIKE public."+table+" INCLUDING DEFAULTS)").Error)
	}
	const key = "users/7/picture.png"
	image := entity.Image{ID: 1, UserID: 7, URL: "http://storage/image/" + key}
	require.NoError(t, db.Create(&image).Error)
	story := entity.Story{ID: 2, UserID: 7, ImageURL: "http://web/image/image/" + key, ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, db.Create(&story).Error)
	migration, err := os.ReadFile("../../db/migrations/20261228144500_track_media_references.sql")
	require.NoError(t, err)
	up, _, ok := strings.Cut(string(migration), "-- +migrate Down")
	require.True(t, ok)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return tx.Exec(up).Error }))
	story.ID = 3
	require.NoError(t, db.Create(&story).Error)
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	stories := &storyusecase.StoryUsecaseImpl{Cfg: cfg, DB: db, StoryRepository: repository.NewStoryRepository(cfg),
		ImageProducer: messaging.NewImageProducer(cfg, repository.NewOutboxRepository(cfg))}
	storage := &mock.ImageStorageMock{DeleteObjectFunc: func(_ context.Context, req dto.S3DeleteObjectRequest) (dto.S3DeleteObjectResponse, error) {
		require.Equal(t, key, req.Key)
		return dto.S3DeleteObjectResponse{Deleted: true}, nil
	}}
	images := &imageusecase.ImageUsecaseImpl{Cfg: cfg, DB: db, ImageStorage: storage, ImageRepository: repository.NewImageRepository(cfg)}
	cleanup := func() {
		require.NoError(t, images.CleanupDeletedImageStorage(ctx, dto.CleanupDeletedImageStorageRequest{URL: image.URL}))
	}
	tx := db.Begin()
	require.NoError(t, tx.Error)
	rollback := *stories
	rollback.DB = tx
	require.NoError(t, rollback.Delete(ctx, dto.DeleteStoryRequest{ID: 2}))
	require.NoError(t, tx.Rollback().Error)
	var queued int64
	require.NoError(t, db.Model(&entity.Outbox{}).Count(&queued).Error)
	require.Zero(t, queued)
	require.NoError(t, stories.Delete(ctx, dto.DeleteStoryRequest{ID: 2}))
	cleanup()
	require.Empty(t, storage.DeleteObjectCalls())
	require.NoError(t, db.Delete(&image).Error)
	cleanup()
	require.Empty(t, storage.DeleteObjectCalls())
	require.NoError(t, stories.Delete(ctx, dto.DeleteStoryRequest{ID: 3}))
	require.NoError(t, db.Model(&entity.Outbox{}).Count(&queued).Error)
	require.Equal(t, int64(2), queued)
	replacement := entity.Image{ID: 4, UserID: 7, URL: image.URL}
	require.NoError(t, db.Create(&replacement).Error)
	cleanup()
	require.Empty(t, storage.DeleteObjectCalls())
	require.NoError(t, db.Delete(&replacement).Error)
	owner := entity.User{ID: 7, Username: "owner", AvatarURL: "https://web/image/image/" + key}
	require.NoError(t, db.Create(&owner).Error)
	require.NoError(t, db.Create(&entity.User{ID: 8, Username: "other", AvatarURL: owner.AvatarURL}).Error)
	cleanup()
	require.Empty(t, storage.DeleteObjectCalls(), "the owner still uses the picture as avatar")
	require.NoError(t, db.Model(&owner).Update("avatar_url", "").Error)
	cleanup()
	require.Len(t, storage.DeleteObjectCalls(), 1)
	for _, err := range []error{
		images.ImageRepository.Create(ctx, db, &entity.Image{ID: 5, UserID: 7, URL: image.URL}),
		stories.StoryRepository.Create(ctx, db, &entity.Story{ID: 5, UserID: 7, ImageURL: image.URL, ExpiresAt: time.Now()}),
	} {
		require.Error(t, err)
		require.Equal(t, http.StatusConflict, errkit.GetHTTPError(err).HTTPCode)
	}
}
