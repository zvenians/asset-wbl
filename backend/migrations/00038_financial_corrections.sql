-- +goose Up
ALTER TABLE assets ADD COLUMN financial_revision integer NOT NULL DEFAULT 0;
CREATE TABLE asset_financial_baselines(
 asset_id uuid PRIMARY KEY REFERENCES assets(id),purchase_cost numeric(18,2),acquired_on date,
 life_months integer,residual numeric(18,2) NOT NULL,created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE asset_financial_corrections(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),asset_id uuid NOT NULL REFERENCES assets(id),revision integer NOT NULL,
 effective_period date NOT NULL CHECK(extract(day FROM effective_period)=1),reason text NOT NULL CHECK(length(trim(reason))>=12),
 purchase_cost numeric(18,2) NOT NULL CHECK(purchase_cost>=0),acquired_on date NOT NULL,
 life_months integer NOT NULL CHECK(life_months BETWEEN 0 AND 1200),residual numeric(18,2) NOT NULL CHECK(residual BETWEEN 0 AND purchase_cost),
 before_values jsonb NOT NULL,actor_id uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(asset_id,revision)
);
CREATE INDEX financial_corrections_effective_idx ON asset_financial_corrections(asset_id,effective_period DESC,revision DESC);
CREATE TRIGGER preserve_financial_baseline BEFORE UPDATE OR DELETE ON asset_financial_baselines FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
CREATE TRIGGER preserve_financial_correction BEFORE UPDATE OR DELETE ON asset_financial_corrections FOR EACH ROW EXECUTE FUNCTION wbl_preserve_evidence_history();
-- +goose StatementBegin
CREATE FUNCTION wbl_financial_profile(target uuid,period date)
RETURNS TABLE(purchase_cost numeric,acquired_on date,life_months integer,residual numeric)
LANGUAGE sql STABLE AS $$
 SELECT CASE WHEN c.id IS NOT NULL THEN c.purchase_cost WHEN b.asset_id IS NOT NULL THEN b.purchase_cost ELSE a.purchase_cost END,
 CASE WHEN c.id IS NOT NULL THEN c.acquired_on WHEN b.asset_id IS NOT NULL THEN b.acquired_on ELSE a.acquired_on END,
 CASE WHEN c.id IS NOT NULL THEN c.life_months WHEN b.asset_id IS NOT NULL THEN b.life_months ELSE a.wbl_life_months END,
 CASE WHEN c.id IS NOT NULL THEN c.residual WHEN b.asset_id IS NOT NULL THEN b.residual ELSE a.wbl_residual END
 FROM assets a LEFT JOIN asset_financial_baselines b ON b.asset_id=a.id
 LEFT JOIN LATERAL(SELECT v.* FROM asset_financial_corrections v WHERE v.asset_id=a.id AND v.effective_period<=period ORDER BY v.effective_period DESC,v.revision DESC LIMIT 1)c ON true
 WHERE a.id=target
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION wbl_asset_movement(report_month date)
RETURNS TABLE(asset_id uuid, begins_on date, basis numeric, months integer, expense numeric,
              accumulated numeric, closing_value numeric, revaluation_delta numeric)
LANGUAGE sql STABLE AS $$
 WITH bases AS (
  SELECT a.id, coalesce(r.applies_from,wbl_depreciation_start(f.acquired_on)) AS start_month,
         coalesce(r.proposed_value,f.purchase_cost) AS value,
         coalesce(r.remaining_months,f.life_months) AS life,
         coalesce(r.residual,f.residual) AS residual_value,
         CASE WHEN r.applies_from=report_month THEN r.proposed_value-r.previous_value ELSE 0 END AS delta
  FROM assets a
  CROSS JOIN LATERAL wbl_financial_profile(a.id,report_month) f
  LEFT JOIN LATERAL (
   SELECT ar.* FROM asset_revaluations ar
   WHERE ar.asset_id=a.id AND ar.approved_at IS NOT NULL AND ar.applies_from<=report_month
   ORDER BY ar.applies_from DESC LIMIT 1
  ) r ON true
  WHERE f.acquired_on IS NOT NULL AND f.acquired_on < report_month + interval '1 month'
   AND (a.archived_at IS NULL OR coalesce((SELECT d.effective_on FROM disposal_requests d WHERE d.asset_id=a.id AND d.status='completed' ORDER BY d.realized_on DESC LIMIT 1),(a.archived_at AT TIME ZONE 'Asia/Makassar')::date)>=report_month+interval '1 month')
   AND f.purchase_cost IS NOT NULL AND f.life_months IS NOT NULL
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
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM asset_financial_corrections) THEN RAISE EXCEPTION 'Financial correction history must be preserved before rollback'; END IF;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION wbl_asset_movement(report_month date)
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
   AND (a.archived_at IS NULL OR coalesce((SELECT d.effective_on FROM disposal_requests d WHERE d.asset_id=a.id AND d.status='completed' ORDER BY d.realized_on DESC LIMIT 1),(a.archived_at AT TIME ZONE 'Asia/Makassar')::date)>=report_month+interval '1 month')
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
DROP FUNCTION wbl_financial_profile(uuid,date);
DROP TABLE asset_financial_corrections,asset_financial_baselines;
ALTER TABLE assets DROP COLUMN financial_revision;
