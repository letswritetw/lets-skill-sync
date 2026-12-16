// Package target lists the AI agents lss can deploy skills to.
package target

import (
	"os"
	"runtime"
	"sort"

	"github.com/letswritetw/lets-skill-sync/internal/paths"
)

// Target is one agent's global skills folder.
// Paths are portable ("~/..."), expanded per device.
type Target struct {
	Name    string
	Label   string
	Skills  string // global skills folder
	Detect  string // the agent counts as installed when this exists
	Project string // skills folder relative to a project root
	// OS-specific overrides of Skills, keyed by GOOS.
	SkillsByOS map[string]string
	// OS, when set, is the only GOOS the agent exists on (Xcode: darwin).
	// Project skills are not limited: they live in the repo.
	OS string
}

// On reports whether the agent can exist on goos.
func (t Target) On(goos string) bool { return t.OS == "" || t.OS == goos }

// SkillsPath returns the portable skills path for goos.
func (t Target) SkillsPath(goos string) string {
	if p, ok := t.SkillsByOS[goos]; ok {
		return p
	}
	return t.Skills
}

// Builtin targets. Paths follow the agents' documented global skill
// and project folders (cross-checked against runkids/skillshare
// internal/config/targets.yaml).
var Builtin = []Target{
	{Name: "claude", Label: "Claude Code", Skills: "~/.claude/skills", Detect: "~/.claude", Project: ".claude/skills"},
	{Name: "codex", Label: "OpenAI Codex CLI", Skills: "~/.agents/skills", Detect: "~/.codex", Project: ".agents/skills"},
	{Name: "agents", Label: "Universal ~/.agents (Codex, Amp, others)", Skills: "~/.agents/skills", Detect: "~/.agents", Project: ".agents/skills"},
	{Name: "gemini", Label: "Gemini CLI", Skills: "~/.gemini/skills", Detect: "~/.gemini", Project: ".gemini/skills"},
	{Name: "copilot", Label: "GitHub Copilot CLI", Skills: "~/.copilot/skills", Detect: "~/.copilot", Project: ".github/skills"},
	{Name: "cursor", Label: "Cursor", Skills: "~/.cursor/skills", Detect: "~/.cursor", Project: ".agents/skills"},
	{Name: "opencode", Label: "OpenCode", Skills: "~/.config/opencode/skills", Detect: "~/.config/opencode", Project: ".opencode/skills"},
	{Name: "windsurf", Label: "Windsurf", Skills: "~/.codeium/windsurf/skills", Detect: "~/.codeium/windsurf", Project: ".windsurf/skills"},
	// Xcode 26.3+ agents keep their own config apart from the CLIs'.
	{Name: "xcode-claude", Label: "Xcode Claude Agent", Skills: "~/Library/Developer/Xcode/CodingAssistant/ClaudeAgentConfig/skills",
		Detect: "~/Library/Developer/Xcode/CodingAssistant/ClaudeAgentConfig", Project: ".claude/skills", OS: "darwin"},
	{Name: "xcode-codex", Label: "Xcode Codex", Skills: "~/Library/Developer/Xcode/CodingAssistant/codex/skills",
		Detect: "~/Library/Developer/Xcode/CodingAssistant/codex", Project: ".codex/skills", OS: "darwin"},
}

// Get returns the builtin target with the given name.
func Get(name string) (Target, bool) {
	for _, t := range Builtin {
		if t.Name == name {
			return t, true
		}
	}
	return Target{}, false
}

// Names returns the builtin target names, sorted.
func Names() []string {
	out := make([]string, 0, len(Builtin))
	for _, t := range Builtin {
		out = append(out, t.Name)
	}
	sort.Strings(out)
	return out
}

// Detected reports whether the agent appears to be installed on this device.
func (t Target) Detected() bool {
	if !t.On(runtime.GOOS) {
		return false
	}
	p, err := paths.Expand(t.Detect)
	if err != nil || p == "" {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}
