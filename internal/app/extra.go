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
	"github.com/letswritetw/lets-skill-sync/internal/skill"
)

// ---- audit ----

// checkSkill audits dir and prints findings. It returns an error when a
// high-severity finding exists and allowRisky is false.
func (a *App) checkSkill(name, dir string, allowRisky bool) error {
	fs, err := audit.Dir(dir)
	if err != nil {
		return err
	}
	high, med := audit.Count(fs)
	for _, f := range fs {
		a.printf("  %-6s %s/%s:%d  [%s] %s\n", f.Severity, name, f.File, f.Line, f.Rule, f.Text)
	}
	if high > 0 && !allowRisky {
		return fmt.Errorf("%s: %d high-risk finding(s); read the lines above, then re-run with --allow-risky if you trust it", name, high)
	}
	if high+med > 0 {
		a.printf("  (%s: %d high, %d medium — review before use)\n", name, high, med)
	}
	return nil
}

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
	only, err := parse(fs, args)
	if err != nil {
		return err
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
			real, err := filepath.EvalSymlinks(src)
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
				if hubHash != h {
					a.printf("  skip      %s: the hub already has a different skill with this name\n", name)
					continue
				}
			}
			seen[name] = h
			picked = append(picked, cand{name, src, strings.Join(p.names, "+")})
		}
	}
	if len(picked) == 0 {
		a.printf("Nothing to import: every skill in your agents' folders is already managed.\n")
		return nil
	}
	var added []string
	risky := map[string]bool{}
	for _, cd := range picked {
		if risky[cd.name] {
			continue
		}
		a.printf("  import    %-28s from %s (%s)\n", cd.name, paths.Portable(cd.dir), cd.target)
		if *dry {
			continue
		}
		real, _ := filepath.EvalSymlinks(cd.dir)
		if c.man.Skills[cd.name] == nil && !dirExists(c.hub.SkillPath(cd.name)) {
			if err := a.checkSkill(cd.name, real, *allowRisky); err != nil {
				a.printf("  skip      %v\n", err)
				risky[cd.name] = true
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
	if err := c.hub.SaveManifest(c.man); err != nil {
		return err
	}
	if len(added) > 0 {
		if err := a.save(c, "lss: import "+strings.Join(added, ", ")); err != nil {
			return err
		}
	}
	a.printf("Imported %d skill(s); originals backed up in %s\n", len(added), backup)
	return a.syncDevice(c, syncOpts{quiet: true})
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
		a.printf("auto-push  %s\n", onOff(c.dev.AutoPush))
		a.printf("mode       %s\n", orDefault(c.dev.Mode, "auto"))
		return nil
	}
	if len(args) != 2 {
		return fmt.Errorf("%w: lss config auto-push on|off", ErrUsage)
	}
	switch args[0] {
	case "auto-push":
		v, err := parseOnOff(args[1])
		if err != nil {
			return err
		}
		c.dev.AutoPush = v
	default:
		return fmt.Errorf("%w: unknown setting %q (auto-push)", ErrUsage, args[0])
	}
	if err := c.hub.SaveDevice(c.dev); err != nil {
		return err
	}
	a.printf("%s = %s\n", args[0], args[1])
	return c.commit("lss: config " + strings.Join(args, " ") + " on " + c.dev.Name)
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
