-- +goose Up
-- 335: the 「暴雪官方」 news category, after the existing ones, open to all.
-- Only on a site that already has categories (a fresh database gets its
-- categories, this one included, from the seed or the back office).
INSERT INTO article_categories (name, slug, description, sort_order, allow_submission, created_at, updated_at)
SELECT '暴雪官方', 'blizzard', '', COALESCE((SELECT MAX(sort_order) FROM article_categories), 0) + 1, 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
WHERE EXISTS (SELECT 1 FROM article_categories)
  AND NOT EXISTS (SELECT 1 FROM article_categories WHERE slug = 'blizzard' OR name = '暴雪官方');

-- +goose Down
DELETE FROM article_categories WHERE slug = 'blizzard' AND NOT EXISTS (SELECT 1 FROM articles WHERE category_id = article_categories.id);
