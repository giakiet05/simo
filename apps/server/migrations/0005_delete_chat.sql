-- The chat can be deleted, which replaces "start over". Messages carry the tokens counted
-- against the daily allowance, so what deleted messages used today is kept here. Otherwise
-- deleting the chat would hand out a new allowance.
DROP TABLE ai_contexts;
CREATE TABLE ai_deleted_usage (
    user_id    UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    tokens     INTEGER NOT NULL,       -- used on the day of the last deletion, before it
    deleted_at TIMESTAMPTZ NOT NULL
);
