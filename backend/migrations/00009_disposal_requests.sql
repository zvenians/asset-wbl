-- +goose Up
CREATE TABLE disposal_requests (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 asset_id uuid NOT NULL REFERENCES assets(id),
 reason text NOT NULL CHECK (reason IN ('rusak','hilang','usang','dijual','hibah','lainnya')),
 explanation text NOT NULL CHECK (char_length(explanation) BETWEEN 12 AND 4000),
 status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','submitted','revision','rejected','approved','completed')),
 report_id uuid REFERENCES damage_reports(id),
 requested_by uuid NOT NULL REFERENCES users(id),
 reviewed_by uuid REFERENCES users(id),
 review_note text,
 effective_on date,
 realized_on date,
 realization_note text,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX disposal_one_open_request_per_asset ON disposal_requests(asset_id)
 WHERE status IN ('draft','submitted','revision','approved');
CREATE INDEX disposal_requests_status_created ON disposal_requests(status,created_at DESC);
CREATE TABLE disposal_request_documents (
 request_id uuid NOT NULL REFERENCES disposal_requests(id) ON DELETE RESTRICT,
 document_id uuid NOT NULL REFERENCES documents(id) ON DELETE RESTRICT,
 PRIMARY KEY(request_id,document_id)
);
CREATE TABLE disposal_events (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 request_id uuid NOT NULL REFERENCES disposal_requests(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 from_status text,
 to_status text NOT NULL,
 note text,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX disposal_events_request_created ON disposal_events(request_id,created_at);
-- +goose Down
DROP TABLE disposal_events,disposal_request_documents,disposal_requests;
