package protocol

import "testing"

func TestTaskGitUsername(t *testing.T) {
	for _, tc := range []struct{ email, want string }{
		{"Alice+git@example.org", "Alice+git"},
		{"alice@example.org", "alice"},
		{"../alice@example.org", ""},
		{"alice/bob@example.org", ""},
		{"alice@a@b", ""},
		{"Alice <alice@example.org>", ""},
		{"alice@example.org\n", ""},
	} {
		t.Run(tc.email, func(t *testing.T) {
			got, ok := TaskGitUsername(tc.email)
			if got != tc.want || ok != (tc.want != "") {
				t.Fatalf("got (%q,%v), expected %q", got, ok, tc.want)
			}
		})
	}
}
