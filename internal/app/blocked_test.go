package app

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder lss did not put in an agent's skills shows as blocked in the
// interface state until sync --force backs it up and links the hub's copy.
func TestBlockedSkills(t *testing.T) {
	root, remote, _ := setup(t)
	d := newDevice(t, root, "pc", ".claude")
	d.ok("init", "--name", "pc", "--repo", remote)
	d.ok("new", "notes")
	if b := buildState().Blocked; len(b) != 0 {
		t.Fatalf("nothing should be blocked yet: %+v", b)
	}
	// the agent folder holds its own notes (written by hand)
	own := d.path(".claude", "skills", "notes")
	os.RemoveAll(own)
	writeSkill(t, own, "notes", "my own copy")
	b := buildState().Blocked
	if len(b) != 1 || b[0].Skill != "notes" || len(b[0].Agents) == 0 {
		t.Fatalf("blocked = %+v", b)
	}
	d.ok("sync", "--force")
	if b := buildState().Blocked; len(b) != 0 {
		t.Fatalf("still blocked after sync --force: %+v", b)
	}
	matches, _ := filepath.Glob(d.path(".lss", "backups", "*", "*", "notes"))
	if len(matches) == 0 {
		t.Fatal("the own copy was not backed up")
	}
}
