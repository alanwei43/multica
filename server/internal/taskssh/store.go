// Package taskssh implements the opt-in, trusted local SSH key store.
package taskssh

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"github.com/multica-ai/multica/server/pkg/protocol"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var ErrNotFound = errors.New("task SSH key not generated")
var ErrConflict = errors.New("unsafe or conflicting task SSH key store")
var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
var validUUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type PublicKey struct {
	PublicKey   string    `json:"public_key"`
	Fingerprint string    `json:"fingerprint"`
	GeneratedAt time.Time `json:"generated_at"`
}
type Store struct {
	root     string
	fallback bool
}

func Username(email string) (string, error) {
	if username, ok := protocol.TaskGitUsername(email); ok {
		return username, nil
	}
	return "", ErrConflict
}
func NewFromEnv() (*Store, error) {
	root := os.Getenv("MULTICA_SSH_KEY")
	fallback := root == ""
	if fallback {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		root, err = filepath.EvalSymlinks(home)
		if err != nil {
			return nil, err
		}
	}
	if !filepath.IsAbs(root) || filepath.Dir(root) == root || strings.ContainsAny(root, "\r\n\x00") {
		return nil, ErrConflict
	}
	return &Store{root: filepath.Clean(root), fallback: fallback}, nil
}
func (s *Store) target(userID, username string) (string, error) {
	if !validName.MatchString(username) || !validUUID.MatchString(userID) {
		return "", ErrConflict
	}
	return filepath.Join(s.root, strings.ToLower(username)), nil
}
func (s *Store) checkRoot() error {
	real, err := filepath.EvalSymlinks(s.root)
	if err != nil {
		return err
	}
	if real != s.root {
		return ErrConflict
	}
	f, err := os.Lstat(s.root)
	if err != nil {
		return err
	}
	if !f.IsDir() || f.Mode().Perm()&0022 != 0 || (!s.fallback && f.Mode().Perm()&0077 != 0) {
		return ErrConflict
	}
	return nil
}
func checkedFile(path string, private bool) (os.FileInfo, error) {
	f, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !f.Mode().IsRegular() || f.Mode().Perm()&0022 != 0 || (private && f.Mode().Perm()&0077 != 0) || f.Size() > 16384 {
		return nil, ErrConflict
	}
	return f, nil
}
func (s *Store) Get(ctx context.Context, userID, username string) (PublicKey, error) {
	if err := ctx.Err(); err != nil {
		return PublicKey{}, err
	}
	dir, err := s.target(userID, username)
	if err != nil {
		return PublicKey{}, err
	}
	if err = s.checkRoot(); err != nil {
		if os.IsNotExist(err) {
			return PublicKey{}, ErrNotFound
		}
		return PublicKey{}, err
	}
	f, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return PublicKey{}, ErrNotFound
	}
	if err != nil {
		return PublicKey{}, err
	}
	if !f.IsDir() || f.Mode().Perm()&0077 != 0 {
		return PublicKey{}, ErrConflict
	}
	ownerPath := filepath.Join(dir, "owner")
	if _, err = checkedFile(ownerPath, true); err != nil {
		return PublicKey{}, ErrConflict
	}
	owner, err := os.ReadFile(ownerPath)
	if err != nil || string(owner) != strings.ToLower(userID)+"\n" {
		return PublicKey{}, ErrConflict
	}
	keyPath := filepath.Join(dir, "id_rsa")
	if _, err = checkedFile(keyPath, true); err != nil {
		return PublicKey{}, ErrConflict
	}
	pubPath := keyPath + ".pub"
	fi, err := checkedFile(pubPath, false)
	if err != nil {
		return PublicKey{}, ErrConflict
	}
	pub, err := os.ReadFile(pubPath)
	if err != nil {
		return PublicKey{}, ErrConflict
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	derived, err := exec.CommandContext(ctx, "ssh-keygen", "-y", "-P", "", "-f", keyPath).Output()
	if err != nil {
		return PublicKey{}, ErrConflict
	}
	fields := strings.Fields(string(pub))
	other := strings.Fields(string(derived))
	if len(fields) < 2 || len(other) < 2 || fields[0] != "ssh-rsa" || fields[0] != other[0] || fields[1] != other[1] {
		return PublicKey{}, ErrConflict
	}
	raw, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return PublicKey{}, ErrConflict
	}
	sum := sha256.Sum256(raw)
	return PublicKey{PublicKey: fields[0] + " " + fields[1], Fingerprint: "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), GeneratedAt: fi.ModTime().UTC()}, nil
}
func (s *Store) PrivateKeyPath(ctx context.Context, userID, username string) (string, error) {
	if _, err := s.Get(ctx, userID, username); err != nil {
		return "", err
	}
	dir, _ := s.target(userID, username)
	return filepath.Join(dir, "id_rsa"), nil
}
func (s *Store) Ensure(ctx context.Context, userID, username string) (PublicKey, error) {
	dir, err := s.target(userID, username)
	if err != nil {
		return PublicKey{}, err
	}
	if k, err := s.Get(ctx, userID, username); !errors.Is(err, ErrNotFound) {
		return k, err
	}
	if !s.fallback {
		if err := os.Mkdir(s.root, 0700); err != nil && !os.IsExist(err) {
			return PublicKey{}, err
		}
	}
	if err := s.checkRoot(); err != nil {
		return PublicKey{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	lock := filepath.Join(s.root, ".generate-"+strings.ToLower(username))
	for {
		err := os.Mkdir(lock, 0700)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return PublicKey{}, err
		}
		select {
		case <-ctx.Done():
			return PublicKey{}, ctx.Err()
		case <-time.After(30 * time.Millisecond):
		}
	}
	defer os.Remove(lock)
	if k, err := s.Get(ctx, userID, username); !errors.Is(err, ErrNotFound) {
		return k, err
	}
	stage, err := os.MkdirTemp(s.root, ".staging-")
	if err != nil {
		return PublicKey{}, err
	}
	defer os.RemoveAll(stage)
	keyPath := filepath.Join(stage, "id_rsa")
	if err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "rsa", "-b", "3072", "-N", "", "-C", "multica-task-ssh", "-f", keyPath).Run(); err != nil {
		return PublicKey{}, errors.New("task SSH key generation failed")
	}
	if err := os.Chmod(keyPath, 0600); err != nil {
		return PublicKey{}, err
	}
	if err := os.Chmod(keyPath+".pub", 0644); err != nil {
		return PublicKey{}, err
	}
	if err := os.WriteFile(filepath.Join(stage, "owner"), []byte(strings.ToLower(userID)+"\n"), 0600); err != nil {
		return PublicKey{}, err
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		return PublicKey{}, ErrConflict
	}
	if err := os.Rename(stage, dir); err != nil {
		return PublicKey{}, err
	}
	return s.Get(ctx, userID, username)
}
