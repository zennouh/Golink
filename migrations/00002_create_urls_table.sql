-- +goose Up
CREATE TABLE IF NOT EXISTS urls (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Nullable temporarily until Task 4 (authentication) enforces URL ownership.
    user_id      UUID REFERENCES users(id) ON DELETE CASCADE,
    original_url TEXT NOT NULL,
    short_code   VARCHAR(32) NOT NULL UNIQUE,
    click_count  BIGINT NOT NULL DEFAULT 0 CHECK (click_count >= 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_urls_user_id ON urls (user_id);
CREATE INDEX IF NOT EXISTS idx_urls_created_at ON urls (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_urls_expires_at ON urls (expires_at) WHERE expires_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS urls;
