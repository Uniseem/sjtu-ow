-- +goose Up
ALTER TABLE users ADD COLUMN show_contacts INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users DROP COLUMN show_contacts;
