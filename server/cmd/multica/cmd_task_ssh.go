package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var taskSSHHostName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)+$`)
var taskReceivePack = regexp.MustCompile(`^git-receive-pack '([A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)+)'$`)

func init() {
	repoCmd.AddCommand(&cobra.Command{
		Use: "task-ssh", Hidden: true, DisableFlagParsing: true, SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error { return runTaskSSH(cmd.Context(), args) },
	})
}

func parseTaskSSHArgs(args []string) (string, string, error) {
	// Git can send -o SendEnv=GIT_PROTOCOL; do not forward any client options.
	if len(args) == 4 && args[0] == "-o" && args[1] == "SendEnv=GIT_PROTOCOL" {
		args = args[2:]
	}
	if len(args) != 2 {
		return "", "", fmt.Errorf("only registered Git SSH pushes are supported")
	}
	host, ok := strings.CutPrefix(args[0], "git@")
	match := taskReceivePack.FindStringSubmatch(args[1])
	if !ok || !taskSSHHostName.MatchString(host) || len(match) != 3 {
		return "", "", fmt.Errorf("only registered Git SSH pushes are supported")
	}
	return host, match[1], nil
}

func runTaskSSH(ctx context.Context, args []string) error {
	host, repo, err := parseTaskSSHArgs(args)
	if err != nil {
		return err
	}
	port, err := strconv.ParseUint(os.Getenv("MULTICA_DAEMON_PORT"), 10, 16)
	token := os.Getenv("MULTICA_TOKEN")
	if err != nil || port == 0 || token == "" {
		return fmt.Errorf("task SSH requires an active Multica runtime task")
	}
	// Git invokes the SSH transport from the checkout. Resolve to its exact
	// root; the daemon independently requires a task-bound registered checkout.
	wd, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return fmt.Errorf("resolve task checkout: %w", err)
	}
	data, err := json.Marshal(map[string]string{"host": host, "repo": repo, "checkout": strings.TrimSpace(string(wd))})
	if err != nil {
		return err
	}
	prepare, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(prepare, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/repo/task-ssh", port), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("task SSH authorization failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("task SSH authorization denied (%d): %s", res.StatusCode, strings.TrimSpace(string(msg)))
	}
	var cfg struct {
		IdentityFile string `json:"identity_file"`
		KnownHosts   string `json:"known_hosts"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&cfg); err != nil {
		return fmt.Errorf("invalid task SSH authorization response")
	}
	if !filepath.IsAbs(cfg.IdentityFile) || !filepath.IsAbs(cfg.KnownHosts) || strings.ContainsAny(cfg.IdentityFile+cfg.KnownHosts, "\r\n\x00%") {
		return fmt.Errorf("invalid task SSH configuration path")
	}
	known := strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(cfg.KnownHosts)
	ssh := exec.CommandContext(ctx, "ssh", "-F", "/dev/null", "-T", "-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none",
		"-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no", "-o", "GlobalKnownHostsFile=/dev/null", "-o", "UserKnownHostsFile=\""+known+"\"",
		"-i", cfg.IdentityFile, "git@"+host, "git-receive-pack '"+repo+"'")
	ssh.Stdin = os.Stdin
	ssh.Stdout = os.Stdout
	ssh.Stderr = os.Stderr
	return ssh.Run()
}
