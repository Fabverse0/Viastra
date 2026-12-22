-- +goose Up
ALTER TABLE reviews DROP CONSTRAINT reviews_check;
ALTER TABLE reviews ADD CONSTRAINT reviews_check CHECK (
    isfinite(period_start) AND (
        (kind = 'weekly' AND EXTRACT(ISODOW FROM period_start) = 1) OR
        (kind = 'monthly' AND EXTRACT(DAY FROM period_start) = 1) OR
        (kind = 'yearly' AND EXTRACT(DOY FROM period_start) = 1)
    )
);

-- +goose Down
-- This fails while there are yearly reviews, so that going back never deletes them.
ALTER TABLE reviews DROP CONSTRAINT reviews_check;
ALTER TABLE reviews ADD CONSTRAINT reviews_check CHECK (
    isfinite(period_start) AND (
        (kind = 'weekly' AND EXTRACT(ISODOW FROM period_start) = 1) OR
        (kind = 'monthly' AND EXTRACT(DAY FROM period_start) = 1)
    )
);
