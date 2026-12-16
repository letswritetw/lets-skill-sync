package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func bare(t *testing.T, root, name string) string {
	t.Helper()
	p := filepath.Join(root, name)
	must(t, os.MkdirAll(p, 0o755))
	git(t, p, "init", "-q", "--bare")
	return p
}

func TestChangeRemote(t *testing.T) {
	root, remote, src := setup(t)
	pc := newDevice(t, root, "pc", ".claude")
	pc.ok("init", "--name", "pc", "--repo", remote)
	pc.ok("install", fileURL(src), "--skill", "pdf-tools")
	pc.ok("push")

	// an empty repo: the hub moves there
	moved := bare(t, root, "moved.git")
	rep, out, err := runRep(t, "remote", moved)
	if err != nil || rep.Remote != "moved" {
		t.Fatalf("move: %v %+v\n%s", err, rep, out)
	}
	if got := git(t, moved, "ls-tree", "-r", "--name-only", "main"); !strings.Contains(got, "pdf-tools/SKILL.md") {
		t.Fatalf("the new repo lacks the skills:\n%s", got)
	}
	if strings.TrimSpace(pc.ok("remote")) != moved {
		t.Fatalf("remote is %q", pc.ok("remote"))
	}

	// the same hub at another address: only the address changes
	mirror := filepath.Join(root, "mirror.git")
	git(t, root, "clone", "-q", "--bare", moved, mirror)
	rep, out, err = runRep(t, "remote", mirror)
	if err != nil || rep.Remote != "renamed" {
		t.Fatalf("rename: %v %+v\n%s", err, rep, out)
	}

	// a repo holding another hub: refused, then taken with --replace
	other := bare(t, root, "other.git")
	mac := newDevice(t, root, "mac", ".claude")
	mac.ok("init", "--name", "mac", "--repo", other)
	mac.ok("install", fileURL(src), "--skill", "code-review")
	mac.ok("push")

	pc.t.Setenv("LSS_USER_HOME", pc.home)
	pc.t.Setenv("LSS_HOME", filepath.Join(pc.home, ".lss"))
	rep, _, err = runRep(t, "remote", other)
	if err == nil || rep.Remote != "conflict" || !strings.Contains(chinese(err), "另一套 skills") {
		t.Fatalf("want a conflict, got %v %+v", err, rep)
	}
	if strings.TrimSpace(pc.ok("remote")) != mirror {
		t.Fatal("a refused change still changed the remote")
	}
	rep, out, err = runRep(t, "remote", other, "--replace")
	if err != nil || rep.Remote != "replaced" {
		t.Fatalf("replace: %v %+v\n%s", err, rep, out)
	}
	if _, err := os.Stat(filepath.Join(rep.Backup, "skills", "pdf-tools", "SKILL.md")); err != nil {
		t.Fatalf("the old hub was not backed up: %v", err)
	}
	list := pc.ok("list")
	if !strings.Contains(list, "code-review") || strings.Contains(list, "pdf-tools") {
		t.Fatalf("list after replace:\n%s", list)
	}
	if _, err := os.Stat(pc.path(".claude", "skills", "code-review", "SKILL.md")); err != nil {
		t.Fatal("the other hub's skill did not reach the agent")
	}
	if _, err := os.Stat(pc.path(".claude", "skills", "pdf-tools")); err == nil {
		t.Fatal("the old hub's skill is still in the agent")
	}

	// unreachable
	if _, _, err := runRep(t, "remote", filepath.Join(root, "nope.git")); err == nil || !strings.Contains(chinese(err), "連不到") {
		t.Fatalf("want unreachable, got %v", err)
	}
}
