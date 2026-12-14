-- +goose Up
-- 335: personal API keys; only the SHA-256 is kept. (The 「站务」 account the
-- admin key acts as is made on first use, see apikeys.systemActor.)
CREATE TABLE api_keys (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    prefix TEXT NOT NULL,
    key_hash TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    last_used_at TEXT,
    revoked_at TEXT
) STRICT;
CREATE INDEX api_keys_user ON api_keys (user_id, revoked_at);


-- +goose Down
DROP TABLE api_keys;
