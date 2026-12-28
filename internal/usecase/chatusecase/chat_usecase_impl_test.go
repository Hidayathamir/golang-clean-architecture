package chatusecase_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/chatusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/ctx/ctxuserauth"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestChatUsecaseImpl_CountUnread_Success(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	chatRepository := &mock.ChatRepositoryMock{}
	u := &chatusecase.ChatUsecaseImpl{DB: gormDB, ChatRepository: chatRepository}
	chatRepository.CountUnreadFunc = func(ctx context.Context, db *gorm.DB, userID int64) (int64, error) {
		require.Equal(t, int64(7), userID)
		return 3, nil
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	res, err := u.CountUnread(ctx)
	require.Nil(t, err)
	require.Equal(t, int64(3), res.UnreadCount)
}

func TestChatUsecaseImpl_GetThread_Success(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	chatRepository := &mock.ChatRepositoryMock{}
	u := &chatusecase.ChatUsecaseImpl{DB: gormDB, ChatRepository: chatRepository}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	chatRepository.FindThreadFunc = func(ctx context.Context, db *gorm.DB, list *entity.ChatList, userID, peerID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error {
		require.Equal(t, int64(7), userID)
		require.Equal(t, int64(9), peerID)
		*list = entity.ChatList{
			{ID: 2, SenderID: 9, RecipientID: 7, Content: "yo", CreatedAt: base.Add(time.Hour)},
			{ID: 1, SenderID: 7, RecipientID: 9, Content: "hey", CreatedAt: base},
		}
		return nil
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	res, err := u.GetThread(ctx, dto.GetThreadRequest{PeerID: 9, Page: dto.PageRequest{}})
	require.Nil(t, err)
	require.Len(t, res.Data, 2)
	require.Equal(t, "yo", res.Data[0].Content)
}

func TestChatUsecaseImpl_ListConversations_Success(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	chatRepository := &mock.ChatRepositoryMock{}
	userRepository := &mock.UserRepositoryMock{}
	u := &chatusecase.ChatUsecaseImpl{
		DB:             gormDB,
		ChatRepository: chatRepository,
		UserRepository: userRepository,
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	chatRepository.ListConversationsFunc = func(ctx context.Context, db *gorm.DB, list *entity.ConversationList, userID int64, _ time.Time, _ int64, _ int) error {
		require.Equal(t, int64(7), userID)
		*list = entity.ConversationList{
			{PeerID: 9, LastChat: entity.Chat{ID: 1, SenderID: 9, RecipientID: 7, Content: "hi", CreatedAt: base}, LastChatAt: base},
		}
		return nil
	}
	userRepository.FindByIDsFunc = func(ctx context.Context, db *gorm.DB, userList *entity.UserList, ids []int64) error {
		require.ElementsMatch(t, []int64{9}, ids)
		*userList = entity.UserList{{ID: 9, Name: "Peer", Username: "peer"}}
		return nil
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	res, err := u.ListConversations(ctx, dto.ListConversationsRequest{})
	require.Nil(t, err)
	require.Len(t, res.Data, 1)
	require.Equal(t, "Peer", res.Data[0].PeerName)
	require.Equal(t, "peer", res.Data[0].PeerUsername)
	require.Equal(t, "hi", res.Data[0].LastChat.Content)
}

func TestChatUsecaseImpl_MarkRead_Success(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	chatRepository := &mock.ChatRepositoryMock{}
	u := &chatusecase.ChatUsecaseImpl{DB: gormDB, ChatRepository: chatRepository}
	chatRepository.MarkThreadReadFunc = func(ctx context.Context, db *gorm.DB, userID, peerID int64, readAt time.Time) (int64, error) {
		require.Equal(t, int64(7), userID)
		require.Equal(t, int64(9), peerID)
		return 2, nil
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	err := u.MarkRead(ctx, dto.MarkChatReadRequest{PeerID: 9})
	require.Nil(t, err)
}

func TestChatUsecaseImpl_Send_Success(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	chatRepository := &mock.ChatRepositoryMock{}
	userRepository := &mock.UserRepositoryMock{}
	publisher := &mock.ChatNotificationPublisherMock{}
	u := &chatusecase.ChatUsecaseImpl{
		DB:                        gormDB,
		ChatRepository:            chatRepository,
		UserRepository:            userRepository,
		ChatNotificationPublisher: publisher,
	}
	userRepository.FindByIDFunc = func(ctx context.Context, db *gorm.DB, user *entity.User, id int64) error {
		user.ID = id
		user.Name = "Peer"
		return nil
	}
	var created *entity.Chat
	chatRepository.CreateFunc = func(ctx context.Context, db *gorm.DB, chat *entity.Chat) error {
		chat.ID = 1
		created = chat
		return nil
	}
	var published dto.NotificationResponse
	publisher.PublishFunc = func(ctx context.Context, userID int64, notification dto.NotificationResponse) error {
		require.Equal(t, int64(9), userID)
		published = notification
		return nil
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7, Name: "Sender"})
	res, err := u.Send(ctx, dto.SendChatRequest{RecipientID: 9, Content: "hello"})
	require.Nil(t, err)
	require.Equal(t, int64(7), created.SenderID)
	require.Equal(t, int64(9), created.RecipientID)
	require.Equal(t, "hello", res.Content)
	require.Equal(t, int64(1), published.ID)
	require.Equal(t, int64(7), published.ActorID)
	require.Equal(t, "Sender", published.ActorName)
}

func TestChatUsecaseImpl_Send_SelfFails(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	u := &chatusecase.ChatUsecaseImpl{
		DB:                        gormDB,
		ChatRepository:            &mock.ChatRepositoryMock{},
		UserRepository:            &mock.UserRepositoryMock{},
		ChatNotificationPublisher: &mock.ChatNotificationPublisherMock{},
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	_, err := u.Send(ctx, dto.SendChatRequest{RecipientID: 7, Content: "hi"})
	require.NotNil(t, err)
}

func TestChatInputLimits(t *testing.T) {
	gormDB, _ := newFakeDB(t)
	chats := &mock.ChatRepositoryMock{CreateFunc: func(context.Context, *gorm.DB, *entity.Chat) error { return nil }}
	u := &chatusecase.ChatUsecaseImpl{
		DB: gormDB, ChatRepository: chats,
		UserRepository:            &mock.UserRepositoryMock{FindByIDFunc: func(context.Context, *gorm.DB, *entity.User, int64) error { return nil }},
		ChatNotificationPublisher: &mock.ChatNotificationPublisherMock{PublishFunc: func(context.Context, int64, dto.NotificationResponse) error { return nil }},
	}
	ctx := ctxuserauth.Set(context.Background(), &dto.UserAuth{ID: 7})
	rejected := func(err error) {
		t.Helper()
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, errkit.GetHTTPError(err).HTTPCode)
	}
	for _, req := range []dto.SendChatRequest{
		{RecipientID: 9, Content: strings.Repeat("é", 2001)},
		{RecipientID: 9, Content: " \n\t "},
		{RecipientID: 0, Content: "hi"},
		{RecipientID: -9, Content: "hi"},
		{RecipientID: 9, Content: "hi", ClientMessageID: strings.Repeat("x", 65)},
	} {
		_, err := u.Send(ctx, req)
		rejected(err)
	}
	for _, peer := range []int64{0, -9} {
		rejected(u.MarkRead(ctx, dto.MarkChatReadRequest{PeerID: peer}))
		_, err := u.GetThread(ctx, dto.GetThreadRequest{PeerID: peer})
		rejected(err)
	}
	require.Empty(t, chats.CreateCalls())

	_, err := u.Send(ctx, dto.SendChatRequest{RecipientID: 9, Content: "  " + strings.Repeat("é", 2000) + "  "})
	require.NoError(t, err)
	require.Len(t, chats.CreateCalls(), 1)
	require.Equal(t, strings.Repeat("é", 2000), chats.CreateCalls()[0].Chat.Content)
}
