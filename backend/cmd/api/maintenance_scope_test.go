package apiapp

import "testing"

func TestMaintenanceScopeValidation(t *testing.T) {
	for _, test := range []struct {
		name  string
		scope maintenanceScope
		valid bool
	}{
		{"empty historical profile", maintenanceScope{}, true},
		{"timezone recorded", maintenanceScope{FailureAt: "2026-12-03T10:15:00+08:00", Severity: "critical", EstimatedDuration: 120}, true},
		{"timezone missing", maintenanceScope{FailureAt: "2026-12-03T10:15"}, false},
		{"negative downtime", maintenanceScope{EstimatedDowntime: -1}, false},
		{"invalid severity", maintenanceScope{Severity: "arbitrary"}, false},
		{"excessive duration", maintenanceScope{EstimatedDuration: 525601}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.scope.valid() != test.valid {
				t.Fatal(test.scope)
			}
		})
	}
	if (maintenanceInspection{ConditionAfter: "fixed"}).valid() {
		t.Fatal("unknown condition accepted")
	}
}
