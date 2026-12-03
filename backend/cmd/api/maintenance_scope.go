package apiapp

import (
	"strings"
	"time"
)

type maintenanceScope struct {
	WorkType             string `json:"work_type"`
	EstimatedDuration    int    `json:"estimated_duration_minutes"`
	FailureAt            string `json:"failure_at"`
	FailureType          string `json:"failure_type"`
	Severity             string `json:"severity"`
	OperationalImpact    string `json:"operational_impact"`
	ActionPlan           string `json:"action_plan"`
	EstimatedDowntime    int    `json:"estimated_downtime_minutes"`
	MaterialRequirements string `json:"material_requirements"`
}

func (s maintenanceScope) valid() bool {
	if len(s.WorkType) > 240 || len(s.FailureType) > 240 || s.EstimatedDuration < 0 || s.EstimatedDuration > 525600 || s.EstimatedDowntime < 0 || s.EstimatedDowntime > 5256000 {
		return false
	}
	for _, value := range []string{s.OperationalImpact, s.ActionPlan, s.MaterialRequirements} {
		if len(value) > 4000 {
			return false
		}
	}
	if s.Severity != "" && !strings.Contains("|low|moderate|high|critical|", "|"+s.Severity+"|") {
		return false
	}
	if s.FailureAt != "" {
		value, err := time.Parse(time.RFC3339, s.FailureAt)
		if err != nil || value.Year() < 1900 || value.Year() > 2200 {
			return false
		}
	}
	return true
}

type maintenanceInspection struct {
	Findings          string `json:"findings"`
	Recommendations   string `json:"recommendations"`
	InspectionResults string `json:"inspection_results"`
	ConditionAfter    string `json:"condition_after"`
}

func (s maintenanceInspection) valid() bool {
	return len(s.Findings) <= 4000 && len(s.Recommendations) <= 4000 && len(s.InspectionResults) <= 4000 && (s.ConditionAfter == "" || s.ConditionAfter == "baik" || s.ConditionAfter == "perlu_perbaikan" || s.ConditionAfter == "rusak")
}
