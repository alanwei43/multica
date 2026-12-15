package main

import "testing"

func TestTaskSSHArguments(t *testing.T) {
	host, repo, err := parseTaskSSHArgs([]string{"git@github.com", "git-receive-pack 'alice/test.git'"})
	if err != nil || host != "github.com" || repo != "alice/test.git" {
		t.Fatalf("%q %q %v", host, repo, err)
	}
	for _, args := range [][]string{
		{"ssh.example.com", "git-receive-pack 'alice/test.git'"},
		{"git@github.com", "git-upload-pack 'alice/test.git'"},
		{"-i", "surprise", "git@github.com", "git-receive-pack 'alice/test.git'"},
		{"git@github.com", "git-receive-pack 'alice/../other.git'"},
	} {
		if _, _, err := parseTaskSSHArgs(args); err == nil {
			t.Fatalf("unexpected accepted arguments: %v", args)
		}
	}
}
