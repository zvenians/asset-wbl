package apiapp

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"regexp"
	"strings"
)

var maintenanceQuantity = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,3})?$`)

func (a app) maintenanceCost(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var input struct {
		Kind        string `json:"kind"`
		Stage       string `json:"stage"`
		Description string `json:"description"`
		Unit        string `json:"unit"`
		Quantity    string `json:"quantity"`
		Price       string `json:"unit_price"`
		RequestKey  string `json:"request_key"`
		Evidence    string `json:"evidence_id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil || !maintenanceQuantity.MatchString(input.Quantity) || !vehicleMoney.MatchString(input.Price) || !strings.Contains("|labor|material|spare_part|vendor|transport|other|", "|"+input.Kind+"|") || (input.Stage != "estimate" && input.Stage != "actual") || len([]rune(strings.TrimSpace(input.Description))) < 3 || len(input.Description) > 500 || len(input.Unit) > 40 || !disposalUUID.MatchString(input.RequestKey) {
		fail(w, 422, "Lengkapi jenis, uraian, jumlah, satuan dan harga biaya")
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Transaksi belum tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var owner, assignee *string
	var status, approval string
	if tx.QueryRow(r.Context(), `SELECT requested_by,assignee_id,status,approval_status FROM work_orders WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &assignee, &status, &approval) != nil {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	if status == "selesai" || approval == "rejected" {
		fail(w, 409, "Biaya pekerjaan final tidak dapat ditambah")
		return
	}
	if input.Stage == "estimate" && (owner == nil || *owner != who(r).ID) {
		fail(w, 403, "Hanya pemohon dapat menambah estimasi")
		return
	}
	if input.Stage == "actual" && (assignee == nil || *assignee != who(r).ID || approval != "approved" || (status != "dikerjakan" && status != "verifikasi")) {
		fail(w, 403, "Realisasi hanya dicatat teknisi pada pekerjaan yang disetujui")
		return
	}
	if input.Evidence != "" {
		var valid bool
		if !disposalUUID.MatchString(input.Evidence) || tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM maintenance_evidence WHERE id=$1 AND work_order_id=$2 AND kind IN ('invoice','quotation','handover','other') AND ($3='estimate' OR kind<>'quotation'))`, input.Evidence, id, input.Stage).Scan(&valid) != nil || !valid {
			fail(w, 422, "Pilih bukti biaya pada pekerjaan yang sama")
			return
		}
	}
	var cost string
	var duplicate bool
	if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM work_order_costs WHERE request_key=$1)`, input.RequestKey).Scan(&duplicate); err != nil {
		fail(w, 503, "Biaya belum bisa diperiksa")
		return
	}
	if duplicate {
		if tx.QueryRow(r.Context(), `SELECT id FROM work_order_costs WHERE request_key=$1 AND work_order_id=$2 AND created_by=$3 AND kind=$4 AND stage=$5 AND description=$6 AND quantity=$7::numeric AND unit_price=$8::numeric AND unit=$9 AND evidence_id IS NOT DISTINCT FROM nullif($10,'')::uuid`, input.RequestKey, id, who(r).ID, input.Kind, input.Stage, input.Description, input.Quantity, input.Price, input.Unit, input.Evidence).Scan(&cost) != nil {
			fail(w, 409, "Kunci pengiriman sudah dipakai untuk biaya lain")
			return
		}
		respond(w, 200, map[string]string{"id": cost})
		return
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO work_order_costs(work_order_id,kind,stage,description,unit,quantity,unit_price,created_by,request_key,evidence_id) VALUES($1,$2,$3,$4,$5,$6::numeric,$7::numeric,$8,$9,nullif($10,'')::uuid) RETURNING id`, id, input.Kind, input.Stage, input.Description, input.Unit, input.Quantity, input.Price, who(r).ID, input.RequestKey, input.Evidence).Scan(&cost)
	if err != nil {
		fail(w, 422, "Biaya belum tersimpan. Periksa jumlah dan nominal")
		return
	}
	if input.Stage == "estimate" && approval == "approved" {
		if _, err = tx.Exec(r.Context(), `UPDATE work_orders SET approval_status='pending',status='menunggu_persetujuan',approved_by=NULL,approved_at=NULL WHERE id=$1`, id); err != nil {
			fail(w, 503, "Persetujuan ulang belum tersimpan")
			return
		}
		if _, err = tx.Exec(r.Context(), `INSERT INTO maintenance_events(work_order_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,'cost_reapproval',$3,'menunggu_persetujuan','Estimasi biaya berubah setelah persetujuan')`, id, who(r).ID, status); err != nil {
			fail(w, 503, "Riwayat persetujuan ulang belum tersimpan")
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `UPDATE work_orders SET estimated_cost=(SELECT coalesce(sum(subtotal),0) FROM work_order_costs WHERE work_order_id=$1 AND stage='estimate'),actual_cost=(SELECT coalesce(sum(subtotal),0) FROM work_order_costs WHERE work_order_id=$1 AND stage='actual') WHERE id=$1`, id); err != nil {
		fail(w, 503, "Total biaya belum tersimpan")
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO audit_log(actor_id,action,entity_type,entity_id,changes) VALUES($1,'cost_add','work_order',$2,jsonb_build_object('cost_id',$3::text,'stage',$4::text,'quantity',$5::numeric,'unit_price',$6::numeric))`, who(r).ID, id, cost, input.Stage, input.Quantity, input.Price); err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Audit biaya belum tersimpan")
		return
	}
	respond(w, 201, map[string]string{"id": cost})
}

func (a app) maintenanceDetail(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Pekerjaan tidak ditemukan")
		return
	}
	var result json.RawMessage
	err := a.db.QueryRow(r.Context(), `SELECT jsonb_build_object('id',w.id,'asset_id',w.asset_id,'asset',a.name,'inventory_no',a.inventory_no,'title',w.title,'description',w.description,'scope',w.scope,'inspection_result',w.inspection_result,'priority',w.priority,'vendor',w.vendor,'status',w.status,'approval_status',w.approval_status,'requested_by',w.requested_by,'assignee_id',w.assignee_id,'starts_on',w.starts_on,'due_on',w.due_on,'diagnosis',w.diagnosis,'action_taken',w.action_taken,'checklist',coalesce(nullif(w.checklist,'null'::jsonb),'[]'::jsonb),
 'kind',CASE WHEN w.plan_id IS NULL THEN 'corrective' ELSE 'preventive' END,'can_edit',w.requested_by=$2::uuid,'can_execute',w.assignee_id=$2::uuid AND w.approval_status='approved','can_verify',wbl_maintenance_granted($2,w.asset_id,'verify') AND w.requested_by IS DISTINCT FROM $2::uuid AND w.assignee_id IS DISTINCT FROM $2::uuid,'root_cause',w.root_cause,'test_results',w.test_results,'downtime_minutes',w.downtime_minutes,
 'costs',coalesce((SELECT jsonb_agg(jsonb_build_object('id',c.id,'kind',c.kind,'stage',c.stage,'description',c.description,'unit',c.unit,'quantity',c.quantity::text,'unit_price',c.unit_price::text,'subtotal',c.subtotal::text,'evidence_id',c.evidence_id,'evidence_name',(SELECT filename FROM maintenance_evidence WHERE id=c.evidence_id),'verified_at',c.verified_at) ORDER BY c.created_at) FROM work_order_costs c WHERE c.work_order_id=w.id),'[]'),
 'events',coalesce((SELECT jsonb_agg(jsonb_build_object('id',e.id,'actor',u.full_name,'action',e.action,'from',e.from_status,'to',e.to_status,'note',e.note,'created_at',e.created_at) ORDER BY e.created_at) FROM maintenance_events e JOIN users u ON u.id=e.actor_id WHERE e.work_order_id=w.id),'[]'))
 FROM work_orders w JOIN assets a ON a.id=w.asset_id WHERE w.id=$1 AND (w.requested_by=$2 OR w.assignee_id=$2 OR wbl_maintenance_granted($2,w.asset_id,'approve') OR wbl_maintenance_granted($2,w.asset_id,'verify'))`, id, who(r).ID).Scan(&result)
	if err != nil {
		fail(w, 404, "Pekerjaan tidak ditemukan atau di luar lingkup Anda")
		return
	}
	respond(w, 200, result)
}

func (a app) assetMaintenanceHistory(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if !disposalUUID.MatchString(id) {
		fail(w, 404, "Aset tidak ditemukan")
		return
	}
	var result json.RawMessage
	err := a.db.QueryRow(r.Context(), `WITH permitted AS (SELECT w.* FROM work_orders w WHERE w.asset_id=$1 AND (w.requested_by=$2 OR w.assignee_id=$2 OR wbl_maintenance_granted($2,w.asset_id,'approve') OR wbl_maintenance_granted($2,w.asset_id,'verify'))),totals AS(
 SELECT coalesce(sum(c.subtotal) FILTER(WHERE w.plan_id IS NOT NULL),0) AS preventive,coalesce(sum(c.subtotal) FILTER(WHERE w.report_id IS NOT NULL),0) AS corrective,coalesce(sum(c.subtotal) FILTER(WHERE extract(year FROM c.verified_at AT TIME ZONE 'Asia/Makassar')=extract(year FROM now() AT TIME ZONE 'Asia/Makassar')),0) AS current_year,coalesce(sum(c.subtotal),0) AS all_time FROM permitted w JOIN work_order_costs c ON c.work_order_id=w.id WHERE c.stage='actual' AND c.verified_at IS NOT NULL)
 SELECT jsonb_build_object('preventive',preventive::text,'corrective',corrective::text,'current_year',current_year::text,'all_time',all_time::text,'work_orders',coalesce((SELECT jsonb_agg(jsonb_build_object('id',id,'title',title,'status',status,'vendor',vendor,'due_on',due_on,'completed_on',completed_on,'actual_cost',actual_cost::text,'verified_at',verified_at,'kind',CASE WHEN plan_id IS NULL THEN 'corrective' ELSE 'preventive' END) ORDER BY created_at DESC) FROM permitted),'[]')) FROM totals`, id, who(r).ID).Scan(&result)
	if err != nil {
		fail(w, 503, "Riwayat maintenance belum tersedia")
		return
	}
	respond(w, 200, result)
}
