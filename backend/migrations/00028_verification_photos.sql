-- +goose Up
CREATE TABLE verification_photos(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),item_id uuid NOT NULL REFERENCES verification_items(id),
 uploaded_by uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 storage_key text NOT NULL UNIQUE,filename text NOT NULL,mime_type text NOT NULL,
 size_bytes bigint NOT NULL CHECK(size_bytes>0),sha256 text NOT NULL, UNIQUE(item_id,sha256)
);
-- +goose Down
DROP TABLE verification_photos;
