-- +goose Up
CREATE TABLE asset_photo_gallery(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),asset_id uuid NOT NULL REFERENCES assets(id),
 storage_key text NOT NULL UNIQUE,mime_type text NOT NULL CHECK(mime_type IN ('image/jpeg','image/png')),
 filename text NOT NULL,caption text NOT NULL DEFAULT '',size_bytes bigint NOT NULL DEFAULT 0,
 uploaded_by uuid REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),archived_at timestamptz
);
CREATE INDEX asset_photo_gallery_asset_idx ON asset_photo_gallery(asset_id,created_at);
INSERT INTO asset_photo_gallery(asset_id,storage_key,mime_type,filename)
SELECT asset_id,storage_key,mime_type,'foto-awal' FROM asset_photos;
-- +goose Down
DROP TABLE asset_photo_gallery;
