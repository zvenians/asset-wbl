-- +goose Up
ALTER TABLE assets
 ADD COLUMN wbl_life_months integer CHECK (wbl_life_months BETWEEN 0 AND 1200),
 ADD COLUMN wbl_residual numeric(18,2) NOT NULL DEFAULT 0 CHECK (wbl_residual >= 0),
 ADD COLUMN location_detail text NOT NULL DEFAULT '',
 ADD COLUMN serial_number text NOT NULL DEFAULT '',
 ADD COLUMN custodian text NOT NULL DEFAULT '';

INSERT INTO categories(name,kind) VALUES
 ('Bangunan PI','building'), ('Tanah PI','land')
ON CONFLICT(name) DO NOTHING;

-- Populate the existing synthetic demo inventory without modifying its legacy ledger.
UPDATE assets a SET wbl_life_months=CASE c.kind
 WHEN 'equipment' THEN 48 WHEN 'machine' THEN 96 WHEN 'vehicle' THEN 96
 WHEN 'building' THEN 240 WHEN 'land' THEN 0 END
FROM categories c WHERE c.id=a.category_id AND a.name ILIKE '%simulasi%'
 AND a.inventory_no ~ '^SIM-(PRL|MSN|KDR|BNG|TNH)-[0-9]{4}$' AND a.acquired_on IS NOT NULL AND a.purchase_cost IS NOT NULL;

CREATE TABLE asset_photos (
 asset_id uuid PRIMARY KEY REFERENCES assets(id),
 storage_key text NOT NULL,
 mime_type text NOT NULL CHECK(mime_type IN ('image/jpeg','image/png'))
);

CREATE TABLE asset_revaluations (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 asset_id uuid NOT NULL REFERENCES assets(id),
 appraisal_on date NOT NULL,
 applies_from date NOT NULL CHECK (extract(day from applies_from)=1 AND applies_from>appraisal_on),
 reference_no text NOT NULL,
 proposed_value numeric(18,2) NOT NULL CHECK (proposed_value>=0),
 residual numeric(18,2) NOT NULL CHECK (residual BETWEEN 0 AND proposed_value),
 remaining_months integer NOT NULL CHECK (remaining_months BETWEEN 0 AND 1200),
 created_by uuid NOT NULL REFERENCES users(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 approved_by uuid REFERENCES users(id),
 approved_at timestamptz,
 previous_value numeric(18,2),
 CHECK ((approved_at IS NULL AND approved_by IS NULL AND previous_value IS NULL)
     OR (approved_at IS NOT NULL AND approved_by IS NOT NULL AND previous_value IS NOT NULL))
);
CREATE UNIQUE INDEX asset_revaluations_effective ON asset_revaluations(asset_id,applies_from) WHERE approved_at IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION wbl_depreciation_start(in_service date) RETURNS date
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT (date_trunc('month',in_service::timestamp) +
   CASE WHEN extract(day from in_service)>15 THEN interval '1 month' ELSE interval '0' END)::date
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION wbl_asset_movement(report_month date)
RETURNS TABLE(asset_id uuid, begins_on date, basis numeric, months integer, expense numeric,
              accumulated numeric, closing_value numeric, revaluation_delta numeric)
LANGUAGE sql STABLE AS $$
 WITH bases AS (
  SELECT a.id, coalesce(r.applies_from,wbl_depreciation_start(a.acquired_on)) AS start_month,
         coalesce(r.proposed_value,a.purchase_cost) AS value,
         coalesce(r.remaining_months,a.wbl_life_months) AS life,
         coalesce(r.residual,a.wbl_residual) AS residual_value,
         CASE WHEN r.applies_from=report_month THEN r.proposed_value-r.previous_value ELSE 0 END AS delta
  FROM assets a
  LEFT JOIN LATERAL (
   SELECT ar.* FROM asset_revaluations ar
   WHERE ar.asset_id=a.id AND ar.approved_at IS NOT NULL AND ar.applies_from<=report_month
   ORDER BY ar.applies_from DESC LIMIT 1
  ) r ON true
  WHERE a.acquired_on IS NOT NULL AND a.acquired_on < report_month + interval '1 month'
   AND (a.archived_at IS NULL OR (a.archived_at AT TIME ZONE 'Asia/Makassar')::date>=report_month+interval '1 month')
   AND a.purchase_cost IS NOT NULL AND a.wbl_life_months IS NOT NULL
 ), elapsed AS (
  SELECT *, extract(year FROM age(report_month,start_month))::int*12
             + extract(month FROM age(report_month,start_month))::int AS prior
  FROM bases
 ), totals AS (
  SELECT *,
   CASE WHEN life=0 THEN 0 ELSE round((value-residual_value)*greatest(0,least(life,prior))/life,2) END AS opening,
   CASE WHEN life=0 THEN 0 ELSE round((value-residual_value)*greatest(0,least(life,prior+1))/life,2) END AS closing
  FROM elapsed
 )
 SELECT id,start_month,value,life,closing-opening,closing,value-closing,delta FROM totals
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION wbl_asset_movement(date);
DROP FUNCTION wbl_depreciation_start(date);
DROP TABLE asset_revaluations;
DROP TABLE asset_photos;
ALTER TABLE assets DROP COLUMN wbl_life_months, DROP COLUMN wbl_residual,
 DROP COLUMN location_detail, DROP COLUMN serial_number, DROP COLUMN custodian;
