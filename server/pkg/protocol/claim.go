package protocol

import (
	"net/mail"
	"regexp"
	"strings"
	"time"
)

// DaemonBatchClaimRequestTimeout is the existing HTTP client timeout and WS
// execution budget. Servers must leave room inside it for claim recovery and
// response delivery so installed daemons can still receive partial batches.
const DaemonBatchClaimRequestTimeout = 5 * time.Second

const (
	TaskCreatorSSHMode               = "task_creator_ssh"
	DaemonCapabilityTaskCreatorSSHV1 = "task-creator-ssh-v1"
)

type TaskGitCreator struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	Email       string `json:"email"`
	PushAllowed bool   `json:"push_allowed"`
}

var taskGitUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)

// TaskGitUsername derives the path-safe login prefix from a validated bare
// login address, not an arbitrary actor name.
func TaskGitUsername(email string) (string, bool) {
	prefix, domain, ok := strings.Cut(email, "@")
	if !ok || domain == "" || strings.Contains(domain, "@") || !taskGitUsernamePattern.MatchString(prefix) {
		return "", false
	}
	for _, ch := range email {
		if ch <= 32 || ch >= 127 || ch == '<' || ch == '>' {
			return "", false
		}
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return "", false
	}
	return prefix, true
}
