package integration_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/Hidayathamir/golang-clean-architecture/internal/testkit"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/chatusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestChatRetryPostgres(t *testing.T) {
	cfg, db := testkit.DisposableSchema(t)
	require.NoError(t, db.Exec("CREATE TABLE chats (LIKE public.chats INCLUDING ALL)").Error)
	var mu sync.Mutex
	pushed := []int64{}
	u := &chatusecase.ChatUsecaseImpl{
		DB: db, ChatRepository: repository.NewChatRepository(cfg),
		UserRepository: &mock.UserRepositoryMock{FindByIDFunc: func(_ context.Context, _ *gorm.DB, user *entity.User, id int64) error {
			user.ID = id
			return nil
		}},
		ChatNotificationPublisher: &mock.ChatNotificationPublisherMock{PublishFunc: func(_ context.Context, _ int64, frame dto.NotificationResponse) error {
			mu.Lock()
			defer mu.Unlock()
			pushed = append(pushed, frame.ID)
			return errors.New("redis is down")
		}},
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	stored := func() (count int64) {
		require.NoError(t, db.Model(&entity.Chat{}).Count(&count).Error)
		return count
	}
	req := dto.SendChatRequest{RecipientID: 9, Content: "hello", ClientMessageID: "phone-1"}

	results := make([]dto.ChatResponse, 4)
	failures := make([]error, len(results))
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() { results[i], failures[i] = u.Send(ctx, req) })
	}
	wg.Wait()
	for i := range results {
		require.NoError(t, failures[i])
		require.NotZero(t, results[i].ID)
		require.Equal(t, results[0].ID, results[i].ID)
		require.Equal(t, "hello", results[i].Content)
		require.Equal(t, results[0].ID, pushed[i], "a repeated push carries the same message id")
	}
	require.Equal(t, int64(1), stored())

	_, err := u.Send(ctx, dto.SendChatRequest{RecipientID: 9, Content: "other", ClientMessageID: "phone-1"})
	require.Error(t, err)
	require.Equal(t, http.StatusConflict, errkit.GetHTTPError(err).HTTPCode)

	other, err := u.Send(ctxuserauth.Set(ctx, &dto.UserAuth{ID: 8}), req)
	require.NoError(t, err, "another sender may use the same id")
	require.NotEqual(t, results[0].ID, other.ID)
	for range 2 {
		_, err = u.Send(ctx, dto.SendChatRequest{RecipientID: 9, Content: "hello"})
		require.NoError(t, err, "messages without an id are never merged")
	}
	require.Equal(t, int64(4), stored())
}

func TestConversationUnreadPostgres(t *testing.T) {
	cfg, db := testkit.DisposableSchema(t)
	require.NoError(t, db.Exec("CREATE TABLE chats (LIKE public.chats INCLUDING ALL)").Error)
	chats := repository.NewChatRepository(cfg)
	ctx := context.Background()
	for _, chat := range []entity.Chat{
		{SenderID: 8, RecipientID: 7, Content: "one"},
		{SenderID: 8, RecipientID: 7, Content: "two"},
		{SenderID: 9, RecipientID: 7, Content: "three"},
		{SenderID: 7, RecipientID: 9, Content: "outgoing"},
		{SenderID: 8, RecipientID: 9, Content: "between others"},
	} {
		require.NoError(t, chats.Create(ctx, db, &chat))
	}
	deleted := entity.Chat{SenderID: 9, RecipientID: 7, Content: "deleted"}
	require.NoError(t, chats.Create(ctx, db, &deleted))
	require.NoError(t, db.Delete(&deleted).Error)

	check := func(want map[int64]int64) {
		t.Helper()
		list := entity.ConversationList{}
		require.NoError(t, chats.ListConversations(ctx, db, &list, 7, time.Time{}, 0, 100))
		got, sum := map[int64]int64{}, int64(0)
		for _, conversation := range list {
			got[conversation.PeerID] = conversation.UnreadCount
			sum += conversation.UnreadCount
		}
		require.Equal(t, want, got)
		total, err := chats.CountUnread(ctx, db, 7)
		require.NoError(t, err)
		require.Equal(t, total, sum)
	}
	check(map[int64]int64{8: 2, 9: 1})
	_, err := chats.MarkThreadRead(ctx, db, 7, 8, time.Now())
	require.NoError(t, err)
	check(map[int64]int64{8: 0, 9: 1})
}
