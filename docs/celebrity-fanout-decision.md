# Celebrity fan-out — design decision

## Problem (verified in code)

- `imageusecase.NotifyFollowerOnUpload` loads all followers and calls
  `NotifUsecase.Notify` per follower; first error aborts the loop.
- `notifusecase.createAndPush` writes one row + one actor lookup + one
  websocket publish per follower, and a publish failure also aborts.
- Fan-out rows today carry `ImageID=0`: `NotifyFollowerOnUploadRequest`
  has no image ID and the converter drops `event.ID`.

## Proposals compared

| Point | A | B | Winner |
| --- | --- | --- | --- |
| Threshold | 10,000 | 10,000 | 10,000 (both) |
| Count source | `UserStat.FollowerCount` | same | same |
| ImageID plumbing | fix | fix | fix |
| Error semantics | continue-on-error, return nil | same | same |
| Celebrity push | none | none | none |
| Pull query | single join query | two-step (IDs then posts) | A: one query, less code |
| Lookback window | 30d, clamp 365 | 7d | A 30d: 7d drops posts for inactive users too fast |
| Seen state | watermark column; seen items stay visible with `is_read=true` | watermark; seen celebrity items excluded from list | A: preserves list history; brief: "not shown as new" = `is_read=true`, not removal |
| Cursor | negative synthetic ID `-image.ID`; rows keyset on `< (ts, id)` needs `cursorID != 0` guard | new `Src` field on shared `pagination.Cursor` + per-stream keysets | A signed-ID: no shared-cursor change; B's rank logic equivalent but wider blast radius |
| Merge order | `(CreatedAt desc, effID desc)`, rows before synthetics at equal ts | `(CreatedAt, rank, id)` | identical total order |
| Dedupe | `NOT EXISTS` on `(user_id, actor_id, image_id)` | `NOT EXISTS` on `(user_id, image_id)` | A (actor-scoped, matches row shape) |
| CountUnread | rows + unseen pull count | same | same |

## Winner: merged design

- Config: `notifications.celebrity_follower_threshold` (default 10000),
  `notifications.celebrity_recent_days` (default 30, clamp 365), following
  the outbox getter pattern in `internal/config`.
- Write: celebrity author (stat count >= threshold) → log, return nil, zero
  rows/pushes/follower load. Normal path adds `ImageID` plumbing and
  continue-on-error: redelivering the whole event would duplicate the rows
  that succeeded, so each failed follower gets its own `image.uploaded` event
  with `recipient_id`, queued in the same transaction. That event uses the
  normal retry and DLQ path.
- Read: one pull query (follow subquery joined to `user_stats` at/above
  threshold, `created_at > since`, `NOT EXISTS` dedupe, keyset, limit).
  `since = max(watermark, now-recentDays)`. Merge-sort rows + pulls by
  `(CreatedAt desc, effectiveID desc)`; synthetic `ID = -image.ID`.
- Seen: `users.notification_pull_seen_at` (nullable). `List` never writes
  it. `MarkAllRead` sets `now()`; `MarkRead(-id)` sets image `CreatedAt`,
  forward-only. Synthetic `IsRead = CreatedAt <= watermark`.
- Cursor: existing `{created_at, id}`; negative `id` = celebrity page end.
  Pull keyset translates to `(created_at, -id) < (?, ?)`; row keyset guard
  `cursorID != 0`. Pre-deploy positive cursors stay valid.
- Migration: add watermark column + `images(created_at desc, id desc)`
  partial index. Legacy `image_id=0` rows may duplicate for one window
  after deploy; self-healing.
- Known limits: no websocket/badge push for celebrities until list/count
  is polled; threshold flapping can drop pull-era posts when an author
  falls below threshold; stat counter is eventually consistent.

## Tests (RED first)

- Write path: celebrity skips fan-out; normal fans out with `ImageID`;
  one follower failure does not abort others.
- Read path: pull merged/sorted with seen item `is_read=true`; pagination
  across sources via negative cursor, no dup/skip; normal-only regression;
  `MarkRead(-id)` / `MarkAllRead` watermark; `CountUnread` includes unseen.
- Config: defaults and clamp.
