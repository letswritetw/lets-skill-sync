package app

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Xcode's Claude Agent and Codex read skills from their own folders, and
// only exist on macOS.
func TestXcodeAgents(t *testing.T) {
	root, remote, src := setup(t)
	srcURL := "file://" + filepath.ToSlash(src)
	if !strings.HasPrefix(srcURL, "file:///") {
		srcURL = "file:///" + filepath.ToSlash(src)
	}
	cfg := filepath.Join("Library", "Developer", "Xcode", "CodingAssistant")
	d := newDevice(t, root, "mac", filepath.Join(cfg, "ClaudeAgentConfig"), filepath.Join(cfg, "codex"))
	d.ok("init", "--name", "mac", "--repo", remote)
	list := d.ok("targets")

	if runtime.GOOS != "darwin" {
		if strings.Contains(list, "xcode-") {
			t.Fatalf("Xcode agents listed off macOS:\n%s", list)
		}
		_, err := d.run("targets", "enable", "xcode-claude")
		if err == nil || !strings.Contains(chinese(err), "只有 macOS 才有") {
			t.Fatalf("enabling xcode-claude off macOS: %v", err)
		}
		return
	}

	// detected and switched on at init, then skills arrive in both folders
	for _, n := range []string{"xcode-claude", "xcode-codex"} {
		if !strings.Contains(list, "✓ "+n) {
			t.Fatalf("%s not enabled at init:\n%s", n, list)
		}
	}
	d.ok("install", srcURL, "--skill", "pdf-tools")
	for _, dir := range []string{"ClaudeAgentConfig", "codex"} {
		if !strings.Contains(readSkill(t, d.path(cfg, dir, "skills", "pdf-tools")), "pdf-tools") {
			t.Fatalf("pdf-tools not deployed to Xcode %s", dir)
		}
	}
}
