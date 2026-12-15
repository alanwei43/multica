package daemon

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/multica-ai/multica/server/pkg/protocol"
)

func TestTaskSSHRepoTarget(t *testing.T) {
	for _, raw := range []string{"https://github.com/alice/project", "git@github.com:alice/project.git", "ssh://git@github.com/alice/project.git"} {
		got, ok := sshPushTarget(raw)
		if !ok || got.URL() != "git@github.com:alice/project.git" {
			t.Fatalf("bad target for %q: %#v", raw, got)
		}
	}
	for _, raw := range []string{"https://evil.example/a/b", "https://github.com:444/a/b", "https://bob@github.com/a/b", "https://github.com/a/../b", "https://github.com/a/b?q=1", "git@github.com:bad"} {
		if _, ok := sshPushTarget(raw); ok {
			t.Fatalf("accepted %q", raw)
		}
	}
}

func TestTaskSSHPreparesKeyOnlyForBoundPush(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip(err)
	}
	const userID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	t.Setenv("MULTICA_TASK_SSH_LOCAL", "1")
	t.Setenv("MULTICA_TASK_SSH_OWNER_ID", userID)
	store := t.TempDir()
	if err := os.Chmod(store, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MULTICA_SSH_KEY", store)
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(knownHosts, []byte("# offline fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MULTICA_TASK_SSH_KNOWN_HOSTS", knownHosts)
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	targets := &sync.Map{}
	targets.Store(checkout, taskSSHTarget{Host: "github.com", Repo: "alice/repo.git"})
	d := &Daemon{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	d.registerActiveRepoCheckoutTask("offline-token", activeRepoCheckoutTask{
		RuntimeOwnerID: userID, AgentGitIdentityMode: protocol.TaskCreatorSSHMode,
		GitTaskCreator: &protocol.TaskGitCreator{UserID: userID, Username: "alice", Email: "alice@example.com", PushAllowed: true},
		SSHCheckouts:   targets,
	})
	call := func(token, repo string) *httptest.ResponseRecorder {
		payload, _ := json.Marshal(taskSSHRequest{Checkout: checkout, Host: "github.com", Repo: repo})
		req := httptest.NewRequest(http.MethodPost, "/repo/task-ssh", bytes.NewReader(payload))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		d.taskSSHHandler(rec, req)
		return rec
	}
	if got := call("offline-token", "alice/other.git"); got.Code != http.StatusForbidden {
		t.Fatalf("got %d", got.Code)
	}
	if _, err := os.Stat(filepath.Join(store, "alice")); !os.IsNotExist(err) {
		t.Fatalf("created before authorized: %v", err)
	}
	got := call("offline-token", "alice/repo.git")
	if got.Code != http.StatusOK || strings.Contains(got.Body.String(), "PRIVATE KEY") {
		t.Fatalf("response %d payload contained key material: %v", got.Code, strings.Contains(got.Body.String(), "PRIVATE KEY"))
	}
	var result taskSSHResponse
	if err := json.Unmarshal(got.Body.Bytes(), &result); err != nil || result.IdentityFile != filepath.Join(store, "alice", "id_rsa") || result.KnownHosts != knownHosts {
		t.Fatalf("bad key binding: %v", err)
	}
	d.clearActiveRepoCheckoutTask("offline-token")
	if got := call("offline-token", "alice/repo.git"); got.Code != http.StatusUnauthorized {
		t.Fatalf("stale token status=%d", got.Code)
	}
}
