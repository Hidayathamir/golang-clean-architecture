package main

// txScopedDBMethods lists the usecase methods that must resolve the DB via
// ctxtx.DB(ctx, u.DB) so their writes join the de-dup transaction. A bare u.DB
// there silently runs outside that transaction and reintroduces the loss the
// transactional wrapper removed.
//
// The reason this list lives in its own file is because it names project
// domain code, while every other file in this package is layer rules shared by
// all projects: syncrules skips this file, so a synced project keeps its own
// list instead of inheriting the template's demo domain.
var txScopedDBMethods = map[string][]string{
	"internal/usecase/notifusecase/notif_usecase_impl.go": {"createAndPush", "SyncMentions", "SyncTags"},
	"internal/usecase/imageusecase/image_usecase_impl.go": {"NotifyFollowerOnUpload", "reconcileLikeCount", "BatchUpdateImageCommentCount"},
	"internal/usecase/userusecase/user_usecase_impl.go":   {"reconcileFollowStats"},
}
