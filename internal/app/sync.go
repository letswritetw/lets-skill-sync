package app

import (
	"flag"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/letswritetw/lets-skill-sync/internal/deploy"
	"github.com/letswritetw/lets-skill-sync/internal/gitx"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
	"github.com/letswritetw/lets-skill-sync/internal/target"
)

type syncOpts struct {
	dryRun bool
	force  bool
	quiet  bool
}

// plannedTarget is one skills folder on this device and what belongs in it.
type plannedTarget struct {
	names  []string // target names sharing this folder
	dir    string
	mode   string
	skills []string
}

// plan works out, for this device, which skills go into which folders.
// Targets that share a folder (e.g. codex and agents both use
// ~/.agents/skills) are merged so the folder is synced once.
func plan(c *ctx) ([]*plannedTarget, error) {
	all, err := c.hub.SkillNames()
	if err != nil {
		return nil, err
	}
	byDir := map[string]*plannedTarget{}
	var order []string
	for _, t := range target.Builtin {
		dt := c.dev.Targets[t.Name]
		if dt == nil || !dt.Enabled || !t.On(runtime.GOOS) {
			continue
		}
		p := dt.Path
		if p == "" {
			p = t.SkillsPath(runtime.GOOS)
		}
		dir, err := paths.Expand(p)
		if err != nil {
			return nil, err
		}
		key := dir
		if runtime.GOOS != "linux" {
			key = strings.ToLower(dir)
		}
		pt := byDir[key]
		if pt == nil {
			mode := dt.Mode
			if mode == "" {
				mode = c.dev.Mode
			}
			pt = &plannedTarget{dir: dir, mode: mode}
			byDir[key] = pt
			order = append(order, key)
		}
		pt.names = append(pt.names, t.Name)
		for _, s := range all {
			if contains(c.dev.Exclude, s) || contains(pt.skills, s) {
				continue
			}
			if info := c.man.Skills[s]; info != nil && len(info.Targets) > 0 && !contains(info.Targets, t.Name) {
				continue
			}
			pt.skills = append(pt.skills, s)
		}
	}
	out := make([]*plannedTarget, 0, len(order))
	for _, k := range order {
		sort.Strings(byDir[k].skills)
		out = append(out, byDir[k])
	}
	return out, nil
}

func (a *App) cmdSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "show what would change")
	fs.BoolVar(dry, "n", false, "alias of --dry-run")
	force := fs.Bool("force", false, "back up and replace unmanaged folders that block a skill")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	return a.syncDevice(c, syncOpts{dryRun: *dry, force: *force})
}

func (a *App) syncDevice(c *ctx, o syncOpts) error {
	plans, err := plan(c)
	if err != nil {
		return err
	}
	if len(plans) == 0 {
		a.printf("No agents enabled on this device (lss targets enable <name>).\n")
		a.note(func(r *report) { r.Synced, r.NoAgents = !o.dryRun, true })
		return nil
	}
	home, err := paths.Home()
	if err != nil {
		return err
	}
	backup := filepath.Join(home, "backups", time.Now().Format("20060102-150405"))
	changed, skipped := 0, 0
	var errs []string
	for _, p := range plans {
		label := strings.Join(p.names, "+")
		acts, err := deploy.Sync(c.hub.SkillsPath(), p.dir, p.skills, deploy.Options{
			Mode: p.mode, DryRun: o.dryRun, Force: o.force,
			BackupDir: filepath.Join(backup, p.names[0]),
		})
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", label, err))
		}
		if !o.dryRun {
			d := deployed{Agents: p.names, Dir: paths.Portable(p.dir), Skills: p.skills}
			if err != nil {
				d.Error = chinese(err)
				if d.Error == "" {
					d.Error = err.Error()
				}
			}
			for _, ac := range acts {
				switch ac.Kind {
				case "unchanged":
				case "skipped":
					d.Skipped = append(d.Skipped, skip{ac.Skill, skipWhy(ac.Detail)})
				default:
					d.Changed = append(d.Changed, ac.Skill)
				}
			}
			a.note(func(r *report) { r.Synced = true; r.Deployed = append(r.Deployed, d) })
		}
		var lines []string
		for _, ac := range acts {
			switch ac.Kind {
			case "unchanged":
				continue
			case "skipped":
				skipped++
			default:
				changed++
			}
			l := fmt.Sprintf("    %-9s %s", ac.Kind, ac.Skill)
			if ac.Detail != "" {
				l += "  (" + ac.Detail + ")"
			}
			lines = append(lines, l)
		}
		if o.quiet && len(lines) == 0 {
			continue
		}
		shown := paths.Portable(p.dir)
		if c.project != "" {
			if r, err := filepath.Rel(c.project, p.dir); err == nil {
				shown = filepath.ToSlash(r)
			}
		}
		a.printf("%s → %s  [%d skills]\n", label, shown, len(p.skills))
		for _, l := range lines {
			a.printf("%s\n", l)
		}
	}
	verb := "Synced"
	if o.dryRun {
		verb = "Would change"
	}
	a.printf("%s: %d change(s)", verb, changed)
	if skipped > 0 {
		a.printf(", %d skipped (an unmanaged folder of the same name exists; see above)", skipped)
	}
	a.printf("\n")
	if !o.dryRun && len(errs) == 0 && c.project == "" {
		c.state.LastSync = time.Now().UTC().Format(time.RFC3339)
		patchState(func(s *localState) { s.LastSync = c.state.LastSync })
	}
	if len(errs) > 0 {
		return zh(fmt.Errorf("sync failed:\n  %s", strings.Join(errs, "\n  ")), "有 agent 的資料夾沒有部署成功，原因在下面的原文；其他 agent 已照常部署。")
	}
	return nil
}

// ---- GitHub: push / pull / status ----

func (a *App) cmdPush(args []string) error {
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	msg := fs.String("m", "", "commit message")
	keep := keepFlags(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if err := keep(a); err != nil {
		return err
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	m := *msg
	if m == "" {
		m = "lss: update from " + c.dev.Name
	}
	if err := c.commit(m); err != nil {
		return err
	}
	if !gitx.HasRemote(c.hub.Dir) {
		return fmt.Errorf("the hub has no GitHub remote yet; run: lss init --repo <url>")
	}
	if err := a.pushHub(c, false); err != nil {
		return err
	}
	// a rebase may have brought in other devices' skills
	return a.syncDevice(c, syncOpts{quiet: true})
}

// pushHub rebases onto the remote (if it has anything) and pushes.
func (a *App) pushHub(c *ctx, first bool) error {
	dir := c.hub.Dir
	has, err := gitx.RemoteHasBranches(dir)
	if err != nil {
		return err
	}
	if has {
		if err := a.integrate(c); err != nil {
			return err
		}
	}
	br, err := gitx.CurrentBranch(dir)
	if err != nil {
		return err
	}
	if _, err := gitx.Run(dir, "push", "--quiet", "-u", "origin", br); err != nil {
		return fmt.Errorf("%w\n\nCheck that you can push to the repo (gh auth login && gh auth setup-git)", err)
	}
	a.printf("Pushed to GitHub (%s)\n", br)
	return nil
}

// integrate brings in remote commits with a rebase. When that conflicts it
// tries a merge that settles updates of the same skill (see mergeUpdates);
// otherwise the hub is left exactly as it was.
func (a *App) integrate(c *ctx) error {
	dir := c.hub.Dir
	if _, err := gitx.Run(dir, "fetch", "--quiet", "origin"); err != nil {
		return err
	}
	br, err := gitx.CurrentBranch(dir)
	if err != nil {
		return err
	}
	upstream := "origin/" + br
	if _, err := gitx.Run(dir, "rev-parse", "--verify", "--quiet", upstream); err != nil {
		// remote has a different default branch
		def, err2 := gitx.Run(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
		if err2 != nil {
			return nil // nothing to integrate yet
		}
		upstream = def
	}
	if !gitx.HasCommits(dir) {
		_, err := gitx.Run(dir, "reset", "--hard", upstream)
		return err
	}
	if _, err := gitx.Run(dir, "rebase", "--autostash", upstream); err != nil {
		gitx.Run(dir, "rebase", "--abort")
		files, merr := a.mergeUpdates(c, upstream)
		if merr != nil {
			return fmt.Errorf("could not combine this hub with GitHub; your hub was left unchanged.\n\n%w\n\n%v", merr, err)
		}
		if len(files) > 0 {
			return a.conflictError(c, upstream, files)
		}
	}
	// reload: this may have changed sources/ and the device file
	m, err := c.hub.LoadManifest()
	if err != nil {
		return err
	}
	c.man = m
	if d, ok, err := c.hub.LoadDevice(c.dev.ID); err == nil && ok {
		c.dev = d
	}
	return nil
}

func (a *App) cmdPull(args []string) error {
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	noSync := fs.Bool("no-sync", false, "only update the hub, do not deploy")
	keep := keepFlags(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if err := keep(a); err != nil {
		return err
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	if !gitx.HasRemote(c.hub.Dir) {
		return zh(fmt.Errorf("the hub has no GitHub remote yet; run: lss init --repo <url>"), "還沒連接 GitHub。在終端機執行 lss init --repo <你的 repo 網址>。")
	}
	before, _ := gitx.Run(c.hub.Dir, "rev-parse", "HEAD")
	if err := c.commit("lss: local changes on " + c.dev.Name); err != nil {
		return err
	}
	if err := a.integrate(c); err != nil {
		return err
	}
	after, _ := gitx.Run(c.hub.Dir, "rev-parse", "HEAD")
	if before == after {
		a.printf("Hub is up to date.\n")
	} else if log, err := gitx.Run(c.hub.Dir, "log", "--oneline", "--no-decorate", before+".."+after); err == nil && log != "" {
		a.printf("Pulled:\n")
		for _, l := range strings.Split(log, "\n") {
			a.printf("  %s\n", l)
		}
	}
	if c.project == "" {
		a.autoUpdate(c)
	}
	if *noSync {
		return nil
	}
	return a.syncDevice(c, syncOpts{})
}

// autoUpdateEvery is how often the auto-update device refreshes skills, and
// whether this device is that device at all.
func autoUpdateEvery(c *ctx) (time.Duration, bool) {
	au := c.man.AutoUpdate
	if au == nil || au.Device != c.dev.ID {
		return 0, false
	}
	every, err := time.ParseDuration(au.Every)
	if err != nil || every < time.Hour {
		every = 24 * time.Hour
	}
	return every, true
}

// autoUpdate runs during a pull on the device that owns auto-update, at most
// once per interval. It never fails the pull: problems are reported and the
// next interval tries again.
func (a *App) autoUpdate(c *ctx) {
	every, mine := autoUpdateEvery(c)
	if !mine {
		return
	}
	if st, err := loadState(); err == nil && st.Updates != nil {
		if t, err := time.Parse(time.RFC3339, st.Updates.CheckedAt); err == nil && time.Since(t) < every {
			return
		}
	}
	a.printf("Auto-update: checking skill sources (every %s)...\n", hours(every))
	r, err := a.refreshSkills(c, nil, false, false)
	if err != nil {
		a.printf("warning: auto-update stopped: %s\n", firstLine(err.Error()))
		return
	}
	a.printf("Auto-update: %d skill(s) updated\n", len(r.updated))
	if len(r.failures) > 0 {
		a.printf("warning: auto-update could not refresh %d source(s); see above\n", len(r.failures))
	}
	// other devices only see the update once it is on GitHub
	if len(r.updated) > 0 && !c.dev.AutoPush && gitx.HasRemote(c.hub.Dir) {
		if err := a.pushHub(c, false); err != nil {
			a.printf("warning: auto-update could not push, run `lss push` later: %s\n", firstLine(err.Error()))
		}
	}
}

func (a *App) cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	offline := fs.Bool("offline", false, "do not contact GitHub")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	dir := c.hub.Dir
	if c.project != "" {
		a.printf("Project: %s\nSkills:  %s\n\n", c.project, c.hub.SkillsPath())
		return a.syncDevice(c, syncOpts{dryRun: true})
	}
	a.printf("Device: %s (%s, %s/%s)\n", c.dev.Name, c.dev.ID, c.dev.OS, c.dev.Arch)
	a.printf("Hub:    %s\n", dir)
	if gitx.HasRemote(dir) {
		url, _ := gitx.Run(dir, "remote", "get-url", "origin")
		a.printf("Remote: %s\n", url)
		if !*offline {
			if _, err := gitx.Run(dir, "fetch", "--quiet", "origin"); err != nil {
				a.printf("        (could not reach remote: %v)\n", firstLine(err.Error()))
			}
		}
		if gitx.HasUpstream(dir) {
			ahead, behind, err := gitx.AheadBehind(dir)
			if err == nil {
				switch {
				case ahead == 0 && behind == 0:
					a.printf("        in sync with GitHub\n")
				default:
					a.printf("        %d to push, %d to pull\n", ahead, behind)
				}
			}
		} else {
			a.printf("        not pushed yet (lss push)\n")
		}
	} else {
		a.printf("Remote: none (lss init --repo <github-url>)\n")
	}
	if out, _ := gitx.Run(dir, "status", "--porcelain"); out != "" {
		a.printf("Uncommitted hub changes:\n")
		for _, l := range strings.Split(out, "\n") {
			a.printf("  %s\n", l)
		}
	}
	if c.state.LastSync != "" {
		a.printf("Last sync: %s\n", c.state.LastSync)
	}
	a.printf("\n")
	return a.syncDevice(c, syncOpts{dryRun: true})
}

func (a *App) cmdDevices(args []string) error {
	c, err := a.open()
	if err != nil {
		return err
	}
	devs, err := c.hub.Devices()
	if err != nil {
		return err
	}
	for _, d := range devs {
		me := " "
		if d.ID == c.dev.ID {
			me = "*"
		}
		var on []string
		for _, t := range target.Builtin {
			if dt := d.Targets[t.Name]; dt != nil && dt.Enabled {
				on = append(on, t.Name)
			}
		}
		a.printf("%s %-28s %-8s %s\n", me, d.ID, d.OS, strings.Join(on, ","))
	}
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
