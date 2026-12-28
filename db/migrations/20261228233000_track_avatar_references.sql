-- +migrate Up
-- An avatar keeps its file alive like a post or a story does. Only a picture
-- that the user uploaded counts, so nobody can pin the file of another user.
LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE;

-- +migrate StatementBegin
CREATE FUNCTION avatar_object_key(user_id bigint, url text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT CASE WHEN media_object_key(url) ~ ('^users/' || user_id || '/[A-Za-z0-9._-]+$')
        THEN media_object_key(url) END;
$$;
-- +migrate StatementEnd

INSERT INTO media_objects(object_key, live_refs)
SELECT avatar_object_key(id, avatar_url), count(*)
FROM users
WHERE deleted_at IS NULL AND avatar_object_key(id, avatar_url) IS NOT NULL
GROUP BY 1
ON CONFLICT (object_key) DO UPDATE SET live_refs = media_objects.live_refs + EXCLUDED.live_refs
WHERE NOT media_objects.retired;

-- An avatar whose file was already deleted was never counted, so the retired
-- check keeps its later replacement from counting below zero.
-- +migrate StatementBegin
CREATE FUNCTION track_avatar_reference() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    previous_key text;
    current_key text;
BEGIN
    IF TG_OP <> 'INSERT' AND OLD.deleted_at IS NULL THEN
        previous_key := avatar_object_key(OLD.id, OLD.avatar_url);
    END IF;
    IF TG_OP <> 'DELETE' AND NEW.deleted_at IS NULL THEN
        current_key := avatar_object_key(NEW.id, NEW.avatar_url);
    END IF;
    IF previous_key IS NOT DISTINCT FROM current_key THEN
        RETURN NULL;
    END IF;
    IF previous_key IS NOT NULL THEN
        UPDATE media_objects SET live_refs = live_refs - 1 WHERE object_key = previous_key AND NOT retired;
    END IF;
    IF current_key IS NOT NULL THEN
        INSERT INTO media_objects(object_key, live_refs) VALUES (current_key, 1)
        ON CONFLICT (object_key) DO UPDATE SET live_refs = media_objects.live_refs + 1
        WHERE NOT media_objects.retired;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'Upload already retired; request a new upload key';
        END IF;
    END IF;
    RETURN NULL;
END
$$;
-- +migrate StatementEnd

CREATE TRIGGER track_avatar_reference AFTER INSERT OR DELETE OR UPDATE OF avatar_url, deleted_at ON users
FOR EACH ROW EXECUTE FUNCTION track_avatar_reference();

-- +migrate Down
LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE;
DROP TRIGGER track_avatar_reference ON users;
UPDATE media_objects SET live_refs = live_refs - avatars.refs
FROM (
    SELECT avatar_object_key(id, avatar_url) AS object_key, count(*) AS refs
    FROM users WHERE deleted_at IS NULL GROUP BY 1
) avatars
WHERE media_objects.object_key = avatars.object_key AND NOT media_objects.retired;
DROP FUNCTION track_avatar_reference();
DROP FUNCTION avatar_object_key(bigint, text);
