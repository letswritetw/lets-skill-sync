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
	"time"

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
	// project is set by -p/--project: work on the current repo's
	// .lss/ folder and its project-level agent folders instead of the hub.
	project bool
	// report, when set (by the interface), collects structured results.
	report *report
	// progress, when set (by the interface), hears which step a long
	// command is on: fetch, scan, hub, deploy.
	progress func(step string)
	// keep says which side of a conflict the user picked, by skill: "mine"
	// (this device) or "theirs" (GitHub). Set by push and pull.
	keep map[string]string
}

// step tells the interface what the command is doing now.
func (a *App) step(s string) {
	if a.progress != nil {
		a.progress(s)
	}
}

func (a *App) printf(format string, args ...any) { fmt.Fprintf(a.Out, format, args...) }

// ErrUsage marks an argument error.
var ErrUsage = errors.New("usage")

// Run dispatches a command line (without the program name).
func (a *App) Run(args []string) error {
	if len(args) == 0 {
		// No arguments (or a double-click on Windows): open the interface.
		if ownConsole() {
			// a double-click: run without the console window
			return a.cmdUI([]string{"--background"})
		}
		a.printf("Opening the lss interface in your browser. Run `lss help` for the command-line commands.\n")
		return a.cmdUI(nil)
	}
	var kept []string
	for _, x := range args {
		if x == "-p" || x == "--project" {
			a.project = true
			continue
		}
		kept = append(kept, x)
	}
	if len(kept) == 0 {
		a.usage()
		return nil
	}
	cmd, rest := kept[0], kept[1:]
	if runtime.GOOS == "windows" {
		cleanOldSelf()
	}
	if a.project && !projectOK[cmd] {
		return fmt.Errorf("%w: `lss %s` does not work with -p", ErrUsage, cmd)
	}
	// `update --check` only reads the hub and can take minutes on slow
	// networks, so it must not hold up installs or background pulls.
	if !readOnly[cmd] && !((cmd == "update" || cmd == "up") && contains(rest, "--check")) {
		unlock, err := lock(func() { fmt.Fprintln(a.Err, "Waiting for another lss command (maybe a background pull) to finish...") })
		if err != nil {
			return err
		}
		defer unlock()
	}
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
	case "import":
		return a.cmdImport(rest)
	case "reattach":
		return a.cmdReattach(rest)
	case "remote":
		return a.cmdRemote(rest)
	case "audit":
		return a.cmdAudit(rest)
	case "config":
		return a.cmdConfig(rest)
	case "schedule":
		return a.cmdSchedule(rest)
	case "ui":
		return a.cmdUI(rest)
	case "self-update":
		return a.cmdSelfUpdate(rest)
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
	a.printf(`lss (Let's Skills Sync) — install skills once, sync them to every AI agent on every device via GitHub.

Setup
  lss init [--repo <github-url>] [--name <device>]   create or clone your skills hub
  lss remote [<github-url>] [--replace]              show or change the repo the hub syncs through
  lss doctor                                           check git, hub, targets and portability

Skills
  lss install <source> [--skill a,b | --all]           owner/repo, owner/repo/path, GitHub URL, git URL, ./folder, file.zip
  lss new <name>                                       start a new skill in the hub
  lss update [name...] [--check]                       refresh skills from their sources (--check: only look)
  lss remove <name...>                                 delete skills from the hub
  lss list                                             show skills and where they came from
  lss pin|unpin <name>                                 freeze a skill at its current commit
  lss import [--dry-run]                               adopt skills already in your agents' folders
  lss reattach [source]                                find where skills of unknown source came from
  lss audit [name...]                                  scan skills for risky commands and hidden text

Agents on this device
  lss targets                                          list agents and whether they receive skills
  lss targets enable|disable <name...>
  lss targets path <name> <folder>                     override an agent's skills folder here
  lss targets mode <auto|link|copy> [name]
  lss exclude|include <skill...>                       keep a skill off this device
  lss sync [--dry-run] [--force]                       deploy hub skills into the agents' folders

Devices (GitHub)
  lss push [-m msg]                                    commit and push the hub
           [--keep-mine a,b] [--keep-theirs c]         settle a conflict: this device's or GitHub's version
  lss pull                                             pull the hub and sync
  lss status                                           hub vs GitHub, and what sync would change
  lss devices                                          list registered devices
  lss config [auto-push on|off]                        push automatically after every change
  lss config auto-update daily|weekly|12h|off          let this device update skills from GitHub on its pulls
  lss schedule on [--every 30m] | off | status         pull and sync in the background

Project skills (travel with a code repo; add -p to most commands)
  lss init -p [--target claude,codex]                  create .lss/ in the current repo
  lss install -p <source>, lss sync -p, lss list -p ...

This program
  lss self-update [--check]                            download and install the newest lss release
  lss version

Interface
  lss  or  lss ui [--background]                      open the web interface in your browser

Environment: LSS_HOME (default ~/.lss)
`)
}

// ---- shared helpers ----

// localState is ~/.lss/device.json: which device file in the hub is this one.
type localState struct {
	DeviceID string `json:"device_id"`
	LastSync string `json:"last_sync,omitempty"`
	// Updates caches the last `lss update --check` (or automatic update) so
	// the interface can mark skills that have a newer version upstream.
	Updates *updateCache `json:"updates,omitempty"`
}

type updateCache struct {
	CheckedAt string                   `json:"checked_at"`
	Skills    map[string]pendingUpdate `json:"skills,omitempty"`
}

// pendingUpdate is one skill whose source has changed since From was installed.
type pendingUpdate struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// patchState re-reads device.json, applies fn and writes it back, so a long
// update check does not overwrite what a sync saved in the meantime.
func patchState(fn func(*localState)) error {
	s, err := loadState()
	if err != nil {
		return err
	}
	fn(s)
	return saveState(s)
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
	hub     hub.Hub
	man     *hub.Manifest
	dev     *hub.Device
	state   *localState
	hasDev  bool
	project string // project root in project mode
}

func (a *App) open() (*ctx, error) {
	if a.project {
		return openProject()
	}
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
// In project mode it does nothing: the project's own git history belongs
// to the user.
func (c *ctx) commit(msg string) error {
	if c.project != "" || !gitx.IsRepo(c.hub.Dir) {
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

// save commits a change and, when this device has auto-push on, pushes it.
// A failed auto-push only warns: the change is safe in the local hub.
func (a *App) save(c *ctx, msg string) error {
	if err := c.commit(msg); err != nil {
		return err
	}
	if c.project != "" || !c.dev.AutoPush || !gitx.HasRemote(c.hub.Dir) {
		return nil
	}
	if err := a.pushHub(c, false); err != nil {
		a.printf("warning: auto-push failed, run `lss push` later: %s\n", firstLine(err.Error()))
	}
	return nil
}

// readOnly commands do not take the lock.
var readOnly = map[string]bool{
	"list": true, "ls": true, "status": true, "st": true, "devices": true, "device": true,
	"doctor": true, "audit": true, "version": true, "--version": true, "-v": true,
	"help": true, "--help": true, "-h": true, "ui": true,
	"self-update": true, // replaces the program, never touches the hub
}

// lockWait is how long a command waits for another lss process to finish.
var lockWait = 60 * time.Second

// lock makes sure two lss processes (say, a scheduled pull and an install)
// never change the hub at the same time. A command that finds the lock taken
// waits for it (calling waiting once), so turning on background sync and
// running a command right away does not fail. A lock older than 10 minutes is
// treated as left over from a crash.
func lock(waiting func()) (func(), error) {
	h, err := paths.Home()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(h, 0o755); err != nil {
		return nil, err
	}
	p := filepath.Join(h, "lss.lock")
	deadline := time.Now().Add(lockWait)
	for told := false; ; {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			return func() { os.Remove(p) }, nil
		}
		if fi, serr := os.Stat(p); serr == nil && time.Since(fi.ModTime()) > 10*time.Minute {
			os.Remove(p)
			continue
		}
		if time.Now().After(deadline) {
			return nil, zh(fmt.Errorf("another lss command is still running (lock file %s); try again shortly", p), "另一個 lss 指令（可能是背景拉取）還在執行，等了一分鐘還沒結束。請稍後再試。")
		}
		if !told && waiting != nil {
			waiting()
			told = true
		}
		time.Sleep(200 * time.Millisecond)
	}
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
