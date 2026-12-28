-- +migrate Up
LOCK TABLE images, stories IN SHARE ROW EXCLUSIVE MODE;
CREATE TABLE media_objects (
    object_key text PRIMARY KEY,
    live_refs bigint NOT NULL CHECK (live_refs >= 0),
    retired boolean NOT NULL DEFAULT false,
    CHECK (NOT retired OR live_refs = 0)
);

-- +migrate StatementBegin
CREATE FUNCTION media_object_key(url text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT regexp_replace(url, '^https?://[^/]+/image/(image/)?', '');
$$;
-- +migrate StatementEnd

INSERT INTO media_objects(object_key, live_refs)
SELECT object_key, count(*) FILTER (WHERE deleted_at IS NULL)
FROM (
    SELECT media_object_key(url) AS object_key, deleted_at FROM images
    UNION ALL
    SELECT media_object_key(image_url), deleted_at FROM stories
) refs
WHERE object_key IS NOT NULL
GROUP BY object_key;

-- +migrate StatementBegin
CREATE FUNCTION track_media_reference() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    previous_key text;
    current_key text;
BEGIN
    IF TG_OP <> 'INSERT' AND OLD.deleted_at IS NULL THEN
        previous_key := media_object_key(to_jsonb(OLD) ->> TG_ARGV[0]);
    END IF;
    IF TG_OP <> 'DELETE' AND NEW.deleted_at IS NULL THEN
        current_key := media_object_key(to_jsonb(NEW) ->> TG_ARGV[0]);
    END IF;
    IF previous_key IS NOT DISTINCT FROM current_key THEN
        RETURN NULL;
    END IF;
    IF previous_key IS NOT NULL THEN
        UPDATE media_objects SET live_refs = live_refs - 1 WHERE object_key = previous_key;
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

CREATE TRIGGER track_image_reference AFTER INSERT OR DELETE OR UPDATE OF url, deleted_at ON images
FOR EACH ROW EXECUTE FUNCTION track_media_reference('url');
CREATE TRIGGER track_story_reference AFTER INSERT OR DELETE OR UPDATE OF image_url, deleted_at ON stories
FOR EACH ROW EXECUTE FUNCTION track_media_reference('image_url');

-- +migrate Down
DROP TRIGGER track_image_reference ON images;
DROP TRIGGER track_story_reference ON stories;
DROP FUNCTION track_media_reference();
DROP FUNCTION media_object_key(text);
DROP TABLE media_objects;
