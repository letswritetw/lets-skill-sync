package app

import (
	"flag"
	"fmt"
	"sort"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/fsutil"
	"github.com/letswritetw/lets-skill-sync/internal/hub"
	"github.com/letswritetw/lets-skill-sync/internal/source"
)

// orphans are skill folders in the hub with no record of their source, as
// an install that failed halfway (before v0.3.3) left behind.
func orphans(c *ctx) []string {
	names, _ := c.hub.SkillNames()
	var out []string
	for _, n := range names {
		if c.man.Skills[n] == nil {
			out = append(out, n)
		}
	}
	return out
}

// cmdReattach finds where orphaned skills came from and records it, so they
// can be updated again. Without a source it looks in every source already
// in use; with one it looks only there.
func (a *App) cmdReattach(args []string) error {
	fs := flag.NewFlagSet("reattach", flag.ContinueOnError)
	allowRisky := fs.Bool("allow-risky", false, "take a source's version even with high-risk audit findings")
	noSync := fs.Bool("no-sync", false, "do not deploy afterwards")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("%w: lss reattach [source]", ErrUsage)
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	lost := orphans(c)
	if len(lost) == 0 {
		a.printf("Every skill in the hub knows its source.\n")
		return nil
	}
	left := map[string]bool{}
	for _, n := range lost {
		left[n] = true
	}

	var cands []source.Source
	if len(pos) == 1 {
		src, err := source.Parse(pos[0])
		if err != nil {
			return err
		}
		cands = append(cands, src)
	} else {
		seen := map[string]bool{}
		for _, info := range c.man.Skills {
			if info.Source == "local" || strings.HasPrefix(info.Source, "zip:") || seen[info.Source+"@"+info.Ref] {
				continue
			}
			seen[info.Source+"@"+info.Ref] = true
			cands = append(cands, source.FromManifest(info.Source, "", info.Ref))
		}
		sort.Slice(cands, func(i, j int) bool { return cands[i].ID < cands[j].ID })
		if len(cands) == 0 {
			return zh(fmt.Errorf("%w: no source to look in; give the one these skills came from", ErrUsage), "目前沒有其他來源可以比對，請貼上這些 skill 原本的位置（GitHub 網址、owner/repo 或 zip 檔）。")
		}
	}

	var done []string
	var failed []failure
	for _, src := range cands {
		if len(left) == 0 {
			break
		}
		a.step("fetch")
		a.printf("Looking in %s ...\n", src.ID)
		f, err := source.Fetch(src)
		if err != nil {
			if len(pos) == 1 {
				return zh(err, "打不開或下載不了 %s，請確認位置正確。", pos[0])
			}
			a.printf("  skipped  %s: %s\n", src.ID, firstLine(err.Error()))
			continue
		}
		found, err := source.Discover(f.Root, src.Path)
		if err != nil {
			f.Close()
			return err
		}
		for _, fd := range found {
			if !left[fd.Name] {
				continue
			}
			delete(left, fd.Name)
			a.step("scan")
			theirs, err := fsutil.HashDir(fd.Dir, hubSkip)
			if err != nil {
				f.Close()
				return err
			}
			ours, _ := fsutil.HashDir(c.hub.SkillPath(fd.Name), hubSkip)
			if theirs != ours {
				// the hub holds another version: take the source's, checked
				if err := a.checkSkill(fd.Name, fd.Dir, "", *allowRisky); err != nil {
					failed = append(failed, failureOf(fd.Name, err))
					continue
				}
				if err := fsutil.ReplaceDir(fd.Dir, c.hub.SkillPath(fd.Name), hubSkip); err != nil {
					f.Close()
					return err
				}
			}
			info := &hub.SkillInfo{Source: src.Recorded(), Ref: src.Ref, Commit: f.Commit, Description: trunc(fd.Description, 200), UpdatedAt: now()}
			if !src.Local {
				info.Path = fd.RelPath
			}
			c.man.Skills[fd.Name] = info
			done = append(done, fd.Name)
			a.printf("  reattached %s → %s\n", fd.Name, info.Source)
		}
		f.Close()
	}
	where := "the sources in use"
	whereZh := "你裝過的來源"
	if len(pos) == 1 {
		where, whereZh = pos[0], " "+pos[0]+" "
	}
	var rest []string
	for n := range left {
		rest = append(rest, n)
	}
	sort.Strings(rest)
	for _, n := range rest {
		failed = append(failed, failure{Skill: n, Why: "not found in " + where, Zh: fmt.Sprintf("在%s裡找不到同名的 skill。", whereZh)})
		a.printf("  not found  %s\n", n)
	}
	sort.Strings(done)
	a.note(func(r *report) { r.Reattached = done; r.Failed = failed })

	result := func() error {
		switch {
		case len(failed) == 0:
			return nil
		case len(done) == 0:
			return zh(fmt.Errorf("no skill reattached"), "一個都沒有接回來源，原因列在下面。可以貼上這些 skill 原本的位置再試一次。")
		}
		return zh(fmt.Errorf("%d of %d skills not reattached", len(failed), len(lost)), "接回了 %d 個，還有 %d 個沒有接回，原因列在下面。", len(done), len(failed))
	}
	if len(done) == 0 {
		return result()
	}
	a.step("hub")
	if err := c.hub.SaveManifest(c.man); err != nil {
		return err
	}
	if err := a.save(c, "lss: reattach "+strings.Join(done, ", ")); err != nil {
		return err
	}
	if !*noSync {
		a.step("deploy")
		if err := a.syncDevice(c, syncOpts{quiet: true}); err != nil {
			return err
		}
	}
	return result()
}
