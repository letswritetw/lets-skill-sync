package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/audit"
	"github.com/letswritetw/lets-skill-sync/internal/deploy"
)

// The command line speaks English; the interface reads these structured
// results instead of parsing that text, so it can explain in Chinese.

// zhError carries a Traditional Chinese explanation next to the English
// error the command line prints.
type zhError struct {
	err error
	zh  string
}

func (e *zhError) Error() string { return e.err.Error() }
func (e *zhError) Unwrap() error { return e.err }

// zh attaches a Chinese explanation to err (nil stays nil).
func zh(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	return &zhError{err: err, zh: fmt.Sprintf(format, args...)}
}

// chinese explains err in Chinese, or returns "" when it has no explanation.
func chinese(err error) string {
	var z *zhError
	if errors.As(err, &z) {
		return z.zh
	}
	var lf *deploy.LinkedFolderError
	if errors.As(err, &lf) {
		return fmt.Sprintf("%s 是連到 %s 的連結，多半是其他工具（例如 skillshare 的 symlink 模式）建立的，lss 不會寫進去。請把那個工具改成逐一連結（skillshare：skillshare target <名稱> --mode merge），或到 Agents 頁把資料夾改成別的位置。", lf.Dir, lf.Target)
	}
	if errors.Is(err, ErrUsage) {
		return "指令的寫法不對，詳細原因在下面的原文。"
	}
	return ""
}

// choice is one skill offered when a source holds several.
type choice struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// choiceError asks the caller to pick from several skills.
type choiceError struct {
	zhError
	choices []choice
}

func (e *choiceError) Unwrap() error { return &e.zhError }

// deployed is what one sync did for one agents folder.
type deployed struct {
	Agents  []string `json:"agents"`
	Dir     string   `json:"dir"`
	Skills  []string `json:"skills"`            // every skill that belongs there
	Changed []string `json:"changed,omitempty"` // placed, updated or removed now
	Skipped []skip   `json:"skipped,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type skip struct {
	Skill string `json:"skill"`
	Why   string `json:"why"`
}

// report collects what a command did, for the interface.
type report struct {
	Installed  []string `json:"installed,omitempty"`
	Updated    []string `json:"updated,omitempty"`
	Removed    []string `json:"removed,omitempty"`
	Reattached []string `json:"reattached,omitempty"`
	// Remote says what lss remote did: moved, renamed, conflict or replaced
	Remote string    `json:"remote,omitempty"`
	Backup string    `json:"backup,omitempty"` // where a replaced hub was kept
	Failed []failure `json:"failed,omitempty"` // skills an install or update left out, and why
	// Conflicts are the skills only the user can choose a version of
	Conflicts []conflict  `json:"conflicts,omitempty"`
	Synced    bool        `json:"synced"` // a sync ran (it may have had nothing to do)
	NoAgents  bool        `json:"no_agents,omitempty"`
	Deployed  []deployed  `json:"deployed,omitempty"`
	Latest    *latestInfo `json:"latest,omitempty"`    // self-update: newest release
	Installer bool        `json:"installer,omitempty"` // self-update opened the macOS installer
}

// failure is one skill a command could not handle.
type failure struct {
	Skill string `json:"skill"`
	Why   string `json:"why"`          // English, as the command line says it
	Zh    string `json:"zh,omitempty"` // the Chinese explanation, when there is one
	// Risky lists the high-risk lines when the audit is what stopped it: the
	// user may still install it after reading them.
	Risky []audit.Finding `json:"risky,omitempty"`
}

func failureOf(name string, err error) failure {
	f := failure{Skill: name, Why: firstLine(err.Error()), Zh: chinese(err)}
	var re *riskError
	if errors.As(err, &re) {
		f.Risky = re.findings
	}
	return f
}

func (a *App) note(fn func(r *report)) {
	if a.report != nil {
		fn(a.report)
	}
}

func skipWhy(detail string) string {
	if strings.Contains(detail, "unmanaged") {
		return "資料夾裡已經有同名的 skill，而且不是 lss 放的（可能是你自己或其他工具放的），所以沒有覆蓋。"
	}
	return detail
}

// osName is how people call a GOOS.
func osName(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	}
	return goos
}
