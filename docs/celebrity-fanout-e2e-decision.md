# Celebrity fan-out e2e — decision

## Proposals compared

| Point | A | B | Winner |
| --- | --- | --- | --- |
| Tests | 3 funcs: normal, celebrity pull+zero, mark-read | 2 funcs: normal, one sequential celebrity scenario | A split: isolated failures, same steps |
| Threshold crossing | set `follower_count=10000` after settle | upsert to 10000 after settle | B upsert: row may not exist yet |
| Zero-row barrier | drain + sustained poll | `message_idempotency` row for consumer group + drain | B barrier: proves consumer ran, not just quiet DB |
| Waits | `waitFor*` 15s + `eventually` 30s | `eventually` 30s only | B: single 30s poll helper |
| RED | db13a40 worktree, stop/run-all swap | same | same |

## Winner

- File `test/e2etest/celebrity_fanout_test.go`, package `e2etest`, reusing
  existing helpers (`registerAndLoginUser`, `followUser`,
  `uploadImageWithCaption`, `listNotifications`, `getUnreadCount`,
  `markNotificationRead`, `markAllNotificationsRead`, `eventually`,
  `ClearAll`, `WaitForAsyncEventsToDrain`).
- Celebrity setup: real follow → wait `follower_count==1` in DB (batch-stats
  consumer settled; late reconcile would reset a bump) → upsert
  `follower_count=10000` → re-read `==10000` before upload. No config edit;
  production default stays 10000. No follows of the celebrity after bump.
- Zero-row proof: wait for `message_idempotency` row
  (`image.uploaded.notify-followers`) at/after upload time for this post,
  drain outbox, then assert zero `new_post` rows (broad + scoped).
- Cases: (b) normal row+API; (a)+(d) celebrity pull item + zero rows +
  unread 1; (c) mark `-imageID` read → `is_read=true`, unread 0; post 2
  unread again; mark-all → 0.
- RED: same test file copied into a db13a40 worktree (no feature-only
  symbols), servers swapped via `make stop-all`/`make run-all`; expect
  timeout/404/count failures. Main never left red.
