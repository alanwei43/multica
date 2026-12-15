package taskssh

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

func TestEnsureConcurrentAndOwnerBound(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip(err)
	}
	t.Setenv("MULTICA_SSH_KEY", filepath.Join(t.TempDir(), "keys"))
	s, err := NewFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const userA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const userB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	if _, err = s.Get(ctx, userA, "Alice"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	var keys [2]PublicKey
	var errs [2]error
	var wg sync.WaitGroup
	for i := range keys {
		wg.Add(1)
		go func() { defer wg.Done(); keys[i], errs[i] = s.Ensure(ctx, userA, "Alice") }()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || keys[0].Fingerprint == "" || keys[0] != keys[1] {
		t.Fatalf("inconsistent key records: %v", errs)
	}
	if _, err := s.Ensure(ctx, userB, "alice"); !errors.Is(err, ErrConflict) {
		t.Fatalf("collision: %v", err)
	}
	path, err := s.PrivateKeyPath(ctx, userA, "alice")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Stat(path)
	if err != nil || f.Mode().Perm() != 0600 {
		t.Fatalf("bad private key permissions: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(s.root, "alice", "id_rsa.pub"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, userA, "alice"); !errors.Is(err, ErrConflict) {
		t.Fatalf("symlink: %v", err)
	}
}
