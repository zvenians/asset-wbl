-- +goose Up
CREATE TABLE wbl_calculation_periods(period_start date PRIMARY KEY CHECK(extract(day from period_start)=1),processed_at timestamptz NOT NULL DEFAULT now(),asset_count integer NOT NULL DEFAULT 0,simulation boolean NOT NULL DEFAULT true CHECK(simulation));
CREATE TABLE wbl_asset_period_values(
 asset_id uuid NOT NULL REFERENCES assets(id),period_start date NOT NULL REFERENCES wbl_calculation_periods(period_start),
 basis numeric(18,2) NOT NULL,expense numeric(18,2) NOT NULL,accumulated numeric(18,2) NOT NULL,
 closing_value numeric(18,2) NOT NULL,revaluation_delta numeric(18,2) NOT NULL,
 PRIMARY KEY(asset_id,period_start)
);
CREATE INDEX wbl_asset_period_values_period_idx ON wbl_asset_period_values(period_start,asset_id);
-- +goose Down
DROP TABLE wbl_asset_period_values;
DROP TABLE wbl_calculation_periods;
