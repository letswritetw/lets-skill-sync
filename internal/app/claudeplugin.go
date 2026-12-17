package app

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/deploy"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
)

// Claude Desktop lists plugins, not loose folders in ~/.claude/skills, on
// its plugins page. To show hub skills there, lss keeps a local plugin
// marketplace under ~/.lss/claude-plugin holding one plugin, "lss", whose
// skills/ folder carries a copy of the hub skills, and registers it with
// `claude plugin marketplace add` and `claude plugin install`.
const (
	pluginMarket = "lss-local"
	pluginName   = "lss"
)

// pluginRoot is the marketplace folder.
func pluginRoot() (string, error) {
	h, err := paths.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "claude-plugin"), nil
}

// pluginSkillsFor lists the hub skills that the Claude plugin carries on
// this device: the same rules as the "claude" agent folder (device
// excludes, per-skill agent limits), whether or not that agent is enabled.
func pluginSkillsFor(c *ctx) ([]string, error) {
	all, err := c.hub.SkillNames()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range all {
		if contains(c.dev.Exclude, s) {
			continue
		}
		if info := c.man.Skills[s]; info != nil && len(info.Targets) > 0 && !contains(info.Targets, "claude") {
			continue
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return out, nil
}

// writePlugin creates or refreshes the marketplace at root with the given
// skills. Skills are copies (not links): Claude may copy a plugin into its
// own cache or a sandbox, where a link back into the hub would break.
func writePlugin(hubSkills, root string, skills []string) ([]deploy.Action, error) {
	plug := filepath.Join(root, "plugins", pluginName)
	files := map[string]any{
		filepath.Join(root, ".claude-plugin", "marketplace.json"): map[string]any{
			"name":        pluginMarket,
			"description": "Skills synced by Let's Skills Sync (lss)",
			"owner":       map[string]any{"name": "lss"},
			"plugins": []any{map[string]any{
				"name":        pluginName,
				"source":      "./plugins/" + pluginName,
				"description": "Your skills from the lss hub",
			}},
		},
		// No "version": the plugin loads in place from this folder, and a
		// fixed version could keep a cached copy from refreshing.
		filepath.Join(plug, ".claude-plugin", "plugin.json"): map[string]any{
			"name":        pluginName,
			"description": "Your skills from the lss hub, kept in step by `lss sync`",
			"author":      map[string]any{"name": "Let's Skills Sync (lss)"},
		},
	}
	for p, v := range files {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
			return nil, err
		}
	}
	return deploy.Sync(hubSkills, filepath.Join(plug, "skills"), skills, deploy.Options{Mode: "copy"})
}

// refreshPlugin updates the plugin's skills after a sync, but only once the
// user has created the plugin with `lss claude-plugin`.
func (a *App) refreshPlugin(c *ctx) {
	if c.project != "" {
		return
	}
	root, err := pluginRoot()
	if err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(root, ".claude-plugin", "marketplace.json")); err != nil {
		return
	}
	skills, err := pluginSkillsFor(c)
	if err != nil {
		a.printf("Claude plugin: %v\n", err)
		return
	}
	acts, err := writePlugin(c.hub.SkillsPath(), root, skills)
	if err != nil {
		a.printf("Claude plugin: %v\n", err)
		return
	}
	n := 0
	for _, ac := range acts {
		if ac.Kind != "unchanged" {
			n++
		}
	}
	if n > 0 {
		a.printf("claude plugin → %s  [%d skills], %d change(s); restart Claude to load them\n", paths.Portable(root), len(skills), n)
	}
}

// claudeCLI finds the `claude` command. LSS_CLAUDE overrides it (tests).
var claudeCLI = func() (string, error) {
	if p := os.Getenv("LSS_CLAUDE"); p != "" {
		return p, nil
	}
	if p, err := exec.LookPath("claude"); err == nil {
		return p, nil
	}
	// The native installer puts claude in ~/.local/bin, which a fresh
	// install may not have on PATH yet (Windows: until a new terminal).
	if uh, err := paths.UserHome(); err == nil {
		for _, n := range []string{"claude.exe", "claude"} {
			p := filepath.Join(uh, ".local", "bin", n)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p, nil
			}
		}
	}
	return "", exec.ErrNotFound
}

func (a *App) cmdClaudePlugin(args []string) error {
	fs := flag.NewFlagSet("claude-plugin", flag.ContinueOnError)
	noReg := fs.Bool("no-register", false, "only write the plugin folder; do not run `claude plugin`")
	remove := fs.Bool("remove", false, "uninstall the plugin and delete its folder")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	root, err := pluginRoot()
	if err != nil {
		return err
	}
	if *remove {
		if cli, err := claudeCLI(); err == nil {
			a.runClaude(cli, "plugin", "marketplace", "remove", pluginMarket)
		}
		if err := os.RemoveAll(root); err != nil {
			return err
		}
		a.printf("Removed the lss Claude plugin (%s).\n", paths.Portable(root))
		return nil
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	skills, err := pluginSkillsFor(c)
	if err != nil {
		return err
	}
	if _, err := writePlugin(c.hub.SkillsPath(), root, skills); err != nil {
		return err
	}
	a.printf("Wrote the lss Claude plugin with %d skill(s) to %s\n", len(skills), paths.Portable(root))
	manual := fmt.Sprintf("  claude plugin marketplace add \"%s\"\n  claude plugin install %s@%s\n", root, pluginName, pluginMarket)
	if *noReg {
		a.printf("To register it:\n%s", manual)
		return nil
	}
	cli, err := claudeCLI()
	if err != nil {
		a.printf("The `claude` command (Claude Code) was not found, so the plugin is not registered yet.\nInstall Claude Code, then run:\n%s", manual)
		return nil
	}
	// Adding an already-known marketplace fails harmlessly; install is
	// idempotent. Either way the folder is read in place on next start.
	a.runClaude(cli, "plugin", "marketplace", "add", root)
	if out, err := a.runClaude(cli, "plugin", "install", pluginName+"@"+pluginMarket); err != nil && !strings.Contains(strings.ToLower(out), "already") {
		return zh(fmt.Errorf("claude plugin install failed: %v: %s", err, strings.TrimSpace(out)),
			"Claude Code 安裝外掛失敗，原因在下面的原文。外掛資料夾已經寫好，可以手動執行：\n%s", manual)
	}
	a.printf("Registered. Restart Claude Desktop; the skills show up under the plugin \"%s\" and are called /%s:<skill>.\n`lss sync` keeps the plugin up to date from now on.\n", pluginName, pluginName)
	return nil
}

func (a *App) runClaude(cli string, args ...string) (string, error) {
	out, err := exec.Command(cli, args...).CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		a.printf("  claude %s: %s\n", strings.Join(args, " "), s)
	}
	return string(out), err
}
