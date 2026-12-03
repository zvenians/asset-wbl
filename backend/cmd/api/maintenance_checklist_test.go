package apiapp

import "testing"

func TestMaintenanceChecklistFormats(t *testing.T) {
	for _, raw := range []string{`["Periksa filter"]`, `[{"label":"Periksa filter","checked":true}]`} {
		labels, ok := maintenanceLabels([]byte(raw))
		if !ok || len(labels) != 1 || labels[0] != "Periksa filter" {
			t.Fatal("historical checklist lost", raw)
		}
	}
	for _, raw := range []string{`{}`, `[4]`, `[{"checked":true}]`} {
		if _, ok := maintenanceLabels([]byte(raw)); ok {
			t.Fatal("invalid checklist accepted", raw)
		}
	}
}
