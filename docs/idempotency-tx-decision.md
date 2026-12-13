# Idempotency: same-transaction dedupe decision

Status: design only. No code in this change. Branch: `fix/idempotency-same-tx`.

## 1. Problem

`IdempotencyHandlerSingle/Batch` (`internal/inbound/messaging/idempotency.go`)
insert the dedupe row with `IdempotencyUsecase.InsertIfNotExists` on `u.DB`
(autocommit) **before** the handler runs, then delete it if the handler
returns an error (`clearIdempotencyKey`).

- Handler error: rollback-by-delete works (row removed, redelivery re-runs).
- **Process crash / kill between insert and handler completion: row stays,
  handler writes never happen, redelivery is duplicate-skipped and the Kafka
  offset commits. Message lost.** Row lingers until the cleaner (7 days),
  blocking any redelivery in that window.
- Panic path is covered (`callHandler` in `consumer.go` converts panic to
  error, then delete-on-error runs). Crash (SIGKILL, OOM, power) is not.

Goal: dedupe row and handler DB writes commit in **one transaction**, so a
crash anywhere pre-commit rolls both back and redelivery re-executes.

## 2. Handler classification

Routes: `internal/inbound/messaging/route/route_messaging.go` (primary +
`...Retry` groups reuse the same consumer methods). Wrappers checked by
`scripts/checkrules` (`checkConsumerIdempotency`); allowlist =
`ImageUploadedSyncSearch`, `ImageUploadedSyncSearchRetry`.

### DB-write handlers (join the dedupe tx)

| Consumer handler | Usecase method | DB writes |
|---|---|---|
| `UserConsumer.NotifyUserBeingFollowed` (+Retry) | `userusecase.NotifyUserBeingFollowed` → `notifusecase.Notify/createAndPush` | `NotificationRepository.Create` |
| `ImageConsumer.NotifyFollowerOnUpload` (+Retry) | `imageusecase.NotifyFollowerOnUpload` → `NotifUsecase.Notify` × followers | N × `Notification.Create` (per-follower errors currently swallowed) |
| `ImageConsumer.NotifyUserImageLiked` (+Retry) | `imageusecase.NotifyUserImageLiked` → `notifusecase.Notify` | `Notification.Create` |
| `ImageConsumer.NotifyUserImageCommented` (+Retry) | `imageusecase.NotifyUserImageCommented` → `notifusecase.Notify` | `Notification.Create` |
| `NotifConsumer.Notify` (+Retry) | `notifusecase.Notify/createAndPush` | `Notification.Create` |
| `ImageConsumer.SyncMentions` (+Retry) | `imageusecase.SyncMentions` → `notifusecase.SyncMentions` | `DeleteMentionsExceptUsers`, `CreateMentionIfAbsent` |
| `UserConsumer.BatchUpdateUserFollowStats` (batch) | `userusecase.BatchUpdateUserFollowStats/reconcileFollowStats` | `UserStatRepository.Increment*ByID` (delta-recomputed: convergent) |
| `UserConsumer.UpdateUserFollowStats` (retry-single) | delegates to batch above with 1 record | same |
| `ImageConsumer.BatchUpdateImageLikeCount` (batch) | `imageusecase.BatchUpdateImageLikeCount/reconcileLikeCount` | `IncrementLikeCountByID` (delta-recomputed: convergent) |
| `ImageConsumer.UpdateImageLikeCount` (retry-single) | delegates to batch above | same |
| `ImageConsumer.BatchUpdateImageCommentCount` (batch) | `imageusecase.BatchUpdateImageCommentCount` | `IncrementCommentCountByID` by event count (**not convergent: re-run double-counts**) |
| `ImageConsumer.UpdateImageCommentCount` (retry-single) | delegates to batch above | same |

All the `Notify*` paths also call `NotificationPublisher.Publish` (Redis,
`internal/outbound/cache`) **inside** the usecase, after the DB insert,
propagating its error. That ordering must change (see §4): publish is an
external effect and must move after commit.

### External-only handlers (cannot join a tx)

| Consumer handler | Usecase method | Effect | Dedupe strategy |
|---|---|---|---|
| `EmailConsumer.SendVerificationEmail` (+Retry) | `userusecase.SendEmailVerification` → `email.Sender.SendVerificationEmail` (SMTP) | No DB write | **Post-success marker** (§4) |
| `ImageConsumer.CleanupDeletedImageStorage` (+Retry) | `imageusecase.CleanupDeletedImageStorage` → `S3Client.DeleteObject` | No DB write | **Allowlist, drop wrapper**: S3 `DeleteObject` on an absent key succeeds, so re-delete on redelivery is a no-op |

Email note: `email_sender_impl.go` derives a **stable `Message-ID`** from
recipient + token, so a re-send produces the same Message-ID and downstream
dedupers drop the copy. Pre-insert dedupe is the wrong trade here: it
prevents duplicate mail but loses the mail entirely on crash-before-send
(user can never verify). Loss ≫ duplicate (duplicate is benign, and
Message-ID dedupe is a second guard). Post-insert marker preserves the
fast-path skip for completed sends without the loss window.

### Read-only / idempotent-by-nature (already allowlisted, unchanged)

| Consumer handler | Usecase method | Why safe unwrapped |
|---|---|---|
| `ImageConsumer.SyncImageToElasticsearch` (+Retry) | `imageusecase.SyncImageToElasticsearch` | DB read + ES `IndexImage` upsert of the same document; converges under replay |

## 3. Options

### (a) Explicit `*gorm.DB` param on usecase methods

`Notify(ctx, tx, req)`, `BatchUpdateImageLikeCount(ctx, tx, req)`, …

- Matches house style: repositories already take `db *gorm.DB`; HTTP usecases
  use `u.DB.Transaction(func(tx){ repo(ctx, tx, …) })`.
- Rejected: the tx must flow inbound → consumer → usecase →
  nested usecase (`Image → Notif`, `User → Notif`, `Image.SyncMentions →
  Notif.SyncMentions`, fan-out loop, batch reconciles). The consumer handler
  type `ConsumerHandlerSingle func(ctx, record)` has no tx slot, so (a)
  forces either a handler-type change across `consumer.go`/loops/tests or
  new `…Tx` consumer variants, plus signature churn on ~9 methods across
  three usecase interfaces and every caller (incl. tests). Largest blast
  radius for the same atomicity.

### (b) Tx-scoped context

Tx carried in ctx (precedent: `pkg/ctx/ctxuserauth`); usecases resolve
`ctxtx.DB(ctx, u.DB)` and fall back to `u.DB` when no tx is present.

- Zero signature changes; nested usecase calls inherit the tx for free;
  decorators pass ctx through unchanged; HTTP callers of shared methods are
  unaffected (fallback = today's autocommit behaviour).
- Risk: implicit. A future DB-writing usecase that forgets the resolution
  silently runs outside the tx and reintroduces the bug. Mitigation: the
  resolution replaces `u.DB` in exactly the §2 methods (small, reviewable
  set), and `RunDedupeTx` is the only place a tx is created.

### (c) Dedupe insert inside the handler's tx via callback/closure

Wrapper passes `func(tx) error` to the usecase; usecase inserts dedupe first,
runs writes, commits.

- Correct ownership idea, but alone it cannot reach the repositories: the
  handler is an opaque `func(ctx, record)`, so (c) still needs (a) or (b)
  plumbing underneath. As a standalone option it collapses into (a)/(b).

### Winner: (b) plumbing + (c) ownership

`IdempotencyUsecase` owns the tx lifecycle (`RunDedupeTx` closure, §4).
Inbound keeps orchestrating wrappers and never touches `*gorm.DB`
(inbound → usecase only; repositories untouched, they already take the db
param). Pure (a) rejected per above; pure (c) is the ownership half of the
winner.

Batch / retry / fail-open / cleaner under the winner:

- **Batch:** one tx for the whole poll batch — all dedupe inserts + all
  updates commit or roll back together. Per-record tx rejected: the batch
  DTOs aggregate counts per image/user across records, so provenance is
  already lost, and `consumeEventBatch` commits/rewinds per batch anyway.
  Whole-batch is also what makes the non-convergent comment counter safe.
- **Retry:** unchanged shape. `produceToRetry` preserves `x-idempotency-key`;
  retry groups dedupe under their own consumer-group key via the same
  `RunDedupeTx` path. Handler error rolls back; exhausted/non-retryable →
  DLQ as today (`consumer.go` untouched).
- **Fail-open:** preserved, centralised in `RunDedupeTx`. No key header →
  handler bare (today's behaviour). Tx-begin or dedupe-insert infra error →
  log, run handler bare on `u.DB` (no dedupe), exactly today's fallback.
- **Cleaner:** unchanged (`DeleteOlderThan(7d)`, separate binary). Rows now
  exist only post-commit, so no crash-orphaned rows block redelivery; an
  in-flight tx row is invisible to the cleaner by construction.

## 4. Winner design

### API sketch

New package `pkg/ctx/ctxtx` (mirrors `pkg/ctx/ctxuserauth`):

```go
package ctxtx

func WithTx(ctx context.Context, tx *gorm.DB) context.Context // tx + empty hook list
func DB(ctx context.Context, fallback *gorm.DB) *gorm.DB        // tx if present else fallback
func HasTx(ctx context.Context) bool
func AfterCommit(ctx context.Context, fn func())                // run immediately if no tx
func RunAfterCommitHooks(ctx context.Context)                   // drain post-commit; swallow panics
```

`internal/usecase/idempotencyusecase` interface additions (impl owns `DB`):

```go
type Meta struct {
    Key, ConsumerGroup, Topic string
    Partition                 int32
    Offset                    int64
}

// Duplicate → fn not run, returns (true, nil). Infra error on begin/insert →
// fail-open: fn runs bare (no tx in ctx), its error returned.
// Handler error → rollback, returned. Success → commit, then hooks.
RunDedupeTx(ctx context.Context, m Meta, fn func(ctx context.Context) error) (duplicate bool, err error)

// Batch: inserts every key in one tx, excludes duplicates from fresh,
// runs fn once. Zero fresh → rollback empty tx, nil. Infra error → fn bare with all metas.
RunDedupeTxBatch(ctx context.Context, metas []Meta, fn func(ctx context.Context, fresh []Meta) error) (err error)

InsertIfNotExists(ctx context.Context, key, consumerGroup, topic string, partition int32, offset int64) (bool, error) // existing, autocommit — post-insert class + tests
DeleteOlderThan(ctx context.Context, age time.Duration) (int64, error) // existing, cleaner
```

Wrapper changes (`internal/inbound/messaging/idempotency.go`), route names
unchanged for the tx class (no `checkrules` breakage there):

```go
// Single (tx class)
usecase.RunDedupeTx(ctx, meta(record, group), func(txCtx) error { return handler(txCtx, record) })

// Batch (tx class): wrapper keeps the parallel []Meta, rebuilds filtered records from fresh
usecase.RunDedupeTxBatch(ctx, metas, func(txCtx, fresh) error { return handler(txCtx, filter(records, fresh)) })

// Post-insert (external class, email only)
IdempotencyHandlerSinglePostInsert(usecase, group, handler):
    err := handler(ctx, record); if err != nil { return err }        // no row written
    if _, err := usecase.InsertIfNotExists(ctx, …); err != nil { log } // fail-open
    return nil
```

### Tx lifecycle and ownership

- **Owner:** `IdempotencyUsecaseImpl.RunDedupeTx*` — `u.DB.Transaction`-style
  begin, dedupe insert as first statement(s) (`ON CONFLICT DO NOTHING`,
  existing repo method called with the tx), handler closure, commit/rollback.
- Handler usecases never begin/commit; they resolve `ctxtx.DB(ctx, u.DB)`
  instead of `u.DB` in: `notifusecase.createAndPush`,
  `notifusecase.SyncMentions`, `imageusecase.NotifyFollowerOnUpload`,
  `imageusecase.BatchUpdateImageLikeCount/reconcileLikeCount`,
  `imageusecase.BatchUpdateImageCommentCount`,
  `userusecase.BatchUpdateUserFollowStats/reconcileFollowStats`.
  `imageusecase.SyncMentions → notifusecase.SyncMentions` shares ctx, no change.
- **Duplicate:** `RowsAffected == 0` → rollback (nothing written yet), return nil.
- **Commit error:** return the error (consumer routes to retry). Ambiguous
  commit (writes landed despite error) can still duplicate on the retry
  group, whose dedupe key is scoped to its own group — accepted rare window,
  logged; strictly better than today's certain loss window. See §6.

### External effects: publish after commit

`NotificationPublisher.Publish` (Redis) currently runs pre-return inside
`createAndPush`/`SyncMentions` and its error aborts the handler. Under a
wrapper-owned tx the usecase cannot know the commit point, so:

- DB writes stay in-tx; `Publish` moves to `ctxtx.AfterCommit(ctx, func(){…})`
  (collect per notification; fan-out collects all, publishes after commit).
- Hook runs in `RunDedupeTx` after successful commit, before returning nil
  (hence before Kafka offset commit). Hook error → **log only, never
  returned**: returning it cannot re-run the handler (dedupe row committed →
  skip), it would only poison the offset path. Push-loss on crash between
  commit and hook leaves the notification row persisted and pull-visible —
  acceptable best-effort push semantics, and removes today's
  publish-failed → redeliver → duplicate-row path.
- With no tx in ctx (HTTP/internal callers), `AfterCommit` runs immediately —
  current behaviour preserved.

Behaviour change to flag: `NotifyFollowerOnUpload` swallows per-follower
`Notify` failures today. Inside one tx, a failed statement poisons the tx
(Postgres aborted state), so swallow-and-continue is impossible. Winner:
first follower DB error aborts the tx (rollback = clean redo on redelivery).
Publish failures no longer abort (post-commit, log-only), which were the
common case. Savepoints per follower rejected for now (complexity); §6.

### Delete-on-error per class

| Class | Delete-on-error |
|---|---|
| Tx class (single + batch) | **Removed** — rollback replaces it |
| Email post-insert | N/A — no pre-insert; handler error writes no row |
| S3 cleanup (allowlisted), ES sync (allowlisted) | N/A — no wrapper |

Consequence: `IdempotencyUsecase.Delete` (and repo `Delete`, whose only
caller was `clearIdempotencyKey`) becomes dead. Remove both in this change
(see §5); `DeleteOlderThan` stays for the cleaner.

## 5. Migration / test plan

### RED test (reproduce crash-loss first)

Two levels; both fail against today's API/behaviour:

1. `internal/usecase/idempotencyusecase` (sqlmock, existing `helper_test.go`
   harness): `RunDedupeTx` with fn returning error → expect `BEGIN` +
   dedupe `INSERT` + `ROLLBACK`, and a second `RunDedupeTx` with same key
   executes fn again. Fails to compile today (method does not exist) = RED;
   encodes "crash/error before commit leaves no row".
   Companion: fn succeeds → `COMMIT`; duplicate key → fn not run.
2. `internal/inbound/messaging/idempotency_test.go`: handler succeeds →
   row kept, redelivery skipped; handler errors → redelivery executes
   **without any `Delete` call** (assert mock `DeleteFunc` absent/fails if
   called); batch error → whole batch re-executes. Rewrite the four
   existing delete-asserting tests to the rollback contract.
3. Crash simulation (wrapper level, fake transactional store): handler
   writes then the "process" aborts without returning (panic recovered by
   `callHandler`, or abandoned tx) → redelivery must execute the handler.
   Against today's autocommit-insert fake this demonstrates the loss.

### Files to change

- `pkg/ctx/ctxtx/` — new package (tx + hooks in ctx).
- `internal/usecase/idempotencyusecase/idempotency_usecase.go` (+impl):
  `Meta`, `RunDedupeTx`, `RunDedupeTxBatch`, remove `Delete`.
- `internal/outbound/repository/idempotency_repository.go` (+impl): remove
  `Delete` (impl keeps *gorm.DB params, `InsertIfNotExists` reused in-tx).
- `internal/inbound/messaging/idempotency.go`: rewire Single/Batch to
  `RunDedupeTx*`; add `IdempotencyHandlerSinglePostInsert`; delete
  `clearIdempotencyKey`.
- `internal/inbound/messaging/route/route_messaging.go`: email (+retry) →
  post-insert wrapper; S3 cleanup (+retry) → unwrapped.
- `internal/usecase/notifusecase/notif_usecase_impl.go`:
  `ctxtx.DB(ctx, u.DB)` in `createAndPush`/`SyncMentions`; `Publish` →
  `AfterCommit`.
- `internal/usecase/imageusecase/image_usecase_impl.go`:
  `ctxtx.DB` in `NotifyFollowerOnUpload`, `reconcileLikeCount`,
  `BatchUpdateImageCommentCount`; fan-out abort-on-error.
- `internal/usecase/userusecase/user_usecase_impl.go`:
  `ctxtx.DB` in `reconcileFollowStats`.
- `scripts/checkrules/main.go`: allowlist += `ImageDeletedCleanupStorage`,
  `ImageDeletedCleanupStorageRetry`; wrapper-name recognition +=
  `IdempotencyHandlerSinglePostInsert`.
- Tests: `idempotency_test.go`, `idempotency_usecase_impl_test.go`,
  notif/image/user usecase tests (publish-order assertions under tx ctx).

No interface changes to `UserUsecase`/`ImageUsecase`/`NotifUsecase` — their
mocks stay valid. `make generate` is required for the
`IdempotencyUsecase`/`IdempotencyRepository` interface changes (moq mocks in
`internal/mock/`), plus adding the new methods to
`idempotency_usecase_mw_logger.go` per the decorator pattern (span + log, no
retry — usecase layer). Verify with `make check-rules` and
`make check-codegen` (pre-push gate). Never hand-edit `internal/mock/`/`api/`.

Rollout: single change, no migration/schema. Cleaner binary unaffected.
Rollback: revert; rows written by either version share the same table/PK.

## 6. Open questions for Agent B

1. Implicit ctx-tx vs explicit param: is silent fallback to `u.DB` when no
   tx is present acceptable, or should tx-class usecase methods require
   `HasTx` and error in consumer paths? Fallback is what keeps HTTP callers
   working — how strict do we want to be?
2. Fan-out abort semantics: abort whole `NotifyFollowerOnUpload` tx on first
   follower DB error, or savepoint per follower to preserve
   swallow-and-continue? One poison follower currently cannot block others.
3. Post-commit publish failure: log-only (proposed) vs returning error knowing
   redelivery dedupe-skips and the push is lost either way. Any metric/alert
   needed on hook failure?
4. Email class: post-insert marker (proposed) vs pure Message-ID allowlist
   (drop wrapper like S3)? Marker costs a write per send; benefit is only
   fast-path skip + observability.
5. S3 allowlist assumption: confirm MinIO + AWS `DeleteObject` on absent key
   returns success (needs a test or doc citation before dropping the wrapper).
6. Whole-batch / whole-fan-out tx size: poll batch bounds batch tx, but
   fan-out is bounded only by the celebrity threshold. Long tx + lock held
   during all follower writes — acceptable, or chunked commits?
7. Ambiguous commit error → retry-group duplicate (different dedupe scope):
   accept + log, or treat commit-error as success when outcome is unknown?
8. Remove `Delete` from usecase + repository in this change, or deprecate
   and remove separately to shrink the diff/`make generate` scope?

## 7. Agent B review

Verified against real code (not §1-6 claims). Verdict: **adopt winner (b)+(c)
with revisions R1-R10 below.** Core claim holds: dedupe row autocommits
pre-handler today (`internal/inbound/messaging/idempotency.go`), and
`consumer.go` commits offsets only after handler return — crash in between
loses the message. PK is `(idempotency_key, consumer_group)`
(`internal/entity/message_idempotency.go`, consumer-group migration), so
retry groups (`*Retry` constants in `route_messaging.go`) dedupe in a
separate scope, exactly as §4 states. `produceToRetry` preserves
`x-idempotency-key` (rewrites only topic + `x-retry-count`) — verified.

### 1. Correctness flaws found beyond §4

- **In-tx retry decorators (missed by A, top risk).** Every repository call
  in a handler goes through its `_mw_logger` `DBRetry` (3 attempts, 500 ms
  delay, `pkg/retrykit`). Inside a Postgres tx a failed statement aborts the
  tx (25P02); retrying replays on a dead tx — useless delay, then error.
  `RunDedupeTx` calling `InsertIfNotExists` hits the same path. Accept +
  document (Kafka retry is the real retry now), or bypass decorator in-tx.
  Do not claim tx-local retry works.
- **Fan-out poison follower (A understates).** `NotifyFollowerOnUpload`
  swallows per-follower errors today (`imageusecase` impl: log + continue,
  comment says one follower must not abort the rest). Abort-on-first-error
  turns one bad follower (deleted user FK, constraint) into: whole upload
  notification lost to every follower, retried, DLQ after max retries.
  Savepoints are not optional polish — see Q2/R1.
- **Panic rollback must be explicit.** `callHandler` recovers panic → error
  → wrapper returns error. `RunDedupeTx*` must `defer` rollback (and let
  panic re-propagate) or the connection returns to the pool mid-tx. GORM
  `Transaction` helpers handle this; a hand-rolled begin/commit may not.
  Specify defer-rollback in impl.
- **Batch fail-open duplicates the non-convergent counter.** §4 sketch:
  infra error → `fn` bare with *all* metas. For
  `BatchUpdateImageCommentCount` (increment by event count, not convergent)
  that re-processes already-done records and double-counts. Liker/follow
  batch paths recompute deltas and converge; comment path does not. Revise:
  batch infra-error falls back to today's per-record autocommit dedupe, not
  all-records-bare (R3).
- **Whole-batch error fan-out is existing, keep eyes open.**
  `consumeEventBatch` on handler error calls `produceToRetry` per record
  (breaks on first publish failure), then commits if publishes succeeded.
  Whole-batch rollback therefore spikes every record into its retry group
  as batch-of-1 singles. Correct, but one poison record drags the poll
  batch with it until DLQ. Accept; retry singles bound the blast radius.
- **Reads split-brain (minor).** §4 says replace `u.DB` in listed methods
  but does not say whether reads (`FindByID` in
  `NotifyUserImageLiked/Commented`, actor lookup in `createAndPush`, the
  two finds in `NotifyFollowerOnUpload`) move too. Reads outside tx see
  committed state only — safe before own writes, confusing to review.
  Rule: replace *every* `u.DB` in §2 methods with `ctxtx.DB(ctx, u.DB)`
  (R4). Partial replacement is exactly how the silent-fallback bug returns.
- **Publish-after-commit is mandatory log-only — A is right, for a stronger
  reason than stated.** Returning a hook error after commit →
  `produceToRetry` → *different* dedupe scope → duplicate notification row
  + duplicate push. Log-only (Error level, with notification/user id) is
  the only correct choice (Q3). Hooks run before offset commit
  (handler return precedes `CommitUncommittedOffsets` in both loops) —
  crash between DB commit and hook loses only the Redis push; row stays
  pull-visible. Acceptable best-effort semantics.
- **Silent fallback reintroduces the bug in mirror image.** A usecase that
  forgets `ctxtx.DB` writes on autocommit `u.DB` while dedupe sits in tx:
  crash before commit ⇒ handler writes persist, dedupe rolls back,
  redelivery duplicates (comment counter double-counts). §4 mitigation
  ("small reviewable set") is not enforcement. Add a `checkrules` grep gate
  banning bare `u.DB` in the §2 methods (R5). Keep fallback itself for HTTP
  callers (Q1).

### 2. Layering / decorator

- **Adopt.** `pkg/ctx/ctxtx` mirrors `pkg/ctx/ctxuserauth` (verified:
  `pkg/ctx/ctxuserauth/ctxuserauth.go`, used by usecases today). Inbound
  never imports `ctxtx` — it calls `RunDedupeTx` on the usecase interface;
  usecases import `pkg/ctxtx`, a shared `pkg` path. `checkLayerImports`
  (`scripts/checkrules/main.go`) only forbids inbound→outbound,
  usecase→inbound, outbound→usecase/inbound edges. No violation.
- `RunDedupeTx`/`RunDedupeTxBatch` on `IdempotencyUsecase` **must** get
  `_mw_logger` methods (span + log, `telemetry.Start`/`RecordError`/
  `LogMw`); usecase decorators are exempt from the `retrykit.` marker
  (verified in checkrules retry rule + AGENTS). `make generate` for moq
  mocks; never hand-edit `internal/mock/`.
- `checkConsumerIdempotency` (verified): allowlist keyed by consumer-group
  identifier text; wrapper recognition is exact-name match on
  `IdempotencyHandlerSingle`/`IdempotencyHandlerBatch`. Adding
  `IdempotencyHandlerSinglePostInsert` requires extending
  `isIdempotencyWrapperName`; S3 allowlist entries must spell
  `ImageDeletedCleanupStorage` / `...Retry` exactly as in
  `pkg/constant/consumergroup`.
- Gap A missed: `notifusecase.SyncTags` has the same Create→Publish shape
  but is not a consumer handler (called from image create/update HTTP
  flows). Correctly out of scope — but note it, or a future reader assumes
  all publish sites moved to `AfterCommit`.

### 3. Error classification

- DB-write table (§2) verified against `route_messaging.go` + consumer
  impls, including retry-single delegations
  (`UpdateImageLikeCount`/`UpdateImageCommentCount`/
  `UpdateUserFollowStats` → batch-of-1) and convergent vs non-convergent
  counters (`reconcileLikeCount`/`reconcileFollowStats` recompute deltas;
  `BatchUpdateImageCommentCount` increments by count — verified).
- **Email: adopt post-insert marker (A), reject pure allowlist.** Stable
  Message-ID verified (`email_sender_impl.go`: sha256(To+token)), but SMTP
  providers dedupe on Message-ID only sometimes — the code comment itself
  says "providers that dedupe…". Post-insert marker costs one autocommit
  write per send and skips re-sends on redelivery-after-success; crash
  after send/pre-marker duplicates benignly (same token link). Loss ≫
  duplicate stands.
- **S3: allowlist is probably right, unproven.** Impl
  (`s3_client_impl.go` `DeleteObject`) propagates any SDK error; nothing
  handles absent-key specially. AWS S3 `DeleteObject` on a missing key
  returns success (idempotent by API design) and MinIO follows S3
  semantics — but "probably" is not verified here. Gate the allowlist on
  an integration test (delete absent key twice against MinIO, assert nil)
  in the same change; if the test cannot run in CI, keep S3 on the
  post-insert wrapper instead (Q5/R6). Also test malformed URL → key
  derivation (`s3key.KeyFromImageURL`) failure mode.

### 4. Delete removal scope — safe, adopt

Verified by grep: only non-test caller of usecase `Delete` is
`clearIdempotencyKey` (inbound wrapper); repo `Delete` called only by
usecase impl. Cleaner (`cmd/workeridempotencycleaner/main.go`) calls
`DeleteOlderThan` only. Remove usecase `Delete` + repo `Delete` +
both mw_logger methods + their tests in this change (Q8). `InsertIfNotExists`
stays (post-insert class + tests, autocommit).

### 5. RED test plan — insufficient as written

- sqlmock `BEGIN`/`INSERT`/`ROLLBACK` sequence proves call order, **not**
  crash atomicity: sqlmock has no tx visibility semantics, and the
  existing `helper_test.go` harness injects a *mock* repository, so the
  "tx" is theatre. Keep it as a contract test (fn error → rollback
  attempted, second run executes fn), do not claim it proves the fix.
- Required instead (R8): one real-Postgres integration test (compose DB /
  testcontainers): handler writes a row, tx rolls back (error and
  simulated crash/abandoned tx), assert **neither** dedupe row **nor**
  handler row exists; success path asserts both; duplicate path asserts
  handler not re-run. Plus: publish-not-before-commit assertion, fan-out
  poison-follower test (other followers still notified), batch
  comment-count no-double-count on rollback, S3 absent-key test (§3).
- Wrapper tests with `IdempotencyUsecaseMock` (duplicate skip, no `Delete`
  call, batch re-execute on error) are worth keeping as written.

### 6. Decisions on the 8 open questions

| # | Question | Decision | Why |
|---|---|---|---|
| 1 | Silent `u.DB` fallback vs require tx | **Revise: keep fallback + enforce** | HTTP/shared callers need fallback (`SyncMentions`/`SyncTags` cascades run under HTTP too). Add checkrules gate banning bare `u.DB` in §2 methods; fallback elsewhere stays today's behaviour. |
| 2 | Fan-out abort vs savepoint per follower | **Revise A: savepoint per follower** | Abort-on-first-error loses all followers to one poison row and DLQs the upload. `tx.SavePoint`/rollback-to per follower preserves swallow-and-continue; snapshot hook count per savepoint so rolled-back followers register no publish hook. |
| 3 | Post-commit publish failure | **Adopt A: log-only** | Returning error re-runs handler under retry-group scope → duplicate row + push. Error-level log with ids; no metric infra exists to hook an alert into. |
| 4 | Email post-insert vs Message-ID allowlist | **Adopt A: post-insert** | Message-ID dedupe is provider-optional; marker is one cheap write and prevents re-send on every redelivery. |
| 5 | S3 absent-key assumption | **Revise: test-gated allowlist** | Add MinIO absent-key integration test in-change; allowlist only if green, else post-insert wrapper for S3 too. |
| 6 | Whole-batch / fan-out tx size | **Adopt A, with bound noted** | Fan-out bounded by celebrity threshold (default 10000, verified config) — worst ~9999 inserts, DB-only (publishes deferred out of tx). Chunked commits break atomicity. Accept; span timing already surfaces long txs. Batch poll bound is broker default (`maxPollRecords=0`) — note, do not fix here. |
| 7 | Ambiguous commit → retry duplicate | **Adopt A: return error + distinct Error log** | Treat-as-success risks silent loss if commit truly failed. Retry-group duplicate is bounded (retry dedupe still applies within retry group); comment-counter double-count window is rare and already exists today on delete-failure paths. |
| 8 | Remove `Delete` now vs later | **Adopt A: remove now** | Sole caller verified = `clearIdempotencyKey`. Deprecation window only keeps dead code + stale mocks alive. |

### Final revised decisions (implementable)

1. **ctxtx**: `pkg/ctx/ctxtx` with `WithTx`/`DB`/`HasTx`/`AfterCommit`/
   `RunAfterCommitHooks` (drain swallows panics). `AfterCommit` with no tx
   runs fn immediately. Hook list lives behind a pointer in ctx so
   savepoint rollback can truncate it (R1 support).
2. **RunDedupeTx\*** owned by `IdempotencyUsecaseImpl`: begin via
   `u.DB.Transaction`-style with **defer rollback** (panic-safe); dedupe
   inserts first (`ON CONFLICT DO NOTHING`, existing repo method on tx);
   duplicate → rollback, return `(true, nil)`; handler error → rollback,
   return wrapped error (`errkit.AddFuncName`); commit error → return
   error + Error log "commit outcome unknown". Hooks run after commit,
   before return; hook errors logged, never returned.
3. **Batch**: one tx, filters duplicates before handler (filter by
   key+group set built from fresh metas). Zero fresh → rollback, nil.
   Infra-error fail-open = per-record autocommit dedupe (today's logic),
   **not** all-records-bare — protects the comment counter (R3).
4. **Fail-open (single)**: no key → bare handler (unchanged). Begin/insert
   infra error → log Error, bare handler on `u.DB` (unchanged semantics).
5. **Usecase tx resolution**: every `u.DB` in `createAndPush`,
   `SyncMentions`, `NotifyFollowerOnUpload`, `reconcileLikeCount`,
   `BatchUpdateImageCommentCount`, `reconcileFollowStats` →
   `ctxtx.DB(ctx, u.DB)` (R4). `Publish` → `ctxtx.AfterCommit` in
   `createAndPush` + `SyncMentions` only; `SyncTags` unchanged this change.
6. **checkrules**: ban bare `u.DB` in the six methods above (R5); extend
   `isIdempotencyWrapperName` with `IdempotencyHandlerSinglePostInsert`;
   S3 allowlist entries only with R6 test green.
7. **Fan-out**: per-follower savepoint when `HasTx(ctx)`; DB error →
   rollback-to-savepoint, truncate hooks to snapshot, log Warn, continue;
   publish hooks fire post-commit for survivors only. Without tx, today's
   swallow-and-continue unchanged.
8. **Email**: `IdempotencyHandlerSinglePostInsert` for primary + retry
   groups. Handler error → no row. Success → `InsertIfNotExists`
   autocommit, log-only on failure.
9. **S3**: unwrapped + allowlisted iff MinIO absent-key test passes (R6);
   else post-insert wrapper like email.
10. **Remove `Delete`** (usecase + repo + mw_loggers + tests);
    `clearIdempotencyKey` deleted. `make generate` for mocks;
    `make check-rules` + `make check-codegen` green before push.
11. **Tests**: contract tests (sqlmock sequence, mock-usecase wrapper
    behaviour) **plus** real-Postgres integration test for
    rollback-invisibility of dedupe+handler rows, publish ordering,
    fan-out poison follower, batch comment-count integrity (R8).
12. **Accepted risks (document in code)**: in-tx `DBRetry` replay on
    aborted tx is wasted delay (mitigation: Kafka retry); ambiguous-commit
    duplicate under retry-group scope; push loss between DB commit and
    hook (row remains pull-visible).
