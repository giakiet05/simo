-- Things the server noticed. Clients write the sentence from kind and data.
CREATE TABLE notices (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('limit_soon', 'limit_over', 'short', 'price', 'regular', 'week')),
    data       JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at    TIMESTAMPTZ
);
CREATE INDEX notices_user_idx ON notices (user_id, id DESC);

-- What was already told. Kept longer than the notice, so nothing is repeated.
CREATE TABLE notice_keys (
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);

ALTER TABLE users
    ADD COLUMN muted_notices TEXT[] NOT NULL DEFAULT '{}'
        CHECK (muted_notices <@ ARRAY['limit', 'short', 'regular', 'week']),
    ADD COLUMN notices_checked_on DATE;
