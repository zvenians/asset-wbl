-- +goose Up
ALTER FUNCTION wbl_asset_movement(date) RENAME TO wbl_projected_asset_movement;

-- +goose StatementBegin
CREATE FUNCTION wbl_asset_movement(report_month date)
RETURNS TABLE(asset_id uuid, begins_on date, basis numeric, months integer, expense numeric,
              accumulated numeric, closing_value numeric, revaluation_delta numeric)
LANGUAGE sql STABLE AS $$
 SELECT coalesce(s.asset_id,p.asset_id),p.begins_on,
        coalesce(s.basis,p.basis),p.months,coalesce(s.expense,p.expense),
        coalesce(s.accumulated,p.accumulated),coalesce(s.closing_value,p.closing_value),
        coalesce(s.revaluation_delta,p.revaluation_delta)
 FROM wbl_projected_asset_movement(report_month) p
 FULL JOIN (
  SELECT v.asset_id,v.basis,v.expense,v.accumulated,v.closing_value,v.revaluation_delta
  FROM wbl_asset_period_values v
  WHERE v.period_start=report_month
 ) s ON s.asset_id=p.asset_id
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION wbl_asset_movement(date);
ALTER FUNCTION wbl_projected_asset_movement(date) RENAME TO wbl_asset_movement;
