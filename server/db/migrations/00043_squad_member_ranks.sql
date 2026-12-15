-- 00043 战队队员三位置段位（355）：支持虚构队员与单条覆盖填写坦克、输出、支援段位分数（与 game_accounts 同口径 0..45）。

-- +goose Up
ALTER TABLE squad_members ADD COLUMN rank_tank INTEGER CHECK (rank_tank IS NULL OR (rank_tank >= 0 AND rank_tank <= 45));
ALTER TABLE squad_members ADD COLUMN rank_damage INTEGER CHECK (rank_damage IS NULL OR (rank_damage >= 0 AND rank_damage <= 45));
ALTER TABLE squad_members ADD COLUMN rank_support INTEGER CHECK (rank_support IS NULL OR (rank_support >= 0 AND rank_support <= 45));

-- +goose Down
ALTER TABLE squad_members DROP COLUMN rank_support;
ALTER TABLE squad_members DROP COLUMN rank_damage;
ALTER TABLE squad_members DROP COLUMN rank_tank;
