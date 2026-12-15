// Package gitx runs the git command line. lss relies on the user's own git
// and its credential helper (Git Credential Manager on Windows, the macOS
// keychain, or `gh auth setup-git`) so it never stores GitHub tokens itself.
package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Run runs git in dir and returns trimmed stdout.
func Run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0", // fail instead of hanging on a password prompt
		"LC_ALL=C",
	)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, msg)
	}
	return strings.TrimSpace(out.String()), nil
}

// Available reports whether git is on PATH.
func Available() error {
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("git is not installed or not on PATH (Windows: install Git for Windows; macOS: xcode-select --install)")
	}
	return nil
}

// IsRepo reports whether dir is the top of a git work tree.
func IsRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// HasRemote reports whether origin is configured.
func HasRemote(dir string) bool {
	out, err := Run(dir, "remote")
	return err == nil && strings.Contains("\n"+out+"\n", "\norigin\n")
}

// RemoteHasBranches reports whether the remote repository has any branch.
func RemoteHasBranches(dir string) (bool, error) {
	out, err := Run(dir, "ls-remote", "--heads", "origin")
	if err != nil {
		return false, err
	}
	return out != "", nil
}

// CurrentBranch returns the checked-out branch name.
func CurrentBranch(dir string) (string, error) {
	return Run(dir, "symbolic-ref", "--short", "HEAD")
}

// Dirty reports whether the work tree has uncommitted changes.
func Dirty(dir string) (bool, error) {
	out, err := Run(dir, "status", "--porcelain")
	return out != "", err
}

// HasUpstream reports whether the current branch tracks a remote branch.
func HasUpstream(dir string) bool {
	_, err := Run(dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	return err == nil
}

// AheadBehind returns how many commits HEAD is ahead/behind its upstream.
func AheadBehind(dir string) (ahead, behind int, err error) {
	out, err := Run(dir, "rev-list", "--left-right", "--count", "HEAD...@{u}")
	if err != nil {
		return 0, 0, err
	}
	_, err = fmt.Sscanf(out, "%d\t%d", &ahead, &behind)
	return
}

// HasCommits reports whether HEAD points at a commit.
func HasCommits(dir string) bool {
	_, err := Run(dir, "rev-parse", "--verify", "HEAD")
	return err == nil
}

// ConfigureRepo applies settings that keep the hub identical across OSes.
func ConfigureRepo(dir string) error {
	settings := [][2]string{
		{"core.autocrlf", "false"}, // .gitattributes decides line endings
		{"core.precomposeunicode", "true"},
		{"core.quotepath", "false"},
		{"pull.rebase", "true"},
		{"rebase.autoStash", "true"},
	}
	for _, s := range settings {
		if _, err := Run(dir, "config", s[0], s[1]); err != nil {
			return err
		}
	}
	return nil
}

// EnsureIdentity sets a repo-local author when the user has none, so commits
// from a fresh machine do not fail.
func EnsureIdentity(dir, deviceName string) error {
	if name, _ := Run(dir, "config", "user.name"); name == "" {
		if _, err := Run(dir, "config", "user.name", "lss ("+deviceName+")"); err != nil {
			return err
		}
	}
	if email, _ := Run(dir, "config", "user.email"); email == "" {
		if _, err := Run(dir, "config", "user.email", "lss@localhost"); err != nil {
			return err
		}
	}
	return nil
}
