package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/column"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *ChatRepositoryImpl) Create(ctx context.Context, db *gorm.DB, chat *entity.Chat) error {
	result := db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(chat)
	if result.Error != nil {
		return errkit.AddFuncName(result.Error, "repository.(*ChatRepositoryImpl).Create")
	}
	if result.RowsAffected == 0 {
		return errkit.AddFuncName(ErrAlreadyExists, "repository.(*ChatRepositoryImpl).Create")
	}
	return nil
}

func (r *ChatRepositoryImpl) FindByClientMessageID(ctx context.Context, db *gorm.DB, chat *entity.Chat, senderID int64, clientMessageID string) error {
	err := db.WithContext(ctx).
		Where(column.SenderID.Eq(senderID)).
		Where(column.ClientMessageID.Eq(clientMessageID)).
		Take(chat).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ChatRepositoryImpl).FindByClientMessageID")
	}
	return nil
}

func (r *ChatRepositoryImpl) FindThread(ctx context.Context, db *gorm.DB, chatList *entity.ChatList, userID, peerID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	wherePair, argPair := column.SenderID.Eq(userID)
	whereRecipient, argRecipient := column.RecipientID.Eq(peerID)
	whereReverse, argReverse := column.SenderID.Eq(peerID)
	whereSender, argSender := column.RecipientID.Eq(userID)
	query := db.WithContext(ctx).
		Where(db.Where(wherePair, argPair).Where(whereRecipient, argRecipient).Or(db.Where(whereReverse, argReverse).Where(whereSender, argSender))).
		Order(column.CreatedAt.Desc()).
		Order(column.ID.Desc()).
		Limit(limit)
	if cursorID > 0 {
		whereKeyset, argCreatedAt, argID := column.KeysetBefore(cursorCreatedAt, cursorID)
		query = query.Where(whereKeyset, argCreatedAt, argID)
	}
	err := query.Find(chatList).Error
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ChatRepositoryImpl).FindThread")
	}
	return nil
}

// ListConversations returns one row per peer the user has exchanged chats with,
// carrying the latest chat and the number of unread chats from that peer. The
// subquery picks the newest chat id per peer. The most recent peer comes first.
func (r *ChatRepositoryImpl) ListConversations(ctx context.Context, db *gorm.DB, conversations *entity.ConversationList, userID int64, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	const q = `
select
    c.id,
    c.sender_id,
    c.recipient_id,
    c.content,
    c.read_at,
    c.created_at,
    c.updated_at,
    t.unread_count
from chats c
join (
    select
        case when sender_id = ? then recipient_id else sender_id end as peer_id,
        max(id) as last_id,
        count(*) filter (where recipient_id = ? and read_at is null) as unread_count
    from chats
    where deleted_at is null and (sender_id = ? or recipient_id = ?)
    group by peer_id
) t on t.last_id = c.id
where c.deleted_at is null and (?::bigint = 0 or (c.created_at, c.id) < (?, ?))
order by c.created_at desc, c.id desc
limit ?`
	*conversations = entity.ConversationList{}
	rows, err := db.WithContext(ctx).Raw(q, userID, userID, userID, userID, cursorID, cursorCreatedAt, cursorID, limit).Rows()
	if err != nil {
		return errkit.AddFuncName(err, "repository.(*ChatRepositoryImpl).ListConversations")
	}
	defer func() {
		_ = rows.Close()
	}()
	for rows.Next() {
		conversation := entity.Conversation{}
		err = rows.Scan(
			&conversation.LastChat.ID,
			&conversation.LastChat.SenderID,
			&conversation.LastChat.RecipientID,
			&conversation.LastChat.Content,
			&conversation.LastChat.ReadAt,
			&conversation.LastChat.CreatedAt,
			&conversation.LastChat.UpdatedAt,
			&conversation.UnreadCount,
		)
		if err != nil {
			return errkit.AddFuncName(err, "repository.(*ChatRepositoryImpl).ListConversations")
		}
		if conversation.LastChat.SenderID == userID {
			conversation.PeerID = conversation.LastChat.RecipientID
		} else {
			conversation.PeerID = conversation.LastChat.SenderID
		}
		conversation.LastChatAt = conversation.LastChat.CreatedAt
		*conversations = append(*conversations, conversation)
	}
	if rows.Err() != nil {
		return errkit.AddFuncName(rows.Err(), "repository.(*ChatRepositoryImpl).ListConversations")
	}
	return nil
}

func (r *ChatRepositoryImpl) MarkThreadRead(ctx context.Context, db *gorm.DB, userID, peerID int64, readAt time.Time) (int64, error) {
	whereRecipient, argRecipient := column.RecipientID.Eq(userID)
	whereSender, argSender := column.SenderID.Eq(peerID)
	result := db.WithContext(ctx).
		Model(&entity.Chat{}).
		Where(whereRecipient, argRecipient).
		Where(whereSender, argSender).
		Where(column.ReadAt.IsNull()).
		Update(column.ReadAt.Str(), sql.NullTime{Time: readAt, Valid: true})
	if result.Error != nil {
		return 0, errkit.AddFuncName(result.Error, "repository.(*ChatRepositoryImpl).MarkThreadRead")
	}
	return result.RowsAffected, nil
}

func (r *ChatRepositoryImpl) CountUnread(ctx context.Context, db *gorm.DB, userID int64) (int64, error) {
	var total int64
	whereRecipient, argRecipient := column.RecipientID.Eq(userID)
	err := db.WithContext(ctx).
		Model(&entity.Chat{}).
		Where(whereRecipient, argRecipient).
		Where(column.ReadAt.IsNull()).
		Count(&total).Error
	if err != nil {
		return 0, errkit.AddFuncName(err, "repository.(*ChatRepositoryImpl).CountUnread")
	}
	return total, nil
}
