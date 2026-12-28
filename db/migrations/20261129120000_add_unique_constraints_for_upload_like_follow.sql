-- +migrate Up
-- +migrate StatementBegin
DO $guard$
BEGIN
    IF EXISTS (SELECT 1 FROM images WHERE deleted_at IS NULL GROUP BY url HAVING count(*) > 1)
       OR EXISTS (SELECT 1 FROM likes WHERE deleted_at IS NULL GROUP BY user_id, image_id HAVING count(*) > 1)
       OR EXISTS (SELECT 1 FROM follows WHERE deleted_at IS NULL GROUP BY follower_id, following_id HAVING count(*) > 1)
       OR EXISTS (SELECT 1 FROM follows WHERE follower_id = following_id) THEN
        RAISE EXCEPTION 'F12 BLOCKED: duplicate images, likes, follows or self-follows. No rows deleted. Reconcile ownership, children and counts on a disposable copy before retrying.';
    END IF;
    RAISE NOTICE 'F12 guard passed: constraints can be applied without deleting data';
END
$guard$;
-- +migrate StatementEnd

-- Partial indexes: a soft-deleted row must not block re-uploading, re-liking or
-- re-following the same pair later.
create unique index idx_images_url_active
    on images (url)
    where deleted_at is null;

create unique index idx_likes_user_id_image_id_active
    on likes (user_id, image_id)
    where deleted_at is null;

create unique index idx_follows_follower_id_following_id_active
    on follows (follower_id, following_id)
    where deleted_at is null;

alter table follows
    add constraint chk_follows_no_self_follow
        check (follower_id <> following_id);

-- +migrate Down
alter table follows
    drop constraint if exists chk_follows_no_self_follow;

drop index if exists idx_follows_follower_id_following_id_active;
drop index if exists idx_likes_user_id_image_id_active;
drop index if exists idx_images_url_active;
