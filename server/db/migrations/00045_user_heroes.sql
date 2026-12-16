-- 00045 用户常用英雄（372）：每位成员可在个人资料中自选 0–3 位常用英雄（非必填，JSON 数组）。

-- +goose Up
ALTER TABLE users ADD COLUMN heroes_json TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE users DROP COLUMN heroes_json;
