// Package paths resolves lss directories and expands portable paths.
//
// Paths stored in the hub (the shared GitHub repo) are always written in a
// portable form: forward slashes and a leading "~/" for the home directory.
// They are converted to native paths only on the device that uses them, so
// the same hub works on macOS, Linux and Windows.
package paths

import (
	"os"
	"path/filepath"
	"strings"
)

// Home returns the lss home directory.
// LSS_HOME overrides it; otherwise it is ~/.lss on every OS.
func Home() (string, error) {
	if h := os.Getenv("LSS_HOME"); h != "" {
		return filepath.Abs(h)
	}
	uh, err := UserHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(uh, ".lss"), nil
}

// UserHome returns the user's home directory. LSS_USER_HOME overrides it
// (used by tests so they never touch the real ~/.claude etc.).
func UserHome() (string, error) {
	if h := os.Getenv("LSS_USER_HOME"); h != "" {
		return filepath.Abs(h)
	}
	return os.UserHomeDir()
}

// HubDir is the local clone of the sync repository.
func HubDir() (string, error) {
	h, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "hub"), nil
}

// Expand converts a portable path ("~/.claude/skills", "%APPDATA%/x",
// "$XDG_CONFIG_HOME/x") into a native absolute path.
func Expand(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		uh, err := UserHome()
		if err != nil {
			return "", err
		}
		p = uh + p[1:]
	}
	p = os.Expand(windowsVarsToShell(p), os.Getenv)
	return filepath.Clean(filepath.FromSlash(p)), nil
}

// windowsVarsToShell rewrites %VAR% into ${VAR} so os.Expand handles both
// styles on every OS.
func windowsVarsToShell(p string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(p, '%')
		if i < 0 {
			b.WriteString(p)
			return b.String()
		}
		j := strings.IndexByte(p[i+1:], '%')
		if j <= 0 {
			b.WriteString(p)
			return b.String()
		}
		b.WriteString(p[:i])
		b.WriteString("${" + p[i+1:i+1+j] + "}")
		p = p[i+2+j:]
	}
}

// Portable converts a native path into the portable form stored in the hub.
// Paths under the user's home become "~/...".
func Portable(native string) string {
	uh, err := UserHome()
	if err == nil {
		if rel, err := filepath.Rel(uh, native); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if rel == "." {
				return "~"
			}
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(native)
}
