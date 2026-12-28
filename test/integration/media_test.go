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
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/userusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/topic"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/validatorkit"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type racingUsers struct {
	repository.UserRepository
	afterRead func()
}

func (r *racingUsers) FindByID(ctx context.Context, db *gorm.DB, user *entity.User, id int64) error {
	err := r.UserRepository.FindByID(ctx, db, user, id)
	r.afterRead()
	return err
}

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
	users := &userusecase.UserUsecaseImpl{Config: cfg, DB: db, UserRepository: repository.NewUserRepository(cfg), ImageProducer: stories.ImageProducer,
		MediaUsecase: testkit.MediaSigner(), UserCache: &mock.UserCacheMock{DeleteFunc: func(context.Context, int64) error { return nil }}}
	setAvatar := func(url string) error {
		_, err := users.Update(ctx, dto.UpdateUserRequest{ID: 7, AvatarURL: &url})
		return err
	}
	refs := func(object string) (count int64) {
		require.NoError(t, db.Raw("SELECT live_refs FROM media_objects WHERE object_key = ?", object).Scan(&count).Error)
		return count
	}
	avatar := "https://web/image/image/" + key
	require.NoError(t, db.Create(&entity.User{ID: 7, Username: "owner", AvatarURL: avatar}).Error)
	require.NoError(t, db.Create(&entity.User{ID: 8, Username: "other", AvatarURL: avatar}).Error)
	require.NoError(t, db.Create(&entity.User{ID: 9, Username: "plain", AvatarURL: ""}).Error)
	avatars, err := os.ReadFile("../../db/migrations/20261228233000_track_avatar_references.sql")
	require.NoError(t, err)
	up, down, ok := strings.Cut(string(avatars), "-- +migrate Down")
	require.True(t, ok)
	apply := func(statements string) {
		t.Helper()
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return tx.Exec(statements).Error }))
	}
	apply(up)
	require.Equal(t, int64(1), refs(key), "only the owner counts")
	apply(down)
	require.Zero(t, refs(key))
	apply(up)
	cleanup()
	require.Empty(t, storage.DeleteObjectCalls(), "the owner still uses the picture as avatar")
	stale, current := entity.User{ID: 7, AvatarURL: "", UpdateFields: []string{"avatar_url"}}, "changed by another edit"
	stale.ExpectedAvatarURL = &current
	require.Equal(t, http.StatusConflict, errkit.GetHTTPError(users.UserRepository.Update(ctx, db, &stale)).HTTPCode)

	require.NoError(t, setAvatar("https://web/image/image/users/7/next.png"))
	require.Equal(t, []int64{0, 1}, []int64{refs(key), refs("users/7/next.png")})
	event := entity.Outbox{}
	require.NoError(t, db.Order("id desc").Take(&event).Error)
	require.Equal(t, topic.ImageDeleted.Primary, event.Topic)
	require.Contains(t, string(event.Payload), key)
	cleanup()
	require.Len(t, storage.DeleteObjectCalls(), 1)
	require.Equal(t, http.StatusConflict, errkit.GetHTTPError(setAvatar(avatar)).HTTPCode, "a deleted file cannot become the avatar")

	// racing runs another avatar edit after the usecase reads the user and before it writes.
	reader := users.UserRepository
	racing := func(other string, req dto.UpdateUserRequest) error {
		edits := *users
		edits.UserRepository = &racingUsers{UserRepository: reader, afterRead: func() {
			require.NoError(t, db.Exec("UPDATE users SET avatar_url = ? WHERE id = 7", other).Error)
		}}
		_, err := edits.Update(ctx, req)
		return err
	}
	next, third, bio := "https://web/image/image/users/7/next.png", "https://web/image/image/users/7/third.png", "bio"
	require.NoError(t, db.Model(&entity.User{}).Where("id = 7").Pluck("avatar_url", &next).Error)
	require.NoError(t, racing(third, dto.UpdateUserRequest{ID: 7, Bio: &bio, AvatarURL: &next}), "a profile edit that repeats the avatar")
	require.Equal(t, []int64{0, 1}, []int64{refs("users/7/next.png"), refs("users/7/third.png")}, "the newer avatar must stay")
	require.NoError(t, setAvatar(""))
	require.Zero(t, refs("users/7/third.png"))
	first := "https://web/image/image/users/7/first.png"
	require.Equal(t, http.StatusConflict, errkit.GetHTTPError(racing(first, dto.UpdateUserRequest{ID: 7, AvatarURL: &third})).HTTPCode, "two first avatars at once")
	require.Equal(t, int64(1), refs("users/7/first.png"))
	for _, err := range []error{
		images.ImageRepository.Create(ctx, db, &entity.Image{ID: 5, UserID: 7, URL: image.URL}),
		stories.StoryRepository.Create(ctx, db, &entity.Story{ID: 5, UserID: 7, ImageURL: image.URL, ExpiresAt: time.Now()}),
	} {
		require.Error(t, err)
		require.Equal(t, http.StatusConflict, errkit.GetHTTPError(err).HTTPCode)
	}
}
