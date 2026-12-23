-- +goose Up
-- Links such as [[goal:<id>|label]] count as their label, so that a search does
-- not find their types and IDs. Search vectors and previews share this function,
-- which therefore show and find the same words. It reads a link as platform/wikilink
-- does, but knows nothing about code.
--
-- A link with a label and one without are replaced apart. Capturing the label in
-- an optional group made PostgreSQL several times slower on a text full of links.
--
-- The stored vectors keep the words they were made with. A later change of this
-- function has to set the expressions below again.
-- +goose StatementBegin
CREATE FUNCTION strip_link_markers(body text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE
AS $$
    SELECT regexp_replace(
        regexp_replace(body, '\[\[[a-z_]+:[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}\\?\|([^][\r\n]*)\]\]', '\1', 'g'),
        '\[\[[a-z_]+:[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}\]\]', '', 'g')
$$;
-- +goose StatementEnd

-- Each statement rewrites its table with the new vectors and rebuilds its indexes.
-- Reads and writes of the three tables wait until the migration commits.
ALTER TABLE notes ALTER COLUMN search
    SET EXPRESSION AS (to_tsvector('simple', title || ' ' || strip_link_markers(body)));
ALTER TABLE daily_logs ALTER COLUMN search
    SET EXPRESSION AS (to_tsvector('simple', strip_link_markers(note || E'\n' || gratitude)));
ALTER TABLE reviews ALTER COLUMN search
    SET EXPRESSION AS (to_tsvector('simple', strip_link_markers(content || E'\n' || next_focus)));

-- +goose Down
ALTER TABLE reviews ALTER COLUMN search
    SET EXPRESSION AS (to_tsvector('simple', content || E'\n' || next_focus));
ALTER TABLE daily_logs ALTER COLUMN search
    SET EXPRESSION AS (to_tsvector('simple', note || E'\n' || gratitude));
ALTER TABLE notes ALTER COLUMN search
    SET EXPRESSION AS (to_tsvector('simple', title || ' ' || body));
DROP FUNCTION strip_link_markers(text);
