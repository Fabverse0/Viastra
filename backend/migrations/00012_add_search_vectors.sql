-- +goose Up
-- Ranking a match needs its whole vector, so the vectors are stored like those
-- of notes. An index on the expression would compute them again for every match.
ALTER TABLE daily_logs
    ADD COLUMN search tsvector NOT NULL
    GENERATED ALWAYS AS (to_tsvector('simple', note || E'\n' || gratitude)) STORED;
ALTER TABLE tasks
    ADD COLUMN search tsvector NOT NULL
    GENERATED ALWAYS AS (to_tsvector('simple', title || ' ' || notes)) STORED;
ALTER TABLE reviews
    ADD COLUMN search tsvector NOT NULL
    GENERATED ALWAYS AS (to_tsvector('simple', content || E'\n' || next_focus)) STORED;

-- Tasks and reviews scan fast enough once their vectors are stored. Without
-- fastupdate, entries that wait for a vacuum cannot make the planner avoid the
-- index. Logs are written a few times a day, so the slower write is fine.
CREATE INDEX daily_logs_search_idx ON daily_logs USING gin (search) WITH (fastupdate = off);

-- +goose Down
ALTER TABLE reviews DROP COLUMN search;
ALTER TABLE tasks DROP COLUMN search;
ALTER TABLE daily_logs DROP COLUMN search;
