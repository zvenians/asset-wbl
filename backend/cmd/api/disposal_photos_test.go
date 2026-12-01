package apiapp

import "testing"

func TestCanUploadDisposalPhoto(t *testing.T) {
	cases := []struct {
		name, owner, status, user, role string
		want                            bool
	}{
		{"applicant submitted", "owner", "submitted", "owner", "staff", true},
		{"applicant revision", "owner", "revision", "owner", "admin", true},
		{"applicant approved", "owner", "approved", "owner", "staff", false},
		{"other staff", "owner", "submitted", "other", "staff", false},
		{"admin review", "owner", "approved", "admin", "admin", true},
		{"admin own request", "owner", "approved", "owner", "admin", false},
		{"completed", "owner", "completed", "admin", "admin", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := canUploadDisposalPhoto(tc.owner, tc.status, tc.user, tc.role == "admin")
			if got != tc.want {
				t.Fatalf("got %t, want %t", got, tc.want)
			}
		})
	}
}
