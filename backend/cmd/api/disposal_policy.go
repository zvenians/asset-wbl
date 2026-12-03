package apiapp

import "slices"

func disposalActions(owner, status, actor, role string, staged bool, grants []string) []string {
	if role != "admin" && role != "staff" {
		return []string{}
	}
	if owner == actor {
		switch status {
		case "draft", "submitted":
			return []string{"cancel"}
		case "revision":
			return []string{"resubmit", "cancel"}
		}
		return []string{}
	}
	capability := ""
	switch status {
	case "submitted":
		capability = "approve"
		if staged {
			capability = "verify"
		}
	case "accounting":
		capability = "account"
	case "pending_approval":
		capability = "approve"
	case "approved":
		capability = "complete"
	}
	if capability == "" || !slices.Contains(grants, capability) {
		return []string{}
	}
	if capability == "complete" {
		return []string{"complete", "request_revision"}
	}
	return []string{capability, "request_revision", "reject"}
}
