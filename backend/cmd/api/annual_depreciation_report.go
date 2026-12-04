package apiapp

// Sum monthly expenses. Closing value is a balance and only comes from the selected closing month.
const annualDepreciationSource = `
WITH months AS (
 SELECT d::date AS month
 FROM generate_series(date_trunc('year',$12::date),$12::date,interval '1 month') d
), annual AS (
 SELECT m.asset_id, sum(m.expense) AS expense,
        coalesce(sum(m.expense) FILTER (WHERE v.asset_id IS NOT NULL),0) AS processed_expense,
        coalesce(sum(m.expense) FILTER (WHERE v.asset_id IS NULL),0) AS unsaved_expense,
        max(m.closing_value) FILTER (WHERE p.month=$12::date) AS book_value,
        count(v.asset_id) AS stored_months, count(*) AS months,
        bool_or(p.month>date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date) AS includes_projection
 FROM months p
 CROSS JOIN LATERAL wbl_asset_movement(p.month) m
 LEFT JOIN wbl_asset_period_values v ON v.asset_id=m.asset_id AND v.period_start=p.month
 WHERE $1='admin' AND $2::uuid IS NOT NULL
 GROUP BY m.asset_id
), classified AS (
 SELECT annual.*,
 CASE WHEN includes_projection THEN 'Memuat proyeksi'
      WHEN stored_months=months THEN 'Semua bulan tersimpan'
      WHEN stored_months=0 THEN 'Belum tersimpan'
      ELSE 'Sebagian bulan tersimpan' END AS calculation_state
 FROM annual
)
SELECT a.id,a.name AS title,r.calculation_state AS status,b.name AS unit,c.name AS category,
       coalesce(dept.name,'') AS department,a.location_id,
       ($12::date::timestamp AT TIME ZONE 'Asia/Makassar') AS record_date,
       concat_ws(' ',a.inventory_no,a.name) AS search_text,
       jsonb_build_object(` + reportAssetData + `
        'period',to_char($12::date,'YYYY')||'-01 / '||to_char($12::date,'YYYY-MM'),
        'expense',r.expense::text,'processed_expense',r.processed_expense::text,
        'unsaved_expense',r.unsaved_expense::text,'book_value',r.book_value::text,
        'status',r.calculation_state) AS data
` + assetRegisterFrom + ` JOIN classified r ON r.asset_id=a.id`
