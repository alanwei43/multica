package repocache

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestTaskCreatorUsesIndependentLocalConfig(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	ctx := context.Background()
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		if err := runGitContext(ctx, "-C", dir, "init", "-q"); err != nil {
			t.Fatal(err)
		}
	}
	for i, dir := range []string{a, b} {
		name := []string{"alice", "bob"}[i]
		if err := configureTaskCreatorIdentity(ctx, dir, WorktreeParams{TaskCreatorName: name, TaskCreatorEmail: name + "@example.com"}); err != nil {
			t.Fatal(err)
		}
	}
	for i, dir := range []string{a, b} {
		name := []string{"alice", "bob"}[i]
		out, err := runGitOutputContext(ctx, "-C", dir, "config", "--local", "--get", "user.email")
		if err != nil || strings.TrimSpace(string(out)) != name+"@example.com" {
			t.Fatalf("%q %v", out, err)
		}
		out, err = runGitOutputContext(ctx, "-C", dir, "config", "--local", "--get", "remote.origin.pushurl")
		if err != nil || strings.TrimSpace(string(out)) != taskCreatorNoPushURL {
			t.Fatalf("unexpected push destination %q %v", out, err)
		}
	}
}
