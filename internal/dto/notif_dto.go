package dto

type NotifyRequest struct {
	UserID  int64  `json:"user_id"`
	ActorID int64  `json:"actor_id"`
	Type    string `json:"type"`
	ImageID int64  `json:"image_id"`
	Message string `json:"message"`
}

type NotifEvent struct {
	UserID  int64  `json:"user_id"`
	Message string `json:"message"`
}

type MentionSyncEvent struct {
	SourceType string `json:"source_type"`
	SourceID   int64  `json:"source_id"`
}

type SyncMentionsRequest struct {
	SourceType string
	SourceID   int64
}

type SyncNotificationMentionsRequest struct {
	SourceType string
	SourceID   int64
	ActorID    int64
	ImageID    int64
	UserIDs    []int64
}

type SyncNotificationTagsRequest struct {
	ImageID int64
	ActorID int64
	UserIDs []int64
}
