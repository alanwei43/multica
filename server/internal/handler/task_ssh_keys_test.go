package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireLocalTaskSSHOwner(t *testing.T) {
	const owner = "8c20e545-dd37-42c6-bc11-ff3148b8bb5b"
	const another = "dbce8aac-afcd-4dfa-9bd6-ae0f40266eec"
	tests := []struct {
		name, enabled, configured, user, actor string
		status                                 int
	}{
		{"owner session", "1", owner, owner, "", http.StatusOK},
		{"disabled", "", owner, owner, "", http.StatusNotFound},
		{"other user", "1", owner, another, "", http.StatusNotFound},
		{"no owner", "1", "", owner, "", http.StatusNotFound},
		{"invalid owner", "1", "bad", "bad", "", http.StatusNotFound},
		{"no session", "1", owner, "", "", http.StatusUnauthorized},
		{"task", "1", owner, owner, "task_token", http.StatusForbidden},
		{"mcp", "1", owner, owner, "mcp", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MULTICA_TASK_SSH_LOCAL", tt.enabled)
			t.Setenv("MULTICA_TASK_SSH_OWNER_ID", tt.configured)
			r := httptest.NewRequest(http.MethodPost, "/api/me/task-ssh-key/generate", nil)
			r.Header.Set("X-User-ID", tt.user)
			r.Header.Set("X-Actor-Source", tt.actor)
			w := httptest.NewRecorder()

			id, ok := requireLocalTaskSSHOwner(w, r)
			wantID := ""
			if tt.status == http.StatusOK {
				wantID = owner
			}
			if id != wantID || ok != (tt.status == http.StatusOK) || w.Code != tt.status {
				t.Fatalf("got (%q, %t), status %d; wanted status %d", id, ok, w.Code, tt.status)
			}
		})
	}
}
