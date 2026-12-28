package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/testkit"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/chatusecase"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/storyusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// boundedUsers fails when one page looks up more users than it returns.
type boundedUsers struct {
	repository.UserRepository
	t *testing.T
}

func (r boundedUsers) FindByIDs(ctx context.Context, db *gorm.DB, users *entity.UserList, ids []int64) error {
	require.LessOrEqual(r.t, len(ids), dto.MaxPageLimit)
	return r.UserRepository.FindByIDs(ctx, db, users, ids)
}

type boundedViews struct {
	repository.StoryViewRepository
	t *testing.T
}

func (r boundedViews) FindSeenStoryIDsByViewerID(ctx context.Context, db *gorm.DB, ids []int64, viewerID int64) ([]int64, error) {
	require.LessOrEqual(r.t, len(ids), dto.MaxPageLimit*dto.StoryPreviewLimit)
	return r.StoryViewRepository.FindSeenStoryIDsByViewerID(ctx, db, ids, viewerID)
}

func TestStoryPagesPostgres(t *testing.T) {
	cfg, db := testkit.DisposableSchema(t)
	for _, table := range []string{"stories", "story_views", "follows", "users"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (LIKE public."+table+" INCLUDING ALL)").Error)
	}
	// The reason groups of authors share a time is because ties must page by id. Author 100 has more stories than one preview.
	for _, statement := range []string{
		"INSERT INTO users(id, username, email, password, name) SELECT i, 'u'||i, i||'@example.com', 'x', 'n' FROM generate_series(1, 2100) i",
		"INSERT INTO follows(follower_id, following_id) SELECT 7, i FROM generate_series(100, 2098) i",
		"INSERT INTO stories(id, user_id, image_url, created_at, expires_at) SELECT i, 100 + i % 1999, 'x', now() - (i / 50) * interval '1 second', now() + interval '1 hour' FROM generate_series(1, 20000) i",
		"INSERT INTO stories(id, user_id, image_url, created_at, expires_at) SELECT 30000 + i, 100, 'x', now() - interval '2 hours', now() + interval '1 hour' FROM generate_series(1, 30) i",
		"INSERT INTO stories(id, user_id, image_url, expires_at) VALUES (40000, 100, 'expired', now() - interval '1 hour'), (40001, 2099, 'not followed', now() + interval '1 hour')",
	} {
		require.NoError(t, db.Exec(statement).Error)
	}
	u := &storyusecase.StoryUsecaseImpl{
		Cfg: cfg, DB: db, MediaUsecase: testkit.MediaSigner(),
		StoryRepository:     repository.NewStoryRepository(cfg),
		StoryViewRepository: boundedViews{repository.NewStoryViewRepository(cfg), t},
		UserRepository:      boundedUsers{repository.NewUserRepository(cfg), t},
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})

	authors, stories := map[int64]bool{}, map[int64]bool{}
	add := func(list dto.StoryResponseList) {
		for _, story := range list {
			require.False(t, stories[story.ID], "story %d repeats", story.ID)
			stories[story.ID] = true
		}
	}
	page := dto.PageRequest{Limit: 5000}
	for {
		res, err := u.List(ctx, dto.ListStoriesRequest{Page: page})
		require.NoError(t, err)
		require.LessOrEqual(t, len(res.Groups), dto.MaxPageLimit)
		for _, group := range res.Groups {
			require.False(t, authors[group.UserID], "author %d repeats", group.UserID)
			authors[group.UserID] = true
			require.LessOrEqual(t, len(group.Stories), dto.StoryPreviewLimit)
			add(group.Stories)
			for rest := (dto.PageRequest{Limit: 7, Cursor: group.NextCursor}); rest.Cursor != ""; {
				more, err := u.GetByUserID(ctx, dto.GetUserStoriesRequest{UserID: group.UserID, Page: rest})
				require.NoError(t, err)
				require.LessOrEqual(t, len(more.Stories), 7)
				add(more.Stories)
				rest.Cursor = more.NextCursor
			}
		}
		if res.NextCursor == "" {
			break
		}
		page.Cursor = res.NextCursor
	}
	require.Len(t, authors, 1999)
	require.Len(t, stories, 20030)
}

func TestConversationPagesPostgres(t *testing.T) {
	cfg, db := testkit.DisposableSchema(t)
	for _, table := range []string{"chats", "users"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (LIKE public."+table+" INCLUDING ALL)").Error)
	}
	require.NoError(t, db.Exec("INSERT INTO chats(sender_id, recipient_id, content, created_at) SELECT CASE WHEN i % 2 = 0 THEN 7 ELSE 100 + i % 5000 END, CASE WHEN i % 2 = 0 THEN 100 + i % 5000 ELSE 7 END, 'x', now() - (i / 40) * interval '1 second' FROM generate_series(1, 10000) i").Error)
	u := &chatusecase.ChatUsecaseImpl{DB: db, ChatRepository: repository.NewChatRepository(cfg), UserRepository: boundedUsers{repository.NewUserRepository(cfg), t}}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	peers := map[int64]bool{}
	page := dto.PageRequest{Limit: 5000}
	var previous time.Time
	for {
		res, err := u.ListConversations(ctx, dto.ListConversationsRequest{Page: page})
		require.NoError(t, err)
		require.LessOrEqual(t, len(res.Data), dto.MaxPageLimit)
		for _, conversation := range res.Data {
			require.False(t, peers[conversation.PeerID], "peer %d repeats", conversation.PeerID)
			peers[conversation.PeerID] = true
			require.True(t, previous.IsZero() || !conversation.LastChat.CreatedAt.After(previous))
			previous = conversation.LastChat.CreatedAt
		}
		if res.NextCursor == "" {
			break
		}
		page.Cursor = res.NextCursor
	}
	require.Len(t, peers, 5000)
}
