package app

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/letswritetw/lets-skill-sync/internal/audit"
	"github.com/letswritetw/lets-skill-sync/internal/deploy"
	"github.com/letswritetw/lets-skill-sync/internal/fsutil"
	"github.com/letswritetw/lets-skill-sync/internal/hub"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
	"github.com/letswritetw/lets-skill-sync/internal/schedule"
	"github.com/letswritetw/lets-skill-sync/internal/skill"
)

// ---- audit ----

// checkSkill audits dir and prints findings. It returns an error when a
// high-severity finding exists and allowRisky is false. For an update,
// installed is the version already in the hub: what it has too is not held
// back again. It is "" when there is nothing to compare with.
func (a *App) checkSkill(name, dir, installed string, allowRisky bool) error {
	fs, err := audit.Dir(dir)
	if err != nil {
		return err
	}
	var old []audit.Finding
	if installed != "" {
		old, _ = audit.Dir(installed) // unreadable: everything counts as new
	}
	known := audit.Known(old, fs)
	high, med := audit.Count(fs)
	var lines []audit.Finding // high and new
	for i, f := range fs {
		mark := ""
		if f.Severity == audit.High {
			if known[i] {
				mark = "  (already in the installed version)"
			} else {
				lines = append(lines, f)
			}
		}
		a.printf("  %-6s %s/%s:%d  [%s] %s%s\n", f.Severity, name, f.File, f.Line, f.Rule, f.Text, mark)
	}
	if n := len(lines); n > 0 && !allowRisky {
		return &riskError{
			zhError:  zhError{fmt.Errorf("%s: %d high-risk finding(s); read the lines above, then re-run with --allow-risky if you trust it", name, n), fmt.Sprintf("%s 的安全掃描找到 %d 項高風險內容，所以沒有安裝或更新。看過列出的內容、確定可以信任，再按介面上「仍要」開頭的按鈕，或在終端機加 --allow-risky。", name, n)},
			findings: lines,
		}
	}
	if high+med > 0 {
		a.printf("  (%s: %d high, %d medium — review before use)\n", name, high, med)
	}
	return nil
}

// riskError is a skill held back by high-risk findings, which the interface
// shows so the user can decide to install it anyway.
type riskError struct {
	zhError
	findings []audit.Finding
}

func (e *riskError) Unwrap() error { return &e.zhError }

func (a *App) cmdAudit(args []string) error {
	c, err := a.open()
	if err != nil {
		return err
	}
	names := args
	if len(names) == 0 {
		if names, err = c.hub.SkillNames(); err != nil {
			return err
		}
	}
	totalHigh, totalMed := 0, 0
	for _, n := range names {
		fs, err := audit.Dir(c.hub.SkillPath(n))
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		h, m := audit.Count(fs)
		totalHigh += h
		totalMed += m
		for _, f := range fs {
			a.printf("%-6s %s/%s:%d  [%s] %s\n", f.Severity, n, f.File, f.Line, f.Rule, f.Text)
		}
	}
	a.printf("%d skill(s) scanned: %d high, %d medium\n", len(names), totalHigh, totalMed)
	if totalHigh > 0 {
		return fmt.Errorf("%d high-risk finding(s)", totalHigh)
	}
	return nil
}

// ---- import ----

// cmdImport adopts skills that already sit in this device's agent folders
// (installed by hand or by other tools) into the hub. The originals are
// moved to ~/.lss/backups and replaced by the managed copy.
func (a *App) cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "only list what would be imported")
	allowRisky := fs.Bool("allow-risky", false, "import skills with high-risk audit findings")
	thenRemove := fs.Bool("then-remove", false, "move the named skills' originals to the backup and do not keep them in the hub")
	only, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *thenRemove && len(only) == 0 {
		// removal is never done in bulk: the skills must be named
		return fmt.Errorf("%w: lss import --then-remove <name...>", ErrUsage)
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	plans, err := plan(c)
	if err != nil {
		return err
	}
	home, err := paths.Home()
	if err != nil {
		return err
	}
	backup := filepath.Join(home, "backups", "import-"+time.Now().Format("20060102-150405"))
	hubAbs, _ := filepath.Abs(c.hub.SkillsPath())

	type cand struct{ name, dir, target string }
	var picked []cand
	// held are the skills left where they are, with the reason; the command
	// fails when there are any so the interface does not report success
	var held []failure
	seen := map[string]string{} // name -> hash
	for _, p := range plans {
		ents, err := os.ReadDir(p.dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			src := filepath.Join(p.dir, e.Name())
			if strings.HasPrefix(e.Name(), ".") || deploy.Managed(src, hubAbs) {
				continue
			}
			real, err := fsutil.RealPath(src)
			if err != nil {
				continue
			}
			if fi, err := os.Stat(filepath.Join(real, skill.FileName)); err != nil || fi.IsDir() {
				continue
			}
			name := e.Name()
			if skill.ValidName(name) != nil {
				name = skill.NormalizeName(name)
			}
			if len(only) > 0 && !contains(only, name) && !contains(only, e.Name()) {
				continue
			}
			h, err := fsutil.HashDir(real, hubSkip)
			if err != nil {
				return err
			}
			if prev, ok := seen[name]; ok {
				if prev != h {
					a.printf("  conflict  %s: %s differs from the copy found earlier; kept the first\n", name, paths.Portable(src))
				}
				picked = append(picked, cand{name, src, strings.Join(p.names, "+")})
				continue
			}
			if c.man.Skills[name] != nil || dirExists(c.hub.SkillPath(name)) {
				hubHash, _ := fsutil.HashDir(c.hub.SkillPath(name), hubSkip)
				if hubHash != h && *thenRemove {
					// the copy in the agent folder goes to the backup and the
					// hub's version takes its place on the next sync
					a.printf("  differs   %s: the hub has a different version, which will take its place\n", name)
				} else if hubHash != h {
					a.printf("  skip      %s: the hub already has a different skill with this name\n", name)
					held = append(held, failure{Skill: e.Name(),
						Why: "the hub already has a different skill named " + name,
						Zh:  fmt.Sprintf("hub 裡已經有另一個不同內容的 %s，所以沒有收進來。要改用 hub 的版本，按「移到備份」。", name)})
					continue
				}
			}
			seen[name] = h
			picked = append(picked, cand{name, src, strings.Join(p.names, "+")})
		}
	}
	if len(picked) == 0 {
		if len(held) > 0 {
			return a.heldBack(held)
		}
		a.printf("Nothing to import: every skill in your agents' folders is already managed.\n")
		return nil
	}
	var added []string
	risky := map[string]bool{}
	a.step("scan")
	for _, cd := range picked {
		if risky[cd.name] {
			continue
		}
		a.printf("  import    %-28s from %s (%s)\n", cd.name, paths.Portable(cd.dir), cd.target)
		if *dry {
			continue
		}
		real, _ := fsutil.RealPath(cd.dir)
		if *thenRemove {
			// the skill never reaches the hub, so nothing is committed or
			// pushed for it; the backup below is the only copy kept
		} else if c.man.Skills[cd.name] == nil && !dirExists(c.hub.SkillPath(cd.name)) {
			if err := a.checkSkill(cd.name, real, "", *allowRisky); err != nil {
				a.printf("  skip      %v\n", err)
				risky[cd.name] = true
				held = append(held, failureOf(cd.name, err))
				continue
			}
			if err := fsutil.ReplaceDir(real, c.hub.SkillPath(cd.name), hubSkip); err != nil {
				return err
			}
			info := &hub.SkillInfo{Source: "local", UpdatedAt: now()}
			if m, err := skill.ReadMeta(real); err == nil {
				info.Description = trunc(m.Description, 200)
			}
			c.man.Skills[cd.name] = info
			added = append(added, cd.name)
		}
		// move the original out of the agent folder so sync can place ours
		dst := filepath.Join(backup, cd.target, filepath.Base(cd.dir))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.Rename(cd.dir, dst); err != nil {
			if err := fsutil.CopyDir(cd.dir, dst, nil); err != nil {
				return err
			}
			if fi, _ := os.Lstat(cd.dir); fi != nil && fi.Mode()&os.ModeSymlink != 0 {
				os.Remove(cd.dir)
			} else if err := os.RemoveAll(cd.dir); err != nil {
				return err
			}
		}
	}
	if *dry {
		return nil
	}
	if *thenRemove {
		a.printf("Removed %d skill folder(s) from the agents; originals backed up in %s\n", len(picked), backup)
		return a.syncDevice(c, syncOpts{quiet: true})
	}
	a.step("hub")
	if err := c.hub.SaveManifest(c.man); err != nil {
		return err
	}
	// the interface lists what went in, beside what was held back
	a.note(func(r *report) { r.Installed = added })
	if len(added) > 0 {
		if err := a.save(c, "lss: import "+strings.Join(added, ", ")); err != nil {
			return err
		}
	}
	if len(added) > 0 {
		a.printf("Imported %d skill(s); originals backed up in %s\n", len(added), backup)
	}
	a.step("deploy")
	if err := a.syncDevice(c, syncOpts{quiet: true}); err != nil {
		return err
	}
	if len(held) > 0 {
		return a.heldBack(held)
	}
	return nil
}

// heldBack reports the skills import left in the agents' folders. Before,
// import printed "skip" and still succeeded, so the interface said a skill
// had been adopted while it stayed on the unmanaged list.
func (a *App) heldBack(held []failure) error {
	a.note(func(r *report) { r.Failed = held })
	var names, zhs []string
	for _, f := range held {
		names = append(names, f.Skill)
		why := f.Zh
		if why == "" {
			why = f.Why
		}
		zhs = append(zhs, f.Skill+"："+why)
	}
	return zh(fmt.Errorf("%d skill(s) not imported: %s", len(held), strings.Join(names, ", ")),
		"%d 個 skill 沒有收進 hub，仍留在 agent 資料夾：\n%s", len(held), strings.Join(zhs, "\n"))
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// ---- config ----

func (a *App) cmdConfig(args []string) error {
	c, err := a.open()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		a.printf("auto-push    %s\n", onOff(c.dev.AutoPush))
		a.printf("auto-update  %s\n", a.describeAutoUpdate(c))
		a.printf("mode         %s\n", orDefault(c.dev.Mode, "auto"))
		return nil
	}
	const usage = "lss config auto-push on|off | auto-update daily|weekly|<hours like 12h>|off"
	if len(args) != 2 {
		return fmt.Errorf("%w: %s", ErrUsage, usage)
	}
	switch args[0] {
	case "auto-push":
		v, err := parseOnOff(args[1])
		if err != nil {
			return err
		}
		c.dev.AutoPush = v
		if err := c.hub.SaveDevice(c.dev); err != nil {
			return err
		}
		a.printf("%s = %s\n", args[0], args[1])
		return c.commit("lss: config " + strings.Join(args, " ") + " on " + c.dev.Name)
	case "auto-update":
		return a.setAutoUpdate(c, args[1])
	}
	return fmt.Errorf("%w: unknown setting %q (%s)", ErrUsage, args[0], usage)
}

// setAutoUpdate makes this device the one that refreshes skills from their
// sources, or turns automatic updates off for the whole hub.
func (a *App) setAutoUpdate(c *ctx, v string) error {
	prev := c.man.AutoUpdate
	switch strings.ToLower(v) {
	case "off", "false", "no", "0":
		if prev == nil {
			a.printf("auto-update is already off\n")
			return nil
		}
		c.man.AutoUpdate = nil
		if err := c.hub.SaveManifest(c.man); err != nil {
			return err
		}
		a.printf("auto-update = off (on every device)\n")
		return a.save(c, "lss: auto-update off")
	}
	every, err := parseEvery(v)
	if err != nil {
		return err
	}
	if prev != nil && prev.Device != c.dev.ID {
		a.printf("auto-update moves here from %s (only one device updates, so they never race)\n", deviceName(c, prev.Device))
	}
	c.man.AutoUpdate = &hub.AutoUpdate{Device: c.dev.ID, Every: hours(every)}
	if err := c.hub.SaveManifest(c.man); err != nil {
		return err
	}
	a.printf("auto-update = every %s on %s\n", hours(every), c.dev.Name)
	if spec, err := a.scheduleSpec(30*time.Minute, true); err == nil && !schedule.Installed(spec) {
		a.printf("Background pull is off here, so updates only run when you `lss pull`. Turn it on with `lss schedule on`.\n")
	}
	return a.save(c, "lss: auto-update every "+hours(every)+" on "+c.dev.Name)
}

// hours writes a whole number of hours as "24h" rather than "24h0m0s".
func hours(d time.Duration) string {
	if d%time.Hour == 0 {
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return d.String()
}

func parseEvery(v string) (time.Duration, error) {
	switch strings.ToLower(v) {
	case "on", "daily", "day":
		return 24 * time.Hour, nil
	case "weekly", "week":
		return 7 * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Hour {
		return 0, fmt.Errorf("%w: auto-update takes daily, weekly or a duration of at least 1h (got %q)", ErrUsage, v)
	}
	return d, nil
}

func (a *App) describeAutoUpdate(c *ctx) string {
	au := c.man.AutoUpdate
	if au == nil {
		return "off"
	}
	return "every " + au.Every + " on " + deviceName(c, au.Device)
}

// deviceName turns a device id into its name, falling back to the id.
func deviceName(c *ctx, id string) string {
	if devs, err := c.hub.Devices(); err == nil {
		for _, d := range devs {
			if d.ID == id {
				return d.Name
			}
		}
	}
	return id
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func parseOnOff(s string) (bool, error) {
	switch strings.ToLower(s) {
	case "on", "true", "yes", "1":
		return true, nil
	case "off", "false", "no", "0":
		return false, nil
	}
	return false, fmt.Errorf("%w: expected on or off, got %q", ErrUsage, s)
}
