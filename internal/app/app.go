// Package app implements the lss commands.
package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/gitx"
	"github.com/letswritetw/lets-skill-sync/internal/hub"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
	"github.com/letswritetw/lets-skill-sync/internal/skill"
)

// Version is set at build time with -ldflags "-X .../app.Version=...".
var Version = "dev"

// App carries the output streams; commands are methods on it.
type App struct {
	Out io.Writer
	Err io.Writer
}

func (a *App) printf(format string, args ...any) { fmt.Fprintf(a.Out, format, args...) }

// ErrUsage marks an argument error.
var ErrUsage = errors.New("usage")

// Run dispatches a command line (without the program name).
func (a *App) Run(args []string) error {
	if len(args) == 0 {
		a.usage()
		return nil
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "init":
		return a.cmdInit(rest)
	case "install", "add", "i":
		return a.cmdInstall(rest)
	case "update", "up":
		return a.cmdUpdate(rest)
	case "remove", "rm", "uninstall":
		return a.cmdRemove(rest)
	case "list", "ls":
		return a.cmdList(rest)
	case "sync":
		return a.cmdSync(rest)
	case "push":
		return a.cmdPush(rest)
	case "pull":
		return a.cmdPull(rest)
	case "status", "st":
		return a.cmdStatus(rest)
	case "targets", "target":
		return a.cmdTargets(rest)
	case "devices", "device":
		return a.cmdDevices(rest)
	case "exclude", "include":
		return a.cmdExclude(cmd, rest)
	case "pin", "unpin":
		return a.cmdPin(cmd, rest)
	case "new":
		return a.cmdNew(rest)
	case "doctor":
		return a.cmdDoctor(rest)
	case "version", "--version", "-v":
		a.printf("lss %s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
		return nil
	case "help", "--help", "-h":
		a.usage()
		return nil
	}
	return fmt.Errorf("%w: unknown command %q (run `lss help`)", ErrUsage, cmd)
}

func (a *App) usage() {
	a.printf(`lss — install skills once, sync them to every AI agent on every device via GitHub.

Setup
  lss init [--repo <github-url>] [--name <device>]   create or clone your skills hub
  lss doctor                                           check git, hub, targets and portability

Skills
  lss install <source> [--skill a,b | --all]           owner/repo, owner/repo/path, GitHub URL, git URL, ./folder
  lss new <name>                                       start a new skill in the hub
  lss update [name...] [--check]                       refresh skills from their sources
  lss remove <name...>                                 delete skills from the hub
  lss list                                             show skills and where they came from
  lss pin|unpin <name>                                 freeze a skill at its current commit

Agents on this device
  lss targets                                          list agents and whether they receive skills
  lss targets enable|disable <name...>
  lss targets path <name> <folder>                     override an agent's skills folder here
  lss targets mode <auto|link|copy> [name]
  lss exclude|include <skill...>                       keep a skill off this device
  lss sync [--dry-run] [--force]                       deploy hub skills into the agents' folders

Devices (GitHub)
  lss push [-m msg]                                    commit and push the hub
  lss pull                                             pull the hub and sync
  lss status                                           hub vs GitHub, and what sync would change
  lss devices                                          list registered devices

Environment: LSS_HOME (default ~/.lss)
`)
}

// ---- shared helpers ----

// localState is ~/.lss/device.json: which device file in the hub is this one.
type localState struct {
	DeviceID string `json:"device_id"`
	LastSync string `json:"last_sync,omitempty"`
}

func statePath() (string, error) {
	h, err := paths.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "device.json"), nil
}

func loadState() (*localState, error) {
	p, err := statePath()
	if err != nil {
		return nil, err
	}
	s := &localState{}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	return s, json.Unmarshal(b, s)
}

func saveState(s *localState) error {
	p, err := statePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

func newDeviceID(name string) string {
	b := make([]byte, 3)
	rand.Read(b)
	base := skill.NormalizeName(name)
	if base == "" {
		base = "device"
	}
	if len(base) > 40 {
		base = strings.TrimRight(base[:40], "-")
	}
	return base + "-" + hex.EncodeToString(b)
}

// ctx is the opened hub plus this device's settings.
type ctx struct {
	hub    hub.Hub
	man    *hub.Manifest
	dev    *hub.Device
	state  *localState
	hasDev bool
}

func open() (*ctx, error) {
	dir, err := paths.HubDir()
	if err != nil {
		return nil, err
	}
	h := hub.Hub{Dir: dir}
	if !h.Exists() {
		return nil, errors.New("no hub found; run `lss init` (or `lss init --repo <github-url>` on a second device)")
	}
	m, err := h.LoadManifest()
	if err != nil {
		return nil, err
	}
	st, err := loadState()
	if err != nil {
		return nil, err
	}
	c := &ctx{hub: h, man: m, state: st}
	if st.DeviceID != "" {
		d, ok, err := h.LoadDevice(st.DeviceID)
		if err != nil {
			return nil, err
		}
		c.dev, c.hasDev = d, ok
	}
	if !c.hasDev {
		return nil, errors.New("this device is not registered in the hub; run `lss init`")
	}
	return c, nil
}

// commit stages everything in the hub and commits if anything changed.
func (c *ctx) commit(msg string) error {
	if !gitx.IsRepo(c.hub.Dir) {
		return nil
	}
	if _, err := gitx.Run(c.hub.Dir, "add", "-A"); err != nil {
		return err
	}
	dirty, err := gitx.Dirty(c.hub.Dir)
	if err != nil || !dirty {
		return err
	}
	if err := gitx.EnsureIdentity(c.hub.Dir, c.dev.Name); err != nil {
		return err
	}
	_, err = gitx.Run(c.hub.Dir, "commit", "-q", "-m", msg+"\n\nlss-device: "+c.dev.ID)
	return err
}

// parse parses flags that may appear before, between or after positional
// arguments, returning the positionals.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUsage, err)
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		if args[0] == "--" {
			return append(pos, args[1:]...), nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func shortCommit(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}
