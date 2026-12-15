-- 00042 战队与成员名单（338）：取代前端静态占位，支持关联真实用户与管理密钥自定义虚构队员（含头像）。

-- +goose Up
CREATE TABLE squads (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    slug TEXT NOT NULL,
    name TEXT NOT NULL,
    badge TEXT NOT NULL DEFAULT '',
    tagline TEXT NOT NULL DEFAULT '',
    honors_json TEXT NOT NULL DEFAULT '[]',
    is_visible INTEGER NOT NULL DEFAULT 1,
    sort_order INTEGER NOT NULL DEFAULT 0,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX squads_slug ON squads (lower(slug));
CREATE UNIQUE INDEX squads_name ON squads (lower(name));

CREATE TABLE squad_members (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    squad_id INTEGER NOT NULL REFERENCES squads(id) ON DELETE CASCADE,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    name TEXT NOT NULL DEFAULT '',
    game_id TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL DEFAULT 'flex' CHECK (role IN ('tank', 'damage', 'support', 'flex', 'coach')),
    captain INTEGER NOT NULL DEFAULT 0,
    heroes_json TEXT NOT NULL DEFAULT '[]',
    avatar_image_id INTEGER REFERENCES images(id) ON DELETE SET NULL,
    note TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;

CREATE INDEX squad_members_squad ON squad_members (squad_id, sort_order, id);
CREATE INDEX squad_members_user ON squad_members (user_id) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX squad_members_one_user_per_squad ON squad_members (squad_id, user_id) WHERE user_id IS NOT NULL;

-- +goose Down
DROP TABLE squad_members;
DROP TABLE squads;
