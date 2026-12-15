-- 00044 战队组别区分（361）：支持代表战队（team）与独立教练组（coach）两种组别。

-- +goose Up
ALTER TABLE squads ADD COLUMN kind TEXT NOT NULL DEFAULT 'team' CHECK (kind IN ('team', 'coach'));

-- +goose Down
ALTER TABLE squads DROP COLUMN kind;
