package apiapp

import "net/http"

type reportDefinition struct{ Kind, Name, DateMeaning string }

var operationalReports = []reportDefinition{
	{"asset-register", "Register aset", "Tanggal perolehan"}, {"depreciation", "Penyusutan", "Periode kalkulasi"}, {"depreciation-annual", "Penyusutan tahun berjalan", "Bulan akhir ringkasan"}, {"revaluation", "Revaluasi", "Tanggal penilaian"},
	{"maintenance", "Pekerjaan maintenance", "Tanggal pengajuan"}, {"maintenance-cost", "Biaya maintenance", "Tanggal pencatatan biaya"}, {"disposal-register", "Disposal", "Tanggal pengajuan"},
	{"stocktake", "Stock opname", "Tanggal mulai sesi"}, {"vehicle-register", "Kendaraan", "Tanggal perolehan"}, {"legal", "Legalitas", "Tanggal pencatatan"}, {"transfer-register", "Mutasi aset", "Tanggal mutasi"}, {"document-register", "Dokumen", "Tanggal unggah pertama"},
}

func financialRegister(kind string) bool {
	return kind == "depreciation" || kind == "depreciation-annual" || kind == "revaluation" || kind == "legal" || kind == "users"
}
func (a app) reportCatalog(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	items := []any{}
	for _, definition := range operationalReports {
		if financialRegister(definition.Kind) && who(r).Role != "admin" {
			continue
		}
		_, columns := operationSource(definition.Kind)
		visible := []registerColumn{}
		for _, column := range columns {
			if who(r).Role != "admin" && (column.Key == "purchase_cost" || column.Key == "book_value" || column.Key == "proceeds" || column.Key == "disposal_cost") {
				continue
			}
			visible = append(visible, column)
		}
		items = append(items, map[string]any{"kind": definition.Kind, "name": definition.Name, "date_meaning": definition.DateMeaning, "columns": visible})
	}
	respond(w, 200, items)
}

const reportAssetMeta = `a.name AS title,a.usage_status AS status,b.name AS unit,c.name AS category,coalesce(dept.name,'') AS department,a.location_id,coalesce(a.acquired_on::timestamptz,a.created_at) AS record_date,concat_ws(' ',a.inventory_no,a.name,a.serial_number) AS search_text,`
const reportAssetData = `'asset_id',a.id,'asset',a.name,'inventory_no',a.inventory_no,'unit',b.name,'category',c.name,'department',dept.name,'location',l.name,`

func operationalReportSource(kind string) (string, []registerColumn) {
	assetColumns := []registerColumn{{"inventory_no", "Inventaris", false}, {"asset", "Aset", false}, {"unit", "Unit bisnis", false}, {"category", "Kategori", false}, {"department", "Departemen", false}, {"location", "Lokasi", false}}
	switch kind {
	case "depreciation-annual":
		return annualDepreciationSource, append(assetColumns,
			registerColumn{"period", "Rentang kalkulasi", false},
			registerColumn{"expense", "Beban sampai bulan terpilih", true},
			registerColumn{"processed_expense", "Beban tersimpan", true},
			registerColumn{"unsaved_expense", "Beban belum tersimpan", true},
			registerColumn{"book_value", "Nilai buku akhir periode", true},
			registerColumn{"status", "Status kalkulasi", false},
		)
	case "asset-register":
		return `SELECT a.id,` + reportAssetMeta + `jsonb_build_object(` + reportAssetData + `'condition',a.condition,'status',a.usage_status,'acquired_on',a.acquired_on,'purchase_cost',CASE WHEN $1='admin' THEN f.purchase_cost::text END,'book_value',CASE WHEN $1='admin' THEN m.closing_value::text END) AS data` + assetRegisterFrom + ` CROSS JOIN LATERAL wbl_financial_profile(a.id,$12::date) f LEFT JOIN wbl_asset_movement($12::date) m ON m.asset_id=a.id WHERE a.archived_at IS NULL AND wbl_asset_allowed($2,a.id,'asset_read')`, append(assetColumns, registerColumn{"condition", "Kondisi", false}, registerColumn{"status", "Status", false}, registerColumn{"acquired_on", "Tanggal perolehan", false}, registerColumn{"purchase_cost", "Harga perolehan", true}, registerColumn{"book_value", "Nilai buku", true})
	case "depreciation":
		return `SELECT a.id,a.name AS title,CASE WHEN EXISTS(SELECT 1 FROM depreciation_periods p WHERE p.period_start=$12::date AND p.locked_at IS NOT NULL) THEN 'Periode terkunci' WHEN EXISTS(SELECT 1 FROM wbl_asset_period_values v WHERE v.asset_id=a.id AND v.period_start=$12::date) THEN 'Simulasi diproses' WHEN $12::date>date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date THEN 'Proyeksi' WHEN $12::date=date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date THEN 'Periode berjalan' ELSE 'Kalkulasi belum diproses' END AS status,b.name AS unit,c.name AS category,coalesce(dept.name,'') AS department,a.location_id,$12::date::timestamptz AS record_date,concat_ws(' ',a.inventory_no,a.name) AS search_text,jsonb_build_object(` + reportAssetData + `'period',to_char($12::date,'YYYY-MM'),'purchase_cost',f.purchase_cost::text,'expense',m.expense::text,'accumulated',m.accumulated::text,'book_value',m.closing_value::text,'revaluation_delta',m.revaluation_delta::text,'status',CASE WHEN EXISTS(SELECT 1 FROM depreciation_periods p WHERE p.period_start=$12::date AND p.locked_at IS NOT NULL) THEN 'Periode terkunci' WHEN EXISTS(SELECT 1 FROM wbl_asset_period_values v WHERE v.asset_id=a.id AND v.period_start=$12::date) THEN 'Simulasi diproses' WHEN $12::date>date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date THEN 'Proyeksi' WHEN $12::date=date_trunc('month',now() AT TIME ZONE 'Asia/Makassar')::date THEN 'Periode berjalan' ELSE 'Kalkulasi belum diproses' END) AS data` + assetRegisterFrom + ` JOIN wbl_asset_movement($12::date) m ON m.asset_id=a.id CROSS JOIN LATERAL wbl_financial_profile(a.id,$12::date) f WHERE $1='admin' AND $2::uuid IS NOT NULL`, append(assetColumns, registerColumn{"period", "Periode", false}, registerColumn{"purchase_cost", "Harga perolehan", true}, registerColumn{"expense", "Beban bulanan", true}, registerColumn{"accumulated", "Akumulasi", true}, registerColumn{"book_value", "Nilai buku", true}, registerColumn{"status", "Status periode", false})
	case "vehicle-register":
		return `SELECT a.id,` + reportAssetMeta + `jsonb_build_object(` + reportAssetData + `'plate_no',v.plate_no,'odometer_km',v.odometer_km::text,'annual_due',v.annual_due,'five_year_due',v.five_year_due,'status',a.usage_status) AS data` + assetRegisterFrom + ` JOIN vehicles v ON v.asset_id=a.id WHERE a.archived_at IS NULL AND $1 IN ('admin','staff') AND wbl_asset_allowed($2,a.id,'asset_read')`, append(assetColumns, registerColumn{"plate_no", "Nomor polisi", false}, registerColumn{"odometer_km", "Odometer (km)", true}, registerColumn{"annual_due", "Tahunan", false}, registerColumn{"five_year_due", "Lima tahunan", false})
	case "transfer-register":
		return `SELECT t.id,a.name AS title,'tercatat'::text AS status,b.name AS unit,c.name AS category,coalesce(dept.name,'') AS department,a.location_id,t.created_at AS record_date,concat_ws(' ',a.inventory_no,a.name,t.reason,actor.full_name) AS search_text,jsonb_build_object(` + reportAssetData + `'from_location',fl.name,'to_location',tl.name,'reason',t.reason,'actor',actor.full_name,'created_at',t.created_at) AS data` + assetRegisterFrom + ` JOIN transfers t ON t.asset_id=a.id JOIN users actor ON actor.id=t.actor_id LEFT JOIN locations fl ON fl.id=t.from_location_id LEFT JOIN locations tl ON tl.id=t.to_location_id WHERE $1 IN ('admin','staff') AND wbl_asset_allowed($2,a.id,'asset_read')`, append(assetColumns, registerColumn{"from_location", "Dari lokasi", false}, registerColumn{"to_location", "Ke lokasi", false}, registerColumn{"reason", "Alasan", false}, registerColumn{"actor", "Pengguna", false}, registerColumn{"created_at", "Tanggal mutasi", false})
	case "revaluation":
		return `SELECT v.id,a.name AS title,CASE WHEN v.approved_at IS NULL THEN 'menunggu persetujuan' ELSE 'disetujui' END AS status,b.name AS unit,c.name AS category,coalesce(dept.name,'') AS department,a.location_id,v.appraisal_on::timestamptz AS record_date,concat_ws(' ',a.inventory_no,a.name,v.reference_no) AS search_text,jsonb_build_object(` + reportAssetData + `'reference',v.reference_no,'appraisal_on',v.appraisal_on,'applies_from',v.applies_from,'proposed_value',v.proposed_value::text,'previous_value',v.previous_value::text,'status',CASE WHEN v.approved_at IS NULL THEN 'menunggu persetujuan' ELSE 'disetujui' END) AS data` + assetRegisterFrom + ` JOIN asset_revaluations v ON v.asset_id=a.id WHERE $1='admin' AND $2::uuid IS NOT NULL`, append(assetColumns, registerColumn{"reference", "Referensi", false}, registerColumn{"appraisal_on", "Tanggal penilaian", false}, registerColumn{"applies_from", "Berlaku mulai", false}, registerColumn{"previous_value", "Nilai sebelumnya", true}, registerColumn{"proposed_value", "Nilai usulan", true}, registerColumn{"status", "Tahap", false})
	case "maintenance-cost":
		return `SELECT cost.id,a.name AS title,CASE WHEN cost.stage='estimate' THEN 'estimasi' WHEN cost.verified_at IS NULL THEN 'realisasi belum diverifikasi' ELSE 'realisasi terverifikasi' END AS status,b.name AS unit,c.name AS category,coalesce(dept.name,'') AS department,a.location_id,cost.created_at AS record_date,concat_ws(' ',a.inventory_no,a.name,w.title,cost.description,w.vendor) AS search_text,jsonb_build_object(` + reportAssetData + `'title',w.title,'kind',cost.kind,'description',cost.description,'quantity',cost.quantity::text,'unit_price',cost.unit_price::text,'subtotal',cost.subtotal::text,'stage',cost.stage,'verified_at',cost.verified_at,'created_at',cost.created_at) AS data` + assetRegisterFrom + ` JOIN work_orders w ON w.asset_id=a.id JOIN work_order_costs cost ON cost.work_order_id=w.id WHERE $1 IN ('admin','staff') AND (w.requested_by=$2 OR w.assignee_id=$2 OR wbl_maintenance_granted($2,w.asset_id,'approve') OR wbl_maintenance_granted($2,w.asset_id,'verify'))`, append(assetColumns, registerColumn{"title", "Pekerjaan", false}, registerColumn{"description", "Uraian biaya", false}, registerColumn{"stage", "Pencatatan", false}, registerColumn{"quantity", "Jumlah", true}, registerColumn{"unit_price", "Harga satuan", true}, registerColumn{"subtotal", "Subtotal", true}, registerColumn{"verified_at", "Terverifikasi pada", false})
	case "stocktake":
		return `SELECT i.id,i.name AS title,coalesce(i.result,'belum diperiksa') AS status,b.name AS unit,coalesce(c.name,'') AS category,coalesce(dept.name,'') AS department,a.location_id,s.starts_on::timestamptz AS record_date,concat_ws(' ',i.inventory_no,i.name,s.name,i.notes) AS search_text,jsonb_build_object('asset_id',i.asset_id,'asset',i.name,'inventory_no',i.inventory_no,'unit',b.name,'session',s.name,'expected_location',i.expected_location,'actual_location',i.actual_location,'status',coalesce(i.result,'belum diperiksa'),'notes',i.notes,'verified_at',i.verified_at) AS data FROM verification_items i JOIN verification_sessions s ON s.id=i.session_id JOIN business_units b ON b.id=s.unit_id LEFT JOIN assets a ON a.id=i.asset_id LEFT JOIN categories c ON c.id=a.category_id LEFT JOIN departments dept ON dept.id=a.department_id WHERE ($1='admin' OR wbl_verification_assigned($2,s.id))`, []registerColumn{{"session", "Sesi", false}, {"inventory_no", "Inventaris", false}, {"asset", "Aset", false}, {"unit", "Unit bisnis", false}, {"expected_location", "Lokasi awal", false}, {"actual_location", "Lokasi aktual", false}, {"status", "Hasil", false}, {"notes", "Catatan", false}}
	case "document-register":
		return `SELECT d.id,d.title,CASE WHEN d.archived_at IS NULL THEN 'aktif' ELSE 'arsip' END AS status,''::text AS unit,d.category,coalesce(d.department,'') AS department,NULL::uuid AS location_id,coalesce(first_v.created_at,d.created_at) AS record_date,concat_ws(' ',d.title,d.category,d.department,first_u.full_name) AS search_text,jsonb_build_object('id',d.id,'title',d.title,'category',d.category,'department',d.department,'first_uploaded_at',coalesce(first_v.created_at,d.created_at),'first_uploader',first_u.full_name,'latest_uploader',latest_u.full_name,'latest_uploaded_at',latest_v.created_at,'version_no',latest_v.version_no::text,'status',CASE WHEN d.archived_at IS NULL THEN 'aktif' ELSE 'arsip' END) AS data FROM documents d LEFT JOIN LATERAL(SELECT created_at,uploaded_by FROM document_versions WHERE document_id=d.id ORDER BY version_no LIMIT 1) first_v ON true LEFT JOIN LATERAL(SELECT created_at,uploaded_by,version_no FROM document_versions WHERE document_id=d.id ORDER BY version_no DESC LIMIT 1) latest_v ON true LEFT JOIN users first_u ON first_u.id=coalesce(first_v.uploaded_by,d.pic_id) LEFT JOIN users latest_u ON latest_u.id=latest_v.uploaded_by WHERE (d.sensitivity='internal' OR $1='admin') AND wbl_document_allowed($2,d.id,'asset_read')`, []registerColumn{{"title", "Dokumen", false}, {"category", "Jenis", false}, {"department", "Departemen", false}, {"first_uploader", "Pengunggah pertama", false}, {"first_uploaded_at", "Unggah pertama", false}, {"latest_uploader", "Pengunggah versi terbaru", false}, {"version_no", "Versi", true}, {"status", "Status", false}}
	case "disposal-register":
		return `SELECT d.id,a.name AS title,d.status,b.name AS unit,c.name AS category,coalesce(dept.name,'') AS department,a.location_id,d.created_at AS record_date,concat_ws(' ',d.request_no,a.inventory_no,a.name,d.reason) AS search_text,jsonb_build_object(` + reportAssetData + `'request_no',d.request_no,'status',d.status,'reason',d.reason,'book_value',CASE WHEN $1='admin' THEN f.book_value::text END,'proceeds',CASE WHEN $1='admin' THEN f.proceeds::text END,'disposal_cost',CASE WHEN $1='admin' THEN f.costs::text END,'created_at',d.created_at) AS data` + assetRegisterFrom + ` JOIN disposal_requests d ON d.asset_id=a.id LEFT JOIN disposal_financial_snapshots f ON f.request_id=d.id AND f.asset_id=a.id WHERE (d.status<>'draft' OR d.requested_by=$2) AND $1 IN ('admin','staff') AND wbl_asset_allowed($2,a.id,'asset_read')`, append(assetColumns, registerColumn{"request_no", "Pengajuan", false}, registerColumn{"reason", "Alasan", false}, registerColumn{"status", "Tahap", false}, registerColumn{"book_value", "Nilai buku", true}, registerColumn{"proceeds", "Hasil aktual", true}, registerColumn{"disposal_cost", "Biaya disposal", true})
	}
	return "", nil
}
