package app

import (
	"fmt"
	"github.com/letswritetw/lets-skill-sync/internal/deploy"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/gitx"
	"github.com/letswritetw/lets-skill-sync/internal/hub"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
	"github.com/letswritetw/lets-skill-sync/internal/skill"
	"github.com/letswritetw/lets-skill-sync/internal/target"
)

func (a *App) cmdTargets(args []string) error {
	c, err := a.open()
	if err != nil {
		return err
	}
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	if c.project != "" {
		return a.projectTargets(c, sub, args)
	}
	get := func(name string) (*hub.DeviceTarget, error) {
		t, ok := target.Get(name)
		if !ok {
			return nil, fmt.Errorf("unknown target %q (known: %s)", name, strings.Join(target.Names(), ", "))
		}
		if !t.On(runtime.GOOS) {
			return nil, zh(fmt.Errorf("%s only exists on %s", t.Label, t.OS), "%s 只有 %s 才有，這台電腦用不到。", t.Label, osName(t.OS))
		}
		dt := c.dev.Targets[name]
		if dt == nil {
			dt = &hub.DeviceTarget{}
			c.dev.Targets[name] = dt
		}
		return dt, nil
	}
	save := func(msg string) error {
		if err := c.hub.SaveDevice(c.dev); err != nil {
			return err
		}
		if err := a.save(c, msg+" on "+c.dev.Name); err != nil {
			return err
		}
		return a.syncDevice(c, syncOpts{quiet: true})
	}

	switch sub {
	case "list", "ls":
		a.printf("Device %s (%s), default mode %s\n\n", c.dev.Name, c.dev.OS, orDefault(c.dev.Mode, "auto"))
		for _, t := range target.Builtin {
			if !t.On(runtime.GOOS) {
				continue
			}
			dt := c.dev.Targets[t.Name]
			on := dt != nil && dt.Enabled
			p := t.SkillsPath(runtime.GOOS)
			if dt != nil && dt.Path != "" {
				p = dt.Path + " (custom)"
			}
			mark, det := "  ", ""
			if on {
				mark = "✓ "
			}
			if !t.Detected() {
				det = "  [not detected]"
			}
			mode := ""
			if dt != nil && dt.Mode != "" {
				mode = "  mode:" + dt.Mode
			}
			a.printf("%s%-12s %-40s %s%s%s\n", mark, t.Name, t.Label, p, mode, det)
		}
		return nil
	case "enable", "disable":
		if len(args) == 0 {
			return fmt.Errorf("%w: lss targets %s <name...>", ErrUsage, sub)
		}
		for _, n := range args {
			dt, err := get(n)
			if err != nil {
				return err
			}
			dt.Enabled = sub == "enable"
		}
		if sub == "disable" {
			a.printf("Note: skills already placed in disabled agents are left as they are.\n")
		}
		return save(fmt.Sprintf("lss: %s %s", sub, strings.Join(args, ", ")))
	case "path":
		if len(args) != 2 {
			return fmt.Errorf("%w: lss targets path <name> <folder|default>", ErrUsage)
		}
		dt, err := get(args[0])
		if err != nil {
			return err
		}
		if args[1] == "default" {
			dt.Path = ""
		} else {
			abs, err := paths.Expand(args[1])
			if err != nil {
				return err
			}
			if abs, err = filepath.Abs(abs); err != nil {
				return err
			}
			dt.Path = paths.Portable(abs)
		}
		dt.Enabled = true
		return save("lss: set " + args[0] + " path")
	case "mode":
		if len(args) < 1 || len(args) > 2 {
			return fmt.Errorf("%w: lss targets mode <auto|link|copy> [target]", ErrUsage)
		}
		if args[0] == "default" && len(args) == 2 {
			dt, err := get(args[1])
			if err != nil {
				return err
			}
			dt.Mode = ""
			return save("lss: mode default " + args[1])
		}
		if err := checkMode(args[0]); err != nil {
			return err
		}
		if len(args) == 2 {
			dt, err := get(args[1])
			if err != nil {
				return err
			}
			dt.Mode = args[0]
		} else {
			c.dev.Mode = args[0]
		}
		return save("lss: mode " + strings.Join(args, " "))
	}
	return fmt.Errorf("%w: lss targets [list|enable|disable|path|mode]", ErrUsage)
}

func (a *App) cmdDoctor(args []string) error {
	problems := 0
	ok := func(f string, v ...any) { a.printf("  ok    "+f+"\n", v...) }
	bad := func(f string, v ...any) { problems++; a.printf("  FAIL  "+f+"\n", v...) }
	warn := func(f string, v ...any) { a.printf("  warn  "+f+"\n", v...) }

	a.printf("lss %s on %s/%s\n", Version, runtime.GOOS, runtime.GOARCH)
	if err := gitx.Available(); err != nil {
		bad("%v", err)
	} else {
		v, _ := gitx.Run("", "--version")
		ok("%s", v)
	}
	c, err := a.open()
	if err != nil {
		bad("%v", err)
		return fmt.Errorf("%d problem(s)", problems)
	}
	ok("hub %s", c.hub.Dir)
	if gitx.HasRemote(c.hub.Dir) {
		url, _ := gitx.Run(c.hub.Dir, "remote", "get-url", "origin")
		if _, err := gitx.Run(c.hub.Dir, "ls-remote", "--heads", "origin"); err != nil {
			bad("cannot reach %s: %s", url, firstLine(err.Error()))
		} else {
			ok("remote %s reachable", url)
		}
	} else {
		warn("no GitHub remote: devices cannot sync (lss init --repo <url>)")
	}
	if lost := orphans(c); len(lost) > 0 {
		warn("%d skill(s) of unknown source: %s (run lss reattach)", len(lost), strings.Join(lost, ", "))
	}
	if ac, _ := gitx.Run(c.hub.Dir, "config", "core.autocrlf"); ac != "false" {
		warn("core.autocrlf is %q in the hub; run lss init again to fix", ac)
	}

	// link capability
	tmp, err := os.MkdirTemp("", "lss-doctor-")
	if err == nil {
		src := filepath.Join(tmp, "src")
		os.Mkdir(src, 0o755)
		if err := os.Symlink(src, filepath.Join(tmp, "link")); err != nil {
			if runtime.GOOS == "windows" {
				warn("symlinks unavailable (normal without Developer Mode); lss uses junctions or copies instead")
			} else {
				warn("symlinks unavailable: %v; set `lss targets mode copy`", err)
			}
		} else {
			ok("symlinks work")
		}
		os.RemoveAll(tmp)
	}

	plans, err := plan(c)
	if err != nil {
		bad("%v", err)
	}
	for _, p := range plans {
		if err := deploy.CheckFolder(p.dir); err != nil {
			bad("%s: %v", strings.Join(p.names, "+"), err)
			continue
		}
		if err := os.MkdirAll(p.dir, 0o755); err != nil {
			bad("%s: cannot create %s: %v", strings.Join(p.names, "+"), p.dir, err)
			continue
		}
		f, err := os.CreateTemp(p.dir, ".lss-write-test-")
		if err != nil {
			bad("%s: %s is not writable: %v", strings.Join(p.names, "+"), p.dir, err)
			continue
		}
		f.Close()
		os.Remove(f.Name())
		ok("%s → %s writable", strings.Join(p.names, "+"), paths.Portable(p.dir))
	}

	names, _ := c.hub.SkillNames()
	for _, n := range names {
		if err := skill.ValidName(n); err != nil {
			bad("%v", err)
		}
		probs, err := skill.CheckPortable(c.hub.SkillPath(n))
		if err != nil {
			bad("%s: %v", n, err)
		}
		for _, p := range probs {
			warn("%s/%s %s", n, p.Path, p.Reason)
		}
		if c.man.Skills[n] == nil {
			warn("%s is in skills/ but has no sources/ entry (treated as local)", n)
		}
	}
	for n := range c.man.Skills {
		if _, err := os.Stat(c.hub.SkillPath(n)); err != nil {
			warn("%s has a sources/ entry but its folder is missing", n)
		}
	}
	ok("%d skill(s) checked", len(names))
	if problems > 0 {
		return fmt.Errorf("%d problem(s) found", problems)
	}
	a.printf("All good.\n")
	return nil
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}
