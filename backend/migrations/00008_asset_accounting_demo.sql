-- +goose Up
-- Synthetic examples. Every amount, description and reference is invented.
WITH demo_period AS (
 SELECT date_trunc('month', now() AT TIME ZONE 'Asia/Makassar')::date AS current_month
), samples(inventory_no,name,category,unit,cost,life,months_ago,day_of_month) AS (
 VALUES
 ('SIM-WBL-014','Peralatan demo, perolehan tanggal 14','Peralatan','Estate',48000000,48,1,14),
 ('SIM-WBL-015','Peralatan demo, perolehan tanggal 15','Peralatan','Estate',48000000,48,1,15),
 ('SIM-WBL-016','Peralatan demo, perolehan tanggal 16','Peralatan','Estate',48000000,48,1,16),
 ('SIM-WBL-PI-B01','Bangunan sewa simulasi','Bangunan PI','Developer',2400000000,240,12,1),
 ('SIM-WBL-PI-T01','Bidang tanah investasi simulasi','Tanah PI','Developer',1500000000,0,12,1)
)
INSERT INTO assets(inventory_no,name,category_id,unit_id,location_id,condition,usage_status,purchase_cost,acquired_on,wbl_life_months)
SELECT s.inventory_no,s.name,c.id,u.id,l.id,'baik','aktif',s.cost,
       ((p.current_month-make_interval(months=>s.months_ago))::date+s.day_of_month-1),s.life
FROM samples s
JOIN categories c ON c.name=s.category
JOIN business_units u ON u.name=s.unit
LEFT JOIN LATERAL (
 SELECT child.id FROM locations parent JOIN locations child ON child.parent_id=parent.id AND child.unit_id=u.id
 WHERE parent.unit_id=u.id AND parent.parent_id IS NULL AND parent.name='Area simulasi '||u.name
 ORDER BY child.name,child.id LIMIT 1
) l ON true
CROSS JOIN demo_period p
WHERE EXISTS(SELECT 1 FROM users WHERE email='admin@demo.wbl.test' AND role='admin')
ON CONFLICT(inventory_no) DO NOTHING;

-- Seed unapproved examples only. Applying a draft always requires admin action.
WITH examples(inventory_no,reference_no,proposed_value,remaining_months) AS (
 VALUES ('SIM-WBL-PI-B01','DEMO-KJPP-NAIK',2760000000,228),
        ('SIM-WBL-PI-T01','DEMO-KJPP-TURUN',1380000000,0)
)
INSERT INTO asset_revaluations(asset_id,appraisal_on,applies_from,reference_no,proposed_value,residual,remaining_months,created_by)
SELECT a.id,d.appraisal_on,(date_trunc('month',d.appraisal_on::timestamp)+interval '1 month')::date,
       e.reference_no,e.proposed_value,0,e.remaining_months,u.id
FROM examples e
JOIN assets a ON a.inventory_no=e.inventory_no
JOIN users u ON u.email='admin@demo.wbl.test' AND u.role='admin'
CROSS JOIN LATERAL(SELECT (now() AT TIME ZONE 'Asia/Makassar')::date AS appraisal_on) d
WHERE NOT EXISTS(SELECT 1 FROM asset_revaluations v WHERE v.asset_id=a.id AND v.reference_no=e.reference_no);

-- +goose Down
DELETE FROM asset_revaluations v USING assets a
WHERE v.asset_id=a.id AND v.approved_at IS NULL
 AND (a.inventory_no,v.reference_no) IN (('SIM-WBL-PI-B01','DEMO-KJPP-NAIK'),('SIM-WBL-PI-T01','DEMO-KJPP-TURUN'));
DELETE FROM assets WHERE inventory_no IN ('SIM-WBL-014','SIM-WBL-015','SIM-WBL-016','SIM-WBL-PI-B01','SIM-WBL-PI-T01');
