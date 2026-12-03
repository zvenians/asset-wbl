package worker

import "testing"

func TestMaintenanceReminderIntervals(t *testing.T) {
	days, err := maintenanceReminderDays("")
	if err != nil || len(days) != 6 || days[0] != 30 || days[5] != 0 {
		t.Fatal(days, err)
	}
	days, err = maintenanceReminderDays("7, 3,7,0")
	if err != nil || len(days) != 3 {
		t.Fatal("duplicates not removed", days, err)
	}
	for _, raw := range []string{"-1", "366", "tomorrow", ","} {
		if _, err = maintenanceReminderDays(raw); err == nil {
			t.Fatal("invalid interval accepted", raw)
		}
	}
}
