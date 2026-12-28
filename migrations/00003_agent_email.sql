-- +goose Up
-- The new id columns have no REFERENCES: SQLite cannot drop such a column
-- again. The repositories keep them consistent.
ALTER TABLE credentials ADD COLUMN allowed_recipients TEXT NOT NULL DEFAULT '';
ALTER TABLE api_tokens ADD COLUMN credential_id INTEGER;
ALTER TABLE api_tokens ADD COLUMN can_create_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE api_tokens ADD COLUMN parent_id INTEGER;

-- +goose Down
ALTER TABLE api_tokens DROP COLUMN parent_id;
ALTER TABLE api_tokens DROP COLUMN can_create_tokens;
ALTER TABLE api_tokens DROP COLUMN credential_id;
ALTER TABLE credentials DROP COLUMN allowed_recipients;
