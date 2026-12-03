package worker

import (
 "context"
 "os"
 "time"
 "github.com/jackc/pgx/v5/pgxpool"
)

// ProcessDepreciation records completed-month simulation calculations; it never posts company journals.
func ProcessDepreciation(ctx context.Context,db *pgxpool.Pool) error {
 if os.Getenv("WBL_DEPRECIATION_PROCESSING")!="simulation" {return nil}
 switch os.Getenv("WBL_APP_ENV"){case "local","preview","management-demo":default:return nil}
 tx,err:=db.Begin(ctx);if err!=nil{return err};defer tx.Rollback(ctx)
 var acquired bool;if err=tx.QueryRow(ctx,`SELECT pg_try_advisory_xact_lock(739241,32)`).Scan(&acquired);err!=nil{return err};if !acquired{return nil}
 rows,err:=tx.Query(ctx,`SELECT s.period::date FROM generate_series(
 (SELECT date_trunc('month',min(acquired_on)) FROM assets WHERE acquired_on>='1900-01-01' AND purchase_cost IS NOT NULL AND wbl_life_months IS NOT NULL),
 date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')-interval '1 month',interval '1 month') s(period)
 WHERE NOT EXISTS(SELECT 1 FROM wbl_calculation_periods p WHERE p.period_start=s.period::date)
 AND NOT EXISTS(SELECT 1 FROM depreciation_periods p WHERE p.period_start=s.period::date AND p.locked_at IS NOT NULL)
 ORDER BY s.period LIMIT 24`)
 if err!=nil{return err};periods:=[]time.Time{}
 for rows.Next(){var period time.Time;if err=rows.Scan(&period);err!=nil{rows.Close();return err};periods=append(periods,period)};rows.Close();if rows.Err()!=nil{return rows.Err()}
 for _,period:=range periods{
 if _,err=tx.Exec(ctx,`INSERT INTO wbl_calculation_periods(period_start) VALUES($1)`,period);err!=nil{return err}
 tag,err:=tx.Exec(ctx,`INSERT INTO wbl_asset_period_values(asset_id,period_start,basis,expense,accumulated,closing_value,revaluation_delta)
 SELECT asset_id,$1,basis,expense,accumulated,closing_value,coalesce(revaluation_delta,0) FROM wbl_projected_asset_movement($1::date)`,period);if err!=nil{return err}
 if _,err=tx.Exec(ctx,`UPDATE wbl_calculation_periods SET asset_count=$2 WHERE period_start=$1`,period,tag.RowsAffected());err!=nil{return err}
 if _,err=tx.Exec(ctx,`INSERT INTO audit_log(action,entity_type,changes) VALUES('calculate','depreciation_calculation',jsonb_build_object('period',$1::text,'asset_count',$2::bigint,'simulation',true))`,period.Format("2006-01"),tag.RowsAffected());err!=nil{return err}
 }
 return tx.Commit(ctx)
}
