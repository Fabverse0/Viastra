-- +goose Up
CREATE TABLE reviews (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         text NOT NULL,
    period_start date NOT NULL,
    content      text NOT NULL DEFAULT '',
    next_focus   text NOT NULL DEFAULT '',
    completed_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT statement_timestamp(),
    updated_at   timestamptz NOT NULL DEFAULT statement_timestamp(),
    UNIQUE (user_id, kind, period_start),
    CHECK (
        isfinite(period_start) AND (
            (kind = 'weekly' AND EXTRACT(ISODOW FROM period_start) = 1) OR
            (kind = 'monthly' AND EXTRACT(DAY FROM period_start) = 1)
        )
    )
);

-- +goose Down
DROP TABLE reviews;
