package apiapp

import "testing"

func TestMaintenanceEvidenceFollowsAssignmentAndStage(t *testing.T) {
	owner, technician := "owner", "technician"
	if hasMaintenanceKind(maintenanceEvidenceKinds(owner, &owner, &technician, "menunggu_persetujuan", "pending"), "invoice") {
		t.Fatal("pending request cannot upload actual billing evidence")
	}
	if !hasMaintenanceKind(maintenanceEvidenceKinds(owner, &owner, &technician, "menunggu_persetujuan", "pending"), "quotation") {
		t.Fatal("requester must be able to support estimated costs")
	}
	if !hasMaintenanceKind(maintenanceEvidenceKinds(technician, &owner, &technician, "dikerjakan", "approved"), "after") {
		t.Fatal("assigned technician cannot document repair")
	}
	if len(maintenanceEvidenceKinds("unrelated", &owner, &technician, "dikerjakan", "approved")) != 0 {
		t.Fatal("unrelated actor can upload evidence")
	}
	if len(maintenanceEvidenceKinds(technician, &owner, &technician, "selesai", "approved")) != 0 {
		t.Fatal("final work order accepts new evidence")
	}
}
