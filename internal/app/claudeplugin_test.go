package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/letswritetw/lets-skill-sync/internal/deploy"
)

func TestClaudePluginCarriesHubSkills(t *testing.T) {
	root, remote, src := setup(t)
	d := newDevice(t, root, "mac", ".claude")
	d.ok("init", "--repo", remote, "--name", "mac")
	d.ok("install", src, "--all")

	// No `claude` on PATH: the folder is written and manual steps printed.
	t.Setenv("LSS_CLAUDE", filepath.Join(root, "no-such-claude"))
	out := d.ok("claude-plugin", "--no-register")
	if !strings.Contains(out, "claude plugin install lss@lss-local") {
		t.Fatalf("no manual steps:\n%s", out)
	}
	plug := d.path(".lss", "claude-plugin")
	var m struct {
		Name    string
		Plugins []struct{ Name, Source string }
	}
	b, err := os.ReadFile(filepath.Join(plug, ".claude-plugin", "marketplace.json"))
	must(t, err)
	must(t, json.Unmarshal(b, &m))
	if m.Name != "lss-local" || len(m.Plugins) != 1 || m.Plugins[0].Source != "./plugins/lss" {
		t.Fatalf("marketplace.json: %s", b)
	}
	if !exists(filepath.Join(plug, "plugins", "lss", ".claude-plugin", "plugin.json")) {
		t.Fatal("plugin.json missing")
	}
	sk := filepath.Join(plug, "plugins", "lss", "skills")
	for _, s := range []string{"pdf-tools", "code-review"} {
		fi, err := os.Lstat(filepath.Join(sk, s))
		if err != nil || !fi.IsDir() {
			t.Fatalf("%s should be a real folder (copy): %v", s, err)
		}
		if !exists(filepath.Join(sk, s, deploy.Marker)) {
			t.Fatalf("%s has no lss marker", s)
		}
	}

	// sync keeps the plugin in step: excluded skills leave it.
	d.ok("exclude", "pdf-tools")
	d.ok("sync")
	if exists(filepath.Join(sk, "pdf-tools")) {
		t.Fatal("excluded skill still in the plugin")
	}
	if !exists(filepath.Join(sk, "code-review")) {
		t.Fatal("code-review dropped from the plugin")
	}

	d.ok("claude-plugin", "--remove")
	if exists(plug) {
		t.Fatal("plugin folder not removed")
	}
}

func TestSyncLeavesPluginAloneUntilCreated(t *testing.T) {
	root, remote, src := setup(t)
	d := newDevice(t, root, "mac", ".claude")
	d.ok("init", "--repo", remote, "--name", "mac")
	d.ok("install", src, "--all")
	d.ok("sync")
	if exists(d.path(".lss", "claude-plugin")) {
		t.Fatal("sync created the plugin without being asked")
	}
}
