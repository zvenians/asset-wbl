-- +goose Up
ALTER TABLE asset_photo_gallery ADD COLUMN upload_key uuid,ADD COLUMN sha256 text;
CREATE UNIQUE INDEX asset_photo_upload_key ON asset_photo_gallery(asset_id,upload_key) WHERE upload_key IS NOT NULL;
-- +goose Down
DROP INDEX asset_photo_upload_key;
ALTER TABLE asset_photo_gallery DROP COLUMN upload_key,DROP COLUMN sha256;
