package daemon

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/multica-ai/multica/server/internal/taskssh"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// sshPushTarget accepts a registered repository URL, not a destination chosen
// by the agent. Scope the transport to approved default-port SSH hosts.
type taskSSHTarget struct {
	Host string
	Repo string
}

var taskSSHHost = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)+$`)
var sshRepoPart = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

func sshPushTarget(raw string) (taskSSHTarget, bool) {
	if strings.HasPrefix(raw, "git@") && !strings.Contains(raw, "://") {
		host, path, ok := strings.Cut(strings.TrimPrefix(raw, "git@"), ":")
		if !ok {
			return taskSSHTarget{}, false
		}
		raw = "ssh://git@" + host + "/" + path
	}
	u, err := url.Parse(raw)
	if err != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || u.Port() != "" {
		return taskSSHTarget{}, false
	}
	host := strings.ToLower(u.Host)
	if !taskSSHHost.MatchString(host) {
		return taskSSHTarget{}, false
	}
	allowed := host == "github.com" || host == "gitlab.com"
	for _, candidate := range strings.Split(os.Getenv("MULTICA_TASK_SSH_ALLOWED_HOSTS"), ",") {
		if strings.ToLower(strings.TrimSpace(candidate)) == host {
			allowed = true
		}
	}
	if !allowed {
		return taskSSHTarget{}, false
	}
	if u.Scheme == "ssh" {
		if u.User == nil || u.User.String() != "git" {
			return taskSSHTarget{}, false
		}
	} else if u.Scheme != "https" || u.User != nil {
		return taskSSHTarget{}, false
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(parts) < 2 || (host == "github.com" && len(parts) != 2) {
		return taskSSHTarget{}, false
	}
	for _, p := range parts {
		if !sshRepoPart.MatchString(p) {
			return taskSSHTarget{}, false
		}
	}
	repo := strings.Join(parts, "/")
	if !strings.HasSuffix(repo, ".git") {
		repo += ".git"
	}
	return taskSSHTarget{Host: host, Repo: repo}, true
}
func (t taskSSHTarget) URL() string { return "git@" + t.Host + ":" + t.Repo }

type taskSSHRequest struct {
	Checkout string `json:"checkout"`
	Host     string `json:"host"`
	Repo     string `json:"repo"`
}
type taskSSHResponse struct {
	IdentityFile string `json:"identity_file"`
	KnownHosts   string `json:"known_hosts"`
}

func (d *Daemon) taskSSHHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	task, auth := d.activeRepoCheckoutTask(r)
	if auth != repoCheckoutAuthOK {
		d.writeRepoCheckoutAuthError(w, auth)
		return
	}
	creator := task.GitTaskCreator
	if task.AgentGitIdentityMode != protocol.TaskCreatorSSHMode || creator == nil || !creator.PushAllowed ||
		creator.UserID != task.RuntimeOwnerID || os.Getenv("MULTICA_TASK_SSH_LOCAL") != "1" ||
		os.Getenv("MULTICA_TASK_SSH_OWNER_ID") != creator.UserID || creator.UserID == "" || task.SSHCheckouts == nil {
		http.Error(w, "Task creator SSH push is not authorized on this runtime", http.StatusForbidden)
		return
	}
	var req taskSSHRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || !filepath.IsAbs(req.Checkout) {
		http.Error(w, "Invalid SSH request", http.StatusBadRequest)
		return
	}
	dir, err := filepath.EvalSymlinks(req.Checkout)
	if err != nil {
		http.Error(w, "Checkout unavailable", http.StatusForbidden)
		return
	}
	target, found := task.SSHCheckouts.Load(dir)
	if !found || target != (taskSSHTarget{Host: req.Host, Repo: req.Repo}) {
		http.Error(w, "SSH push target is not registered for this checkout", http.StatusForbidden)
		return
	}
	knownHosts := os.Getenv("MULTICA_TASK_SSH_KNOWN_HOSTS")
	fi, err := os.Lstat(knownHosts)
	if !filepath.IsAbs(knownHosts) || strings.ContainsAny(knownHosts, "\r\n\x00%") || err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0022 != 0 {
		http.Error(w, "Configure a verified MULTICA_TASK_SSH_KNOWN_HOSTS file", http.StatusServiceUnavailable)
		return
	}
	store, err := taskssh.NewFromEnv()
	if err != nil {
		http.Error(w, "Task SSH key store unavailable", http.StatusServiceUnavailable)
		return
	}
	if _, err = store.Ensure(r.Context(), creator.UserID, creator.Username); err != nil {
		http.Error(w, "Cannot obtain the task SSH key", http.StatusConflict)
		return
	}
	key, err := store.PrivateKeyPath(r.Context(), creator.UserID, creator.Username)
	if err != nil {
		http.Error(w, "Task SSH key unavailable", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(taskSSHResponse{IdentityFile: key, KnownHosts: knownHosts})
}
