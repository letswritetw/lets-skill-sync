package paths

import (
	"path/filepath"
	"testing"
)

func TestExpandAndPortable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LSS_USER_HOME", home)
	t.Setenv("LSS_TEST_VAR", filepath.Join(home, "v"))
	got, _ := Expand("~/.claude/skills")
	if want := filepath.Join(home, ".claude", "skills"); got != want {
		t.Errorf("got %s want %s", got, want)
	}
	got, _ = Expand("%LSS_TEST_VAR%/x")
	if want := filepath.Join(home, "v", "x"); got != want {
		t.Errorf("got %s want %s", got, want)
	}
	if p := Portable(filepath.Join(home, ".codex", "skills")); p != "~/.codex/skills" {
		t.Errorf("portable: %s", p)
	}
}
