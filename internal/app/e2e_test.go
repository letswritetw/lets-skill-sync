package app

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/letswritetw/lets-skill-sync/internal/deploy"
)

// device simulates one computer: its own home folder and lss home.
type device struct {
	t    *testing.T
	home string
}

func newDevice(t *testing.T, root, name string, agents ...string) *device {
	d := &device{t: t, home: filepath.Join(root, name)}
	for _, a := range agents {
		must(t, os.MkdirAll(filepath.Join(d.home, a), 0o755))
	}
	return d
}

func (d *device) run(args ...string) (string, error) {
	d.t.Helper()
	d.t.Setenv("LSS_USER_HOME", d.home)
	d.t.Setenv("LSS_HOME", filepath.Join(d.home, ".lss"))
	var out bytes.Buffer
	a := &App{Out: &out, Err: &out}
	err := a.Run(args)
	return out.String(), err
}

func (d *device) ok(args ...string) string {
	d.t.Helper()
	out, err := d.run(args...)
	if err != nil {
		d.t.Fatalf("lss %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func (d *device) path(p ...string) string {
	return filepath.Join(append([]string{d.home}, p...)...)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "init.defaultBranch=main"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeSkill(t *testing.T, dir, name, body string) {
	t.Helper()
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: test "+name+"\n---\n"+body+"\n"), 0o644))
}

func readSkill(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	must(t, err)
	return string(b)
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// setup creates a bare "GitHub" remote whose HEAD names a branch that does
// not exist yet (like a fresh repo whose default is master while we push
// main), plus a source repo with two skills.
func setup(t *testing.T) (root, remote, src string) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root = t.TempDir()
	remote = filepath.Join(root, "remote.git")
	must(t, os.MkdirAll(remote, 0o755))
	git(t, remote, "init", "-q", "--bare")
	git(t, remote, "symbolic-ref", "HEAD", "refs/heads/master")

	src = filepath.Join(root, "src")
	writeSkill(t, filepath.Join(src, "skills", "pdf-tools"), "pdf-tools", "v1")
	writeSkill(t, filepath.Join(src, "skills", "Code_Review"), "Code Review!", "review") // invalid name → normalised
	git(t, src, "init", "-q")
	git(t, src, "add", "-A")
	git(t, src, "commit", "-qm", "init")
	return
}

func TestTwoDevicesSyncThroughGit(t *testing.T) {
	root, remote, src := setup(t)
	srcURL := "file://" + filepath.ToSlash(src)
	if !strings.HasPrefix(srcURL, "file:///") {
		srcURL = "file:///" + filepath.ToSlash(src) // Windows: file:///C:/...
	}

	mac := newDevice(t, root, "mac", ".claude", ".codex")
	mac.ok("init", "--name", "mac-mini", "--repo", remote)
	out := mac.ok("install", srcURL, "--all")
	if !strings.Contains(out, "code-review") || !strings.Contains(out, "pdf-tools") {
		t.Fatalf("install output:\n%s", out)
	}
	for _, p := range []string{".claude/skills/pdf-tools", ".agents/skills/code-review"} {
		if !exists(mac.path(p)) {
			t.Fatalf("missing %s on mac", p)
		}
	}
	mac.ok("push")

	// second device: everything arrives with one init
	pc := newDevice(t, root, "pc", ".claude")
	pc.ok("init", "--name", "win-pc", "--repo", remote, "--mode", "copy")
	got := readSkill(t, pc.path(".claude", "skills", "pdf-tools"))
	if !strings.Contains(got, "v1") {
		t.Fatalf("pc did not receive pdf-tools: %q", got)
	}
	if !exists(pc.path(".claude", "skills", "pdf-tools", deploy.Marker)) {
		t.Fatal("copy mode should leave a marker")
	}
	if exists(pc.path(".agents", "skills")) {
		t.Fatal("codex not detected on pc, should not be synced")
	}

	// both devices install different skills without pulling first: no conflict
	writeSkill(t, filepath.Join(root, "mine", "notes"), "notes", "n1")
	writeSkill(t, filepath.Join(root, "mine", "shell-helper"), "shell-helper", "s1")
	pc.ok("install", filepath.Join(root, "mine", "notes"))
	mac.ok("install", filepath.Join(root, "mine", "shell-helper"))
	pc.ok("push")
	mac.ok("push") // rebases over pc's commit
	pc.ok("pull")
	for _, d := range []*device{mac, pc} {
		for _, s := range []string{"notes", "shell-helper", "pdf-tools", "code-review"} {
			if !exists(d.path(".claude", "skills", s)) {
				t.Fatalf("%s missing %s", d.home, s)
			}
		}
	}

	// edits travel too; copy mode updates the copy
	f := filepath.Join(mac.home, ".lss", "hub", "skills", "notes", "SKILL.md")
	must(t, os.WriteFile(f, []byte("---\nname: notes\ndescription: x\n---\nn2 edited on mac\n"), 0o644))
	mac.ok("push")
	out = pc.ok("pull")
	if !strings.Contains(readSkill(t, pc.path(".claude", "skills", "notes")), "n2 edited on mac") {
		t.Fatalf("edit did not reach pc:\n%s", out)
	}

	// a hand-made skill in the agent folder is never touched
	writeSkill(t, pc.path(".claude", "skills", "my-own"), "my-own", "mine")
	writeSkill(t, pc.path(".claude", "skills", "code-review-x"), "x", "x")

	// removal on one device removes everywhere
	mac.ok("remove", "shell-helper")
	mac.ok("push")
	pc.ok("pull")
	if exists(pc.path(".claude", "skills", "shell-helper")) || exists(mac.path(".claude", "skills", "shell-helper")) {
		t.Fatal("shell-helper should be gone on both devices")
	}
	if !exists(pc.path(".claude", "skills", "my-own")) {
		t.Fatal("unmanaged skill was deleted")
	}

	// exclude keeps a skill off one device only
	pc.ok("exclude", "pdf-tools")
	if exists(pc.path(".claude", "skills", "pdf-tools")) {
		t.Fatal("excluded skill still on pc")
	}
	pc.ok("push")
	mac.ok("pull")
	if !exists(mac.path(".claude", "skills", "pdf-tools")) {
		t.Fatal("exclude on pc must not affect mac")
	}

	// update picks up upstream changes
	writeSkill(t, filepath.Join(src, "skills", "pdf-tools"), "pdf-tools", "v2")
	git(t, src, "commit", "-qam", "v2")
	out = mac.ok("update", "--check")
	if !strings.Contains(out, "1 update(s) available") {
		t.Fatalf("update --check:\n%s", out)
	}
	mac.ok("update")
	if !strings.Contains(readSkill(t, mac.path(".claude", "skills", "pdf-tools")), "v2") {
		t.Fatal("update did not apply")
	}

	// pinned skills stay put
	mac.ok("pin", "code-review")
	writeSkill(t, filepath.Join(src, "skills", "Code_Review"), "Code Review!", "review v2")
	git(t, src, "commit", "-qam", "cr2")
	mac.ok("update")
	if strings.Contains(readSkill(t, mac.path(".claude", "skills", "code-review")), "review v2") {
		t.Fatal("pinned skill was updated")
	}

	out = mac.ok("devices")
	if !strings.Contains(out, "mac-mini") || !strings.Contains(out, "win-pc") {
		t.Fatalf("devices:\n%s", out)
	}
	if out := mac.ok("doctor"); !strings.Contains(out, "All good") {
		t.Fatalf("doctor:\n%s", out)
	}
}

func TestConflictIsAbortedCleanly(t *testing.T) {
	root, remote, _ := setup(t)
	a := newDevice(t, root, "a", ".claude")
	b := newDevice(t, root, "b", ".claude")
	a.ok("init", "--repo", remote)
	a.ok("new", "shared")
	a.ok("push")
	b.ok("init", "--repo", remote)

	fa := filepath.Join(a.home, ".lss", "hub", "skills", "shared", "SKILL.md")
	fb := filepath.Join(b.home, ".lss", "hub", "skills", "shared", "SKILL.md")
	must(t, os.WriteFile(fa, []byte("---\nname: shared\n---\nfrom a\n"), 0o644))
	must(t, os.WriteFile(fb, []byte("---\nname: shared\n---\nfrom b\n"), 0o644))
	a.ok("push")
	_, err := b.run("push")
	if err == nil || !strings.Contains(err.Error(), "left unchanged") {
		t.Fatalf("expected a clean conflict error, got %v", err)
	}
	if !strings.Contains(readSkill(t, filepath.Join(b.home, ".lss", "hub", "skills", "shared")), "from b") {
		t.Fatal("b's local edit was lost")
	}
	if exists(filepath.Join(b.home, ".lss", "hub", ".git", "rebase-merge")) {
		t.Fatal("rebase left in progress")
	}
}

func TestUnmanagedFolderIsSkippedUnlessForced(t *testing.T) {
	root, _, _ := setup(t)
	d := newDevice(t, root, "d", ".claude")
	d.ok("init")
	writeSkill(t, d.path(".claude", "skills", "dup"), "dup", "user's own")
	writeSkill(t, filepath.Join(root, "dup"), "dup", "from hub")
	out := d.ok("install", filepath.Join(root, "dup"))
	if !strings.Contains(out, "skipped") {
		t.Fatalf("expected skip:\n%s", out)
	}
	if !strings.Contains(readSkill(t, d.path(".claude", "skills", "dup")), "user's own") {
		t.Fatal("user folder overwritten")
	}
	d.ok("sync", "--force")
	if !strings.Contains(readSkill(t, d.path(".claude", "skills", "dup")), "from hub") {
		t.Fatal("force did not replace")
	}
	baks, _ := filepath.Glob(filepath.Join(d.home, ".lss", "backups", "*", "claude", "dup"))
	if len(baks) != 1 || !strings.Contains(readSkill(t, baks[0]), "user's own") {
		t.Fatalf("no backup made: %v", baks)
	}
}
