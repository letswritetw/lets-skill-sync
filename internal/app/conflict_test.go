package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// twoDevices returns two devices that share a hub holding pdf-tools (from
// src) and a skill written by hand.
func twoDevices(t *testing.T) (a, b *device, src string) {
	root, remote, src := setup(t)
	url := "file:///" + strings.TrimPrefix(filepath.ToSlash(src), "/")
	a = newDevice(t, root, "a", ".claude")
	a.ok("init", "--name", "a", "--repo", remote)
	a.ok("install", url, "--skill", "pdf-tools")
	a.ok("new", "mine")
	a.ok("push")
	b = newDevice(t, root, "b", ".claude")
	b.ok("init", "--name", "b", "--repo", remote)
	return a, b, src
}

func upstream(t *testing.T, src, body string) {
	t.Helper()
	writeSkill(t, filepath.Join(src, "skills", "pdf-tools"), "pdf-tools", body)
	git(t, src, "commit", "-qam", body)
}

// Both computers updated the same skill before either pushed. That is the
// same upstream seen at two moments, so the newer one wins by itself.
func TestBothDevicesUpdatedTheSameSkill(t *testing.T) {
	a, b, src := twoDevices(t)
	hub := []string{".lss", "hub", "skills", "pdf-tools"}
	upstream(t, src, "v2")
	b.ok("update")
	time.Sleep(1100 * time.Millisecond) // updated_at has one-second steps
	a.ok("update")
	a.ok("push")
	b.ok("push") // same content, different updated_at
	a.ok("pull")

	// different versions, the newer one on the device that pushes last
	upstream(t, src, "v3")
	a.ok("update")
	a.ok("push")
	time.Sleep(1100 * time.Millisecond)
	upstream(t, src, "v4")
	b.ok("update")
	b.ok("push")
	a.ok("pull")
	for _, d := range []*device{a, b} {
		if s := readSkill(t, d.path(hub...)); !strings.Contains(s, "v4") {
			t.Fatalf("want v4, got:\n%s", s)
		}
	}

	// a version pinned on one device stays, though the other went further
	upstream(t, src, "v5")
	b.ok("update")
	b.ok("pin", "pdf-tools")
	time.Sleep(1100 * time.Millisecond)
	upstream(t, src, "v6")
	a.ok("update")
	a.ok("push")
	b.ok("push")
	a.ok("pull")
	for _, d := range []*device{a, b} {
		if s := readSkill(t, d.path(hub...)); !strings.Contains(s, "v5") {
			t.Fatalf("want the pinned v5, got:\n%s", s)
		}
		if out := d.ok("list"); !strings.Contains(out, "pinned") {
			t.Fatalf("the pin was lost:\n%s", out)
		}
		if s := git(t, d.path(".lss", "hub"), "status", "--porcelain"); s != "" {
			t.Fatalf("hub left dirty: %s", s)
		}
	}
}

// What a person wrote is never chosen for them.
func TestHandWrittenConflictIsLeftToTheUser(t *testing.T) {
	a, b, _ := twoDevices(t)
	mine := []string{".lss", "hub", "skills", "mine"}
	writeSkill(t, a.path(mine...), "mine", "from a")
	a.ok("push")
	writeSkill(t, b.path(mine...), "mine", "from b")
	_, err := b.run("push")
	if err == nil || !strings.Contains(err.Error(), "skills/mine/SKILL.md") || !strings.Contains(chinese(err), "mine") {
		t.Fatalf("want an error naming the file, got %v / %s", err, chinese(err))
	}
	if !strings.Contains(readSkill(t, b.path(mine...)), "from b") {
		t.Fatal("the hub was changed")
	}
	for _, f := range []string{"MERGE_HEAD", "rebase-merge"} {
		if _, err := os.Stat(b.path(".lss", "hub", ".git", f)); err == nil {
			t.Fatalf("%s left behind", f)
		}
	}
	if s := git(t, b.path(".lss", "hub"), "status", "--porcelain"); s != "" {
		t.Fatalf("hub left dirty: %s", s)
	}
}

// The newer version is already on GitHub: this device takes it whole,
// including files only the older version had.
func TestNewerUpdateOnGitHubWins(t *testing.T) {
	a, b, src := twoDevices(t)
	extra := filepath.Join(src, "skills", "pdf-tools", "old.txt")
	must(t, os.WriteFile(extra, []byte("only in v2"), 0o644))
	git(t, src, "add", "-A")
	upstream(t, src, "v2")
	b.ok("update")
	time.Sleep(1100 * time.Millisecond)
	must(t, os.Remove(extra))
	upstream(t, src, "v3")
	a.ok("update")
	a.ok("push")
	b.ok("push")
	p := b.path(".lss", "hub", "skills", "pdf-tools")
	if !strings.Contains(readSkill(t, p), "v3") || exists(filepath.Join(p, "old.txt")) {
		t.Fatal("want v3 and nothing else")
	}
	if !strings.Contains(readSkill(t, b.path(".claude", "skills", "pdf-tools")), "v3") {
		t.Fatal("v3 was not deployed")
	}
}

// An edit made after updating is not dropped for the other device's update.
func TestEditAfterUpdateIsLeftToTheUser(t *testing.T) {
	a, b, src := twoDevices(t)
	upstream(t, src, "v2")
	b.ok("update")
	p := b.path(".lss", "hub", "skills", "pdf-tools")
	writeSkill(t, p, "pdf-tools", "v2 plus my edit")
	time.Sleep(1100 * time.Millisecond)
	upstream(t, src, "v3")
	a.ok("update")
	a.ok("push")
	if _, err := b.run("push"); err == nil {
		t.Fatal("want a conflict")
	}
	if !strings.Contains(readSkill(t, p), "my edit") {
		t.Fatal("the edit was lost")
	}
}

// A hand edit to an installed skill against an update of it is not a pair of
// updates; nothing is thrown away.
func TestEditAgainstUpdateIsLeftToTheUser(t *testing.T) {
	a, b, src := twoDevices(t)
	upstream(t, src, "v2")
	a.ok("update")
	a.ok("push")
	p := b.path(".lss", "hub", "skills", "pdf-tools")
	writeSkill(t, p, "pdf-tools", "my edit")
	if _, err := b.run("push"); err == nil {
		t.Fatal("want a conflict")
	}
	if !strings.Contains(readSkill(t, p), "my edit") {
		t.Fatal("the edit was lost")
	}
}
