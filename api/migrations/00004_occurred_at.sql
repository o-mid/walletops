-- +goose Up
ALTER TABLE events
    ADD COLUMN occurred_at timestamptz;

-- +goose Down
ALTER TABLE events DROP COLUMN IF EXISTS occurred_at;
