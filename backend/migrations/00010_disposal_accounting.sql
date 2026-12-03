-- +goose Up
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
-- +goose Down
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
