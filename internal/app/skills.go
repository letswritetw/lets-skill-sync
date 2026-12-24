package app

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/letswritetw/lets-skill-sync/internal/fsutil"
	"github.com/letswritetw/lets-skill-sync/internal/hub"
	"github.com/letswritetw/lets-skill-sync/internal/skill"
	"github.com/letswritetw/lets-skill-sync/internal/source"
	"github.com/letswritetw/lets-skill-sync/internal/target"
)

var hubSkip = map[string]bool{".git": true, ".github": true, ".lss-managed": true, ".DS_Store": true, "Thumbs.db": true}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func (a *App) cmdInstall(args []string) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	pick := fs.String("skill", "", "comma-separated skill names to install from a multi-skill repo")
	all := fs.Bool("all", false, "install every skill found in the source")
	ref := fs.String("ref", "", "branch or tag to install from")
	as := fs.String("name", "", "install a single skill under a different name")
	targets := fs.String("target", "", "only deploy to these agents (comma-separated); default all")
	force := fs.Bool("force", false, "overwrite a skill of the same name from another source")
	noSync := fs.Bool("no-sync", false, "do not deploy after installing")
	allowRisky := fs.Bool("allow-risky", false, "install even with high-risk audit findings")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("%w: lss install <source> (e.g. anthropics/skills/skills/pdf)", ErrUsage)
	}
	for _, t := range splitList(*targets) {
		if _, ok := target.Get(t); !ok {
			return fmt.Errorf("%w: unknown target %q (known: %s)", ErrUsage, t, strings.Join(target.Names(), ", "))
		}
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	src, err := source.Parse(pos[0])
	if err != nil {
		return err
	}
	if *ref != "" {
		src.Ref = *ref
	}
	a.step("fetch")
	a.printf("Fetching %s", src.ID)
	if src.Path != "" {
		a.printf(" (%s)", src.Path)
	}
	a.printf(" ...\n")
	f, err := source.Fetch(src)
	if err != nil && src.Zip {
		return zh(err, "打不開 %s：請確認檔案還在，而且是 zip 壓縮檔。", filepath.Base(src.ID))
	}
	if err != nil {
		return zh(err, "下載不了 %s。請確認網址或 owner/repo 拼對；私有 repo 要先讓 git 能登入 GitHub（gh auth login）。", src.ID)
	}
	defer f.Close()
	found, err := source.Discover(f.Root, src.Path)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return zh(fmt.Errorf("no SKILL.md found in %s", pos[0]), "%s 裡找不到任何 SKILL.md，這個位置可能不是 skill，或要再指定到子資料夾。", pos[0])
	}

	chosen := found
	if wanted := splitList(*pick); len(wanted) > 0 {
		chosen = nil
		for _, w := range wanted {
			ok := false
			for _, fd := range found {
				if fd.Name == w {
					chosen = append(chosen, fd)
					ok = true
				}
			}
			if !ok {
				return &choiceError{
					zhError: zhError{fmt.Errorf("skill %q not found in source; available: %s", w, names(found)), fmt.Sprintf("這個來源裡沒有叫 %s 的 skill，請從下面的清單挑。", w)},
					choices: choices(found),
				}
			}
		}
	} else if len(found) > 1 && !*all {
		a.printf("Found %d skills:\n", len(found))
		for _, fd := range found {
			a.printf("  %-30s %s\n", fd.Name, trunc(fd.Description, 70))
		}
		return &choiceError{
			zhError: zhError{fmt.Errorf("%w: choose with --skill <name,...> or install all with --all", ErrUsage), fmt.Sprintf("這個來源裡有 %d 個 skill，請挑要裝哪幾個，或全部安裝。", len(found))},
			choices: choices(found),
		}
	}
	if *as != "" {
		if len(chosen) != 1 {
			return fmt.Errorf("%w: --name works with a single skill", ErrUsage)
		}
		chosen[0].Name = *as
	}

	// Each skill is checked on its own: the ones that pass are installed and
	// recorded, the others are listed with the reason. A failure never leaves
	// a skill in the hub without its source.
	a.step("scan")
	var installed []string
	var failed []failure
	var lastErr error
	for _, fd := range chosen {
		if err := a.admit(c, fd, src.Recorded(), *force, *allowRisky); err != nil {
			a.printf("  failed   %s: %s\n", fd.Name, firstLine(err.Error()))
			failed = append(failed, failureOf(fd.Name, err))
			lastErr = err
			continue
		}
		if err := fsutil.ReplaceDir(fd.Dir, c.hub.SkillPath(fd.Name), hubSkip); err != nil {
			return err
		}
		info := &hub.SkillInfo{
			Source:      src.ID,
			Path:        fd.RelPath,
			Ref:         src.Ref,
			Commit:      f.Commit,
			Description: trunc(fd.Description, 200),
			UpdatedAt:   now(),
			Targets:     splitList(*targets),
		}
		if src.Local {
			info.Source = src.Recorded() // "local" or "zip:<file>"
			info.Path = ""
		}
		c.man.Skills[fd.Name] = info
		installed = append(installed, fd.Name)
		a.printf("  + %s %s\n", fd.Name, shortCommit(f.Commit))
	}
	a.note(func(r *report) { r.Failed = failed })
	// what went wrong, once the others are safely in
	result := func() error {
		switch {
		case len(failed) == 0:
			return nil
		case len(chosen) == 1:
			return lastErr
		case len(installed) == 0:
			return zh(fmt.Errorf("none of the %d skills could be installed", len(failed)), "%d 個 skill 都沒有安裝，每個的原因列在下面。", len(failed))
		}
		return zh(fmt.Errorf("%d of %d skills not installed", len(failed), len(chosen)), "有 %d 個 skill 沒有安裝，原因列在下面；其他 %d 個已經裝好。", len(failed), len(installed))
	}
	if len(installed) == 0 {
		return result()
	}
	a.step("hub")
	if err := c.hub.SaveManifest(c.man); err != nil {
		return err
	}
	if err := a.save(c, "lss: install "+strings.Join(installed, ", ")); err != nil {
		return err
	}
	a.note(func(r *report) { r.Installed = installed })
	if c.project != "" {
		a.printf("Installed %d skill(s). Commit .lss/ and the agent folders to share them with your team.\n", len(installed))
	} else {
		a.printf("Installed %d skill(s). Run `lss push` to share with your other devices.\n", len(installed))
	}
	if *noSync {
		return result()
	}
	a.step("deploy")
	if err := a.syncDevice(c, syncOpts{quiet: true}); err != nil {
		return err
	}
	return result()
}

// admit decides whether one skill from a source may go into the hub.
func (a *App) admit(c *ctx, fd source.Found, srcID string, force, allowRisky bool) error {
	if err := skill.ValidName(fd.Name); err != nil {
		return zh(fmt.Errorf("%v (rename it with --name)", err), "skill 名稱 %q 不符合規則（只能用小寫英文、數字和 -），請用 --name 換個名字安裝。", fd.Name)
	}
	if old := c.man.Skills[fd.Name]; old != nil && !force && old.Source != srcID {
		return zh(fmt.Errorf("skill %q already exists from %s; use --force to replace it or --name to install under another name", fd.Name, old.Source), "已經有一個叫 %s 的 skill，來自 %s。要換掉它請加 --force，或用 --name 換個名字安裝。", fd.Name, old.Source)
	}
	probs, err := skill.CheckPortable(fd.Dir)
	if err != nil {
		return err
	}
	for _, p := range probs {
		a.printf("  warning: %s/%s %s\n", fd.Name, p.Path, p.Reason)
	}
	return a.checkSkill(fd.Name, fd.Dir, "", allowRisky)
}

func (a *App) cmdUpdate(args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	check := fs.Bool("check", false, "only report which skills have updates")
	noSync := fs.Bool("no-sync", false, "do not deploy after updating")
	allowRisky := fs.Bool("allow-risky", false, "apply updates even with high-risk audit findings")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	for _, n := range pos {
		if c.man.Skills[n] == nil {
			return zh(fmt.Errorf("unknown skill %q", n), "找不到叫 %s 的 skill。", n)
		}
	}
	r, err := a.refreshSkills(c, pos, *check, *allowRisky)
	if err != nil {
		return err
	}
	a.note(func(rep *report) { rep.Failed = r.failures })
	if !*check {
		a.printf("%d skill(s) updated\n", len(r.updated))
		a.note(func(rep *report) { rep.Updated = r.updated })
		if !*noSync && len(r.updated) > 0 {
			a.step("deploy")
			if err := a.syncDevice(c, syncOpts{quiet: true}); err != nil {
				return err
			}
		}
	}
	if len(r.failures) > 0 {
		return zh(fmt.Errorf("%d source(s) could not be updated", len(r.failures)), "有 %d 個來源沒有更新成功（下載失敗、來源刪掉了 skill，或新版有高風險內容），原因在下面；其他的已照常更新。", len(r.failures))
	}
	return nil
}

type refreshResult struct {
	updated  []string                 // changed (or, with check, changeable) skills
	pending  map[string]pendingUpdate // with check: what is waiting upstream
	failures []failure                // a source that could not be fetched is named by its address
}

// refreshSkills compares skills with their sources and, unless check is
// set, copies the new versions into the hub and commits them. It records
// what it found in device.json for the interface.
func (a *App) refreshSkills(c *ctx, only []string, check, allowRisky bool) (*refreshResult, error) {
	selected := map[string]bool{}
	for _, n := range only {
		selected[n] = true
	}
	res := &refreshResult{pending: map[string]pendingUpdate{}}

	// group skills by (source, ref) so each repo is cloned once
	type key struct{ src, ref string }
	groups := map[key][]string{}
	for name, info := range c.man.Skills {
		if len(selected) > 0 && !selected[name] {
			continue
		}
		if info.Source == "local" {
			continue
		}
		if strings.HasPrefix(info.Source, "zip:") {
			a.printf("  zip      %s (install a newer zip to update it)\n", name)
			continue
		}
		if info.Pinned {
			a.printf("  pinned   %s (%s)\n", name, shortCommit(info.Commit))
			continue
		}
		k := key{info.Source, info.Ref}
		groups[k] = append(groups[k], name)
	}
	keys := make([]key, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].src < keys[j].src })

	for _, k := range keys {
		a.step("fetch")
		src := source.FromManifest(k.src, "", k.ref)
		f, err := source.Fetch(src)
		if err != nil {
			res.failures = append(res.failures, failureOf(k.src, err))
			continue
		}
		sort.Strings(groups[k])
		for _, name := range groups[k] {
			info := c.man.Skills[name]
			dir := filepath.Join(f.Root, filepath.FromSlash(info.Path))
			if _, err := os.Stat(filepath.Join(dir, skill.FileName)); err != nil {
				res.failures = append(res.failures, failureOf(name, fmt.Errorf("%s no longer exists in %s", info.Path, k.src)))
				continue
			}
			newHash, err := fsutil.HashDir(dir, hubSkip)
			if err != nil {
				f.Close()
				return nil, err
			}
			oldHash, _ := fsutil.HashDir(c.hub.SkillPath(name), hubSkip)
			if newHash == oldHash {
				if f.Commit != "" && f.Commit != info.Commit && !check {
					info.Commit = f.Commit // upstream moved but this skill did not change
				}
				a.printf("  ok       %s\n", name)
				continue
			}
			if check {
				a.printf("  update   %s  %s → %s\n", name, shortCommit(info.Commit), shortCommit(f.Commit))
				res.updated = append(res.updated, name)
				res.pending[name] = pendingUpdate{From: info.Commit, To: f.Commit}
				continue
			}
			a.step("scan")
			if err := a.checkSkill(name, dir, c.hub.SkillPath(name), allowRisky); err != nil {
				res.failures = append(res.failures, failureOf(name, err))
				continue
			}
			if err := fsutil.ReplaceDir(dir, c.hub.SkillPath(name), hubSkip); err != nil {
				f.Close()
				return nil, err
			}
			a.printf("  updated  %s  %s → %s\n", name, shortCommit(info.Commit), shortCommit(f.Commit))
			info.Commit = f.Commit
			info.UpdatedAt = now()
			if m, err := skill.ReadMeta(c.hub.SkillPath(name)); err == nil && m.Description != "" {
				info.Description = trunc(m.Description, 200)
			}
			res.updated = append(res.updated, name)
		}
		f.Close()
	}
	for _, fl := range res.failures {
		a.printf("  failed   %s: %s\n", fl.Skill, strings.TrimPrefix(fl.Why, fl.Skill+": "))
	}
	if c.project == "" {
		a.rememberUpdates(only, check, res)
	}
	if check {
		a.printf("%d update(s) available\n", len(res.updated))
		return res, nil
	}
	if len(res.updated) > 0 {
		a.step("hub")
	}
	if err := c.hub.SaveManifest(c.man); err != nil {
		return nil, err
	}
	msg := "lss: refresh sources"
	if len(res.updated) > 0 {
		msg = "lss: update " + strings.Join(res.updated, ", ")
	}
	if err := a.save(c, msg); err != nil {
		return nil, err
	}
	return res, nil
}

// rememberUpdates stores what a check found (or clears what an update
// applied) in device.json.
func (a *App) rememberUpdates(only []string, check bool, res *refreshResult) {
	patchState(func(s *localState) {
		if s.Updates == nil {
			s.Updates = &updateCache{}
		}
		if s.Updates.Skills == nil || (check && len(only) == 0) {
			s.Updates.Skills = map[string]pendingUpdate{}
		}
		for _, n := range only {
			delete(s.Updates.Skills, n)
		}
		if check {
			for n, p := range res.pending {
				s.Updates.Skills[n] = p
			}
		} else {
			for _, n := range res.updated {
				delete(s.Updates.Skills, n)
			}
		}
		if len(only) == 0 {
			s.Updates.CheckedAt = now()
		}
	})
}

func (a *App) cmdRemove(args []string) error {
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	noSync := fs.Bool("no-sync", false, "do not remove from agents now")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("%w: lss remove <name...>", ErrUsage)
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	a.step("hub")
	for _, n := range pos {
		if err := skill.ValidName(n); err != nil {
			return err
		}
		_, inMan := c.man.Skills[n]
		_, statErr := os.Stat(c.hub.SkillPath(n))
		if !inMan && statErr != nil {
			return fmt.Errorf("unknown skill %q", n)
		}
		if err := os.RemoveAll(c.hub.SkillPath(n)); err != nil {
			return err
		}
		delete(c.man.Skills, n)
		a.printf("  - %s\n", n)
	}
	if err := c.hub.SaveManifest(c.man); err != nil {
		return err
	}
	if err := a.save(c, "lss: remove "+strings.Join(pos, ", ")); err != nil {
		return err
	}
	a.note(func(r *report) { r.Removed = pos })
	if *noSync {
		return nil
	}
	a.step("deploy")
	return a.syncDevice(c, syncOpts{quiet: true})
}

func (a *App) cmdList(args []string) error {
	c, err := a.open()
	if err != nil {
		return err
	}
	names, err := c.hub.SkillNames()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		a.printf("No skills yet. Try: lss install anthropics/skills --skill pdf\n")
		return nil
	}
	for _, n := range names {
		info := c.man.Skills[n]
		src, extra := "local (no sources/ entry)", ""
		if info != nil {
			src = info.Source
			if info.Path != "" {
				src += "/" + info.Path
			}
			if info.Ref != "" {
				src += "@" + info.Ref
			}
			if info.Commit != "" {
				extra += " " + shortCommit(info.Commit)
			}
			if info.Pinned {
				extra += " pinned"
			}
			if len(info.Targets) > 0 {
				extra += " only:" + strings.Join(info.Targets, ",")
			}
		}
		if contains(c.dev.Exclude, n) {
			extra += " excluded-here"
		}
		a.printf("%-28s %s%s\n", n, src, extra)
	}
	return nil
}

func (a *App) cmdPin(cmd string, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: lss %s <name...>", ErrUsage, cmd)
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	for _, n := range args {
		info := c.man.Skills[n]
		if info == nil {
			return fmt.Errorf("unknown skill %q", n)
		}
		info.Pinned = cmd == "pin"
	}
	if err := c.hub.SaveManifest(c.man); err != nil {
		return err
	}
	return a.save(c, "lss: "+cmd+" "+strings.Join(args, ", "))
}

func (a *App) cmdExclude(cmd string, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: lss %s <skill...>", ErrUsage, cmd)
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	for _, n := range args {
		if cmd == "exclude" {
			if !contains(c.dev.Exclude, n) {
				c.dev.Exclude = append(c.dev.Exclude, n)
			}
		} else {
			out := c.dev.Exclude[:0]
			for _, x := range c.dev.Exclude {
				if x != n {
					out = append(out, x)
				}
			}
			c.dev.Exclude = out
		}
	}
	sort.Strings(c.dev.Exclude)
	if err := c.hub.SaveDevice(c.dev); err != nil {
		return err
	}
	if err := a.save(c, fmt.Sprintf("lss: %s %s on %s", cmd, strings.Join(args, ", "), c.dev.Name)); err != nil {
		return err
	}
	return a.syncDevice(c, syncOpts{quiet: true})
}

func (a *App) cmdNew(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("%w: lss new <name>", ErrUsage)
	}
	name := args[0]
	if err := skill.ValidName(name); err != nil {
		return err
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	dir := c.hub.SkillPath(name)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("skill %q already exists", name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body := fmt.Sprintf("---\nname: %s\ndescription: Describe what this skill does and when the agent should use it.\n---\n\n# %s\n\nInstructions for the agent go here.\n", name, name)
	if err := os.WriteFile(filepath.Join(dir, skill.FileName), []byte(body), 0o644); err != nil {
		return err
	}
	c.man.Skills[name] = &hub.SkillInfo{Source: "local", UpdatedAt: now()}
	if err := c.hub.SaveManifest(c.man); err != nil {
		return err
	}
	if err := a.save(c, "lss: new skill "+name); err != nil {
		return err
	}
	a.printf("Created %s\nEdit it, then `lss push`. (With link mode, edits show up in your agents right away.)\n", filepath.Join(dir, skill.FileName))
	return a.syncDevice(c, syncOpts{quiet: true})
}

func names(f []source.Found) string {
	var s []string
	for _, x := range f {
		s = append(s, x.Name)
	}
	return strings.Join(s, ", ")
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func choices(found []source.Found) []choice {
	out := make([]choice, len(found))
	for i, f := range found {
		out[i] = choice{f.Name, trunc(f.Description, 140)}
	}
	return out
}
