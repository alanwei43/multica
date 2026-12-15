package repocache

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const taskCreatorPushURLKey = "multica.taskcreatorpushurl"
const taskCreatorNoPushURL = "ssh://git@invalid.invalid/no-push"

func configureTaskCreatorIdentity(ctx context.Context, dir string, p WorktreeParams) error {
	info, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil || !info.IsDir() || p.TaskCreatorName == "" || p.TaskCreatorEmail == "" {
		return fmt.Errorf("a task-owned independent checkout and verified identity are required")
	}
	if strings.ContainsAny(p.TaskCreatorName+p.TaskCreatorEmail, "\r\n\x00") {
		return fmt.Errorf("invalid Git identity")
	}
	for _, section := range []string{"user", "author", "committer"} {
		for _, field := range []struct{ key, value string }{{"name", p.TaskCreatorName}, {"email", p.TaskCreatorEmail}} {
			if err := runGitContext(ctx, "-C", dir, "config", "--local", "--replace-all", section+"."+field.key, field.value); err != nil {
				return err
			}
		}
	}
	pushURL := p.TaskCreatorPushURL
	if pushURL == "" {
		pushURL = taskCreatorNoPushURL
	}
	if err := runGitContext(ctx, "-C", dir, "config", "--local", "--replace-all", "remote.origin.pushurl", pushURL); err != nil {
		return err
	}
	if err := runGitContext(ctx, "-C", dir, "config", "--local", taskCreatorPushURLKey, pushURL); err != nil {
		return err
	}
	return nil
}

// A reused checkout from creator mode contains creator-specific local
// identity. Do not silently offer it to a legacy task after a mode change.
func rejectLegacyTaskCreatorCheckout(ctx context.Context, dir string) error {
	_, err := runGitOutputContext(ctx, "-C", dir, "config", "--local", "--get", taskCreatorPushURLKey)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil
		}
		return err
	}
	return fmt.Errorf("checkout has task creator Git identity; use a new checkout path after changing modes")
}
