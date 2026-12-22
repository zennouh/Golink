-- +goose Up
CREATE TABLE IF NOT EXISTS clicks (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    url_id     UUID NOT NULL REFERENCES urls(id) ON DELETE CASCADE,
    clicked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_clicks_url_id_clicked_at ON clicks (url_id, clicked_at DESC);

-- +goose Down
DROP TABLE IF EXISTS clicks;
