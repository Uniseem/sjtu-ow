-- +goose Up
-- 328: the member's chosen name card background (an official hero banner
-- slug from accounts.NamecardBanners); '' means picked by member number.
ALTER TABLE users ADD COLUMN namecard TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN namecard;
