-- +goose Up
ALTER TABLE assets ADD COLUMN brand text NOT NULL DEFAULT '',ADD COLUMN model text NOT NULL DEFAULT '',ADD COLUMN description text NOT NULL DEFAULT '';
-- +goose Down
ALTER TABLE assets DROP COLUMN brand,DROP COLUMN model,DROP COLUMN description;
