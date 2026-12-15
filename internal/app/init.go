package app

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/gitx"
	"github.com/letswritetw/lets-skill-sync/internal/hub"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
	"github.com/letswritetw/lets-skill-sync/internal/target"
)

func (a *App) cmdInit(args []string) error {
	if a.project {
		return a.initProject(args)
	}
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	repo := fs.String("repo", "", "GitHub (or any git) URL of your skills hub repository")
	name := fs.String("name", "", "a friendly name for this device")
	mode := fs.String("mode", "auto", "how skills are placed: auto, link or copy")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if err := checkMode(*mode); err != nil {
		return err
	}
	if err := gitx.Available(); err != nil {
		return err
	}
	dir, err := paths.HubDir()
	if err != nil {
		return err
	}
	h := hub.Hub{Dir: dir}

	switch {
	case gitx.IsRepo(dir):
		a.printf("Hub already exists at %s\n", dir)
		if *repo != "" {
			if gitx.HasRemote(dir) {
				cur, _ := gitx.Run(dir, "remote", "get-url", "origin")
				if cur != *repo {
					return fmt.Errorf("hub already uses remote %s; change it with: git -C %q remote set-url origin %s", cur, dir, *repo)
				}
			} else if _, err := gitx.Run(dir, "remote", "add", "origin", *repo); err != nil {
				return err
			}
		}
	case *repo != "":
		a.printf("Cloning %s ...\n", *repo)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if _, err := gitx.Run("", "clone", "--quiet", *repo, dir); err != nil {
			return fmt.Errorf("%w\n\nIf this is a private repo, sign in first: `gh auth login && gh auth setup-git`, or use Git Credential Manager", err)
		}
	default:
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if _, err := gitx.Run(dir, "init", "--quiet"); err != nil {
			return err
		}
	}
	if err := gitx.ConfigureRepo(dir); err != nil {
		return err
	}
	if !gitx.HasCommits(dir) && gitx.HasRemote(dir) {
		// The clone checked nothing out (e.g. the remote's HEAD names a
		// branch that does not exist). Check out the remote's real branch so
		// this device builds on the existing history.
		if br := remoteBranch(dir); br != "" {
			if _, err := gitx.Run(dir, "checkout", "-q", "-B", br, "origin/"+br); err != nil {
				return err
			}
		}
	}
	if !gitx.HasCommits(dir) {
		// fresh or empty remote: make sure the first branch is "main"
		if _, err := gitx.Run(dir, "symbolic-ref", "HEAD", "refs/heads/main"); err != nil {
			return err
		}
	}
	if err := h.Scaffold(); err != nil {
		return err
	}

	// register this device
	st, err := loadState()
	if err != nil {
		return err
	}
	devName := *name
	if devName == "" {
		devName, _ = os.Hostname()
		devName = strings.TrimSuffix(devName, ".local")
	}
	if st.DeviceID == "" {
		st.DeviceID = newDeviceID(devName)
	}
	dev, ok, err := h.LoadDevice(st.DeviceID)
	if err != nil {
		return err
	}
	if !ok {
		dev = &hub.Device{ID: st.DeviceID, Name: devName, OS: runtime.GOOS, Arch: runtime.GOARCH, Mode: *mode, Targets: map[string]*hub.DeviceTarget{}}
		seen := map[string]bool{}
		for _, t := range target.Builtin {
			p := t.SkillsPath(runtime.GOOS)
			enabled := t.Detected() && !seen[p]
			if enabled {
				seen[p] = true
			}
			dev.Targets[t.Name] = &hub.DeviceTarget{Enabled: enabled}
		}
		a.printf("Registered this device as %q (%s)\n", dev.ID, dev.OS)
	} else {
		if *name != "" {
			dev.Name = *name
		}
		if *mode != "auto" {
			dev.Mode = *mode
		}
		dev.OS, dev.Arch = runtime.GOOS, runtime.GOARCH
		a.printf("Device %q already registered\n", dev.ID)
	}
	if err := h.SaveDevice(dev); err != nil {
		return err
	}
	if err := saveState(st); err != nil {
		return err
	}
	c := &ctx{hub: h, dev: dev, state: st, hasDev: true}
	if c.man, err = h.LoadManifest(); err != nil {
		return err
	}
	if err := c.commit("lss: register device " + dev.Name); err != nil {
		return err
	}

	var on []string
	for _, t := range target.Builtin {
		if dt := dev.Targets[t.Name]; dt != nil && dt.Enabled {
			on = append(on, t.Name)
		}
	}
	if len(on) == 0 {
		a.printf("No agents detected. Enable one with: lss targets enable claude\n")
	} else {
		a.printf("Agents receiving skills: %s\n", strings.Join(on, ", "))
	}

	if gitx.HasRemote(dir) {
		if err := a.pushHub(c, true); err != nil {
			return err
		}
	} else {
		a.printf("\nNext: create an empty private GitHub repo, then run\n  lss init --repo https://github.com/<you>/<repo>.git\n")
	}
	return a.syncDevice(c, syncOpts{})
}

// remoteBranch picks the branch to build on: main, then master, then the
// first one the remote has.
func remoteBranch(dir string) string {
	gitx.Run(dir, "fetch", "--quiet", "origin")
	out, err := gitx.Run(dir, "for-each-ref", "--format=%(refname:strip=3)", "refs/remotes/origin/")
	if err != nil || out == "" {
		return ""
	}
	var list []string
	for _, b := range strings.Split(out, "\n") {
		if b != "HEAD" && b != "" {
			list = append(list, b)
		}
	}
	for _, want := range []string{"main", "master"} {
		if contains(list, want) {
			return want
		}
	}
	if len(list) > 0 {
		return list[0]
	}
	return ""
}

func checkMode(m string) error {
	switch m {
	case "", "auto", "link", "copy":
		return nil
	}
	return fmt.Errorf("%w: mode must be auto, link or copy (got %q)", ErrUsage, m)
}
