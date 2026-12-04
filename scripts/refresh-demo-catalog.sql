\set ON_ERROR_STOP on
BEGIN;
DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM users WHERE email='admin@demo.wbl.test' AND active)
    OR EXISTS (SELECT 1 FROM users WHERE email NOT LIKE '%@demo.wbl.test') THEN
  RAISE EXCEPTION 'Catalog refresh requires a disposable demo database';
 END IF;
 IF EXISTS (SELECT 1 FROM assets WHERE inventory_no !~ '^(SIM-(MSN|PRL|KDR|TNH|BNG)-[0-9]{4}|SIM-WBL-(014|015|016|PI-B01|PI-T01)|PREVIEW-[a-f0-9]{10})$') THEN
  RAISE EXCEPTION 'Unrecognized asset records; do not apply demo catalog';
 END IF;
 IF EXISTS (SELECT 1 FROM business_units WHERE name NOT IN ('Developer','Estate','Pentacity','Ewalk','E-Walk','CNC','Mall','Apartment','Ruby','Aero','PAM Tower')) THEN
  RAISE EXCEPTION 'Unexpected business units; do not reclassify';
 END IF;
 IF EXISTS (SELECT 1 FROM business_units WHERE name='E-Walk') AND EXISTS (SELECT 1 FROM business_units WHERE name='Ewalk') THEN
  RAISE EXCEPTION 'Ewalk alias needs manual reconciliation';
 END IF;
END $$;

UPDATE business_units SET name='Ewalk' WHERE name='E-Walk';
UPDATE business_units SET archived_at=now()
 WHERE name IN ('Mall','Apartment','Ruby','Aero','PAM Tower') AND archived_at IS NULL;

CREATE TEMP TABLE demo_dst (unit text PRIMARY KEY,root_name text,alias text[]) ON COMMIT DROP;
INSERT INTO demo_dst VALUES
 ('Developer','Kantor Developer dan Area Proyek',ARRAY['Developer','PAM Tower']),
 ('Estate','Area Pengelolaan Kawasan BSB',ARRAY['Estate','Apartment','Ruby','Aero']),
 ('Pentacity','Pentacity Shopping Venue',ARRAY['Pentacity']),
 ('Ewalk','Ewalk Balikpapan Superblock',ARRAY['Ewalk','Mall']),
 ('CNC','Area Operasional CNC',ARRAY['CNC']);

UPDATE locations l SET name=d.root_name
FROM business_units u JOIN demo_dst d ON d.unit=u.name
WHERE l.unit_id=u.id AND l.parent_id IS NULL AND l.name IN ('Area simulasi '||u.name,'Area simulasi E-Walk') AND
 (l.name='Area simulasi '||u.name OR u.name='Ewalk');
INSERT INTO locations(name,unit_id)
SELECT d.root_name,u.id FROM demo_dst d JOIN business_units u ON u.name=d.unit
WHERE NOT EXISTS(SELECT 1 FROM locations l WHERE l.unit_id=u.id AND l.parent_id IS NULL AND l.name=d.root_name);
UPDATE locations l SET name=split_part(l.name,' simulasi ',1)
FROM locations p JOIN demo_dst d ON d.root_name=p.name
WHERE l.parent_id=p.id AND l.name ~ '^Lantai [1-3] simulasi ';

-- Remap disposable demo placements only. Do not rewrite history or invent official unit assignments.
UPDATE assets a SET unit_id=u.id,location_id=l.id
FROM business_units old JOIN demo_dst d ON old.name=ANY(d.alias)
 JOIN business_units u ON u.name=d.unit
 JOIN locations l ON l.unit_id=u.id AND l.parent_id IS NULL AND l.name=d.root_name
WHERE a.unit_id=old.id AND old.id<>u.id AND a.department_id IS NULL;

CREATE TEMP TABLE demo_names(kind text PRIMARY KEY, labels text[]) ON COMMIT DROP;
INSERT INTO demo_names VALUES
 ('MSN',ARRAY['Pompa transfer air bersih','Genset cadangan','Panel distribusi listrik','Pompa hydrant','Trafo distribusi','Unit AC split','Pompa sirkulasi','Pompa booster','Water heater','Mesin lift penumpang']),
 ('PRL',ARRAY['Printer laser','Meja kerja','Kursi kerja','Lemari arsip','Komputer desktop','Monitor komputer','Laptop operasional','Rak penyimpanan','Kamera CCTV','Dispenser air','Vacuum cleaner','Handy talky','Bor listrik','Proyektor ruang rapat','Tangga aluminium','Trolley barang','APAR','Scanner dokumen','Sofa ruang tunggu','Brankas dokumen']),
 ('KDR',ARRAY['Toyota Avanza','Toyota Kijang Innova','Mitsubishi L300 pikap','Daihatsu Gran Max pikap','Toyota Hilux','Suzuki Carry pikap','Toyota Dyna truk','Honda Beat','Honda Vario','Honda Revo']),
 ('TNH',ARRAY['Bidang tanah operasional','Bidang tanah kawasan','Kavling komersial','Lahan fasilitas kawasan','Bidang tanah pengembangan']),
 ('BNG',ARRAY['Bangunan ruko','Pos keamanan','Bangunan parkir','Bangunan fasilitas kawasan','Bangunan utilitas']);

WITH named AS (
 SELECT a.id,u.name AS unit,n.labels,
   split_part(a.inventory_no,'-',3)::integer AS serial
 FROM assets a JOIN demo_names n ON split_part(a.inventory_no,'-',2)=n.kind
 JOIN business_units u ON u.id=a.unit_id
 WHERE a.inventory_no ~ '^SIM-(MSN|PRL|KDR|TNH|BNG)-[0-9]{4}$'
 AND (a.name ~ '^(Mesin utilitas|Peralatan operasional|Kendaraan operasional|Bidang tanah|Bangunan operasional) simulasi [0-9]+$')
)
UPDATE assets a SET name=n.labels[1+(n.serial-1+(n.serial-1)/cardinality(n.labels))%cardinality(n.labels)]||' · '||n.unit||' '||lpad(n.serial::text,3,'0')
FROM named n WHERE a.id=n.id;

UPDATE assets SET name=CASE inventory_no
 WHEN 'SIM-WBL-014' THEN 'Printer laser · Estate 014'
 WHEN 'SIM-WBL-015' THEN 'Komputer desktop · Estate 015'
 WHEN 'SIM-WBL-016' THEN 'Monitor komputer · Estate 016'
 WHEN 'SIM-WBL-PI-B01' THEN 'Bangunan sewa · Developer'
 WHEN 'SIM-WBL-PI-T01' THEN 'Kavling investasi · Developer' END
WHERE inventory_no IN ('SIM-WBL-014','SIM-WBL-015','SIM-WBL-016','SIM-WBL-PI-B01','SIM-WBL-PI-T01')
 AND (name LIKE 'Peralatan demo,%' OR name IN ('Bangunan sewa simulasi','Bidang tanah investasi simulasi'));

UPDATE assets a SET name='Panel distribusi listrik cadangan '||right(a.inventory_no,4)
FROM business_units u
WHERE u.id=a.unit_id AND a.inventory_no ~ '^PREVIEW-[a-f0-9]{10}$'
 AND a.name LIKE 'SIMULASI penyusutan PR4 %';

DO $$
BEGIN
 IF (SELECT array_agg(name ORDER BY name) FROM business_units WHERE archived_at IS NULL) IS DISTINCT FROM ARRAY['CNC','Developer','Estate','Ewalk','Pentacity']
    OR EXISTS(SELECT 1 FROM assets a JOIN business_units u ON u.id=a.unit_id WHERE a.archived_at IS NULL AND u.archived_at IS NOT NULL) THEN
  RAISE EXCEPTION 'Expected five active units and no active assets assigned to retired demo units';
 END IF;
END $$;
COMMIT;
