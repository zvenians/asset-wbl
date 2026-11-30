package apiapp

// Demo responsibilities for the current workspace roles.
func disposalActions(owner, status, actor, role string) []string {
	if role != "admin" && role != "staff" {
		return []string{}
	}
	if owner == actor {
		switch status {
		case "submitted", "draft":
			return []string{"cancel"}
		case "revision":
			return []string{"resubmit", "cancel"}
		}
	} else if role == "admin" {
		switch status {
		case "submitted":
			return []string{"approve", "request_revision", "reject"}
		case "approved":
			return []string{"complete", "request_revision"}
		}
	}
	return []string{}
}
