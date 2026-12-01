package apiapp

import (
	"slices"
	"testing"
)

func TestDisposalResponsibilities(t *testing.T) {
	for _, tc := range []struct {
		status, role, actor string
		want                []string
	}{
		{"submitted", "admin", "owner", []string{"cancel"}},
		{"revision", "admin", "owner", []string{"resubmit", "cancel"}},
		{"approved", "admin", "owner", nil},
		{"submitted", "admin", "reviewer", []string{"approve", "request_revision", "reject"}},
		{"approved", "admin", "reviewer", []string{"complete", "request_revision"}},
		{"draft", "staff", "other", nil},
		{"submitted", "reporter", "owner", nil},
	} {
		if got := disposalActions("owner", tc.status, tc.actor, tc.role, false, []string{"approve", "complete"}); !slices.Equal(got, tc.want) {
			t.Errorf("%s %s %s = %v, want %v", tc.status, tc.role, tc.actor, got, tc.want)
		}
	}
}
