package apiapp

import "encoding/json"

type maintenanceCheck struct {
	Label   string `json:"label"`
	Checked bool   `json:"checked"`
}

func maintenanceLabels(raw []byte) ([]string, bool) {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil, false
	}
	labels := []string{}
	for _, item := range items {
		var label string
		if json.Unmarshal(item, &label) != nil {
			var check maintenanceCheck
			if json.Unmarshal(item, &check) != nil || check.Label == "" {
				return nil, false
			}
			label = check.Label
		}
		labels = append(labels, label)
	}
	return labels, true
}
