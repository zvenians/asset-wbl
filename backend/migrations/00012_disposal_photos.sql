-- +goose Up
CREATE TABLE disposal_photos (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 request_id uuid NOT NULL REFERENCES disposal_requests(id),
 storage_key text NOT NULL UNIQUE,
 filename text NOT NULL,
 mime_type text NOT NULL CHECK (mime_type IN ('image/jpeg','image/png')),
 size_bytes bigint NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 8388608),
 sha256 text NOT NULL,
 caption text NOT NULL DEFAULT '' CHECK (length(caption) <= 300),
 uploaded_by uuid NOT NULL REFERENCES users(id),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX disposal_photos_request_idx ON disposal_photos(request_id,created_at);

-- +goose Down
DROP TABLE disposal_photos;
