-- The photo itself is never stored. This only tells that a message had one.
ALTER TABLE ai_messages ADD COLUMN has_image BOOLEAN NOT NULL DEFAULT false;
