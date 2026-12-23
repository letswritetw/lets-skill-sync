package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/letswritetw/lets-skill-sync/internal/gitx"
	"github.com/letswritetw/lets-skill-sync/internal/hub"
)

// mergeUpdates merges upstream after a rebase onto it hit a conflict. Two
// devices that updated (or installed) the same skill from the same source
// always conflict, if only over updated_at; those are settled here. A merge
// keeps both devices' commits, so the version not taken stays in the history.
//
// Anything else is a real choice: the merge is undone and the paths that need
// a person are returned.
func (a *App) mergeUpdates(c *ctx, upstream string) (unresolved []string, err error) {
	dir := c.hub.Dir
	base, err := gitx.Run(dir, "merge-base", "HEAD", upstream)
	if err != nil {
		return nil, err
	}
	if err := gitx.EnsureIdentity(dir, c.dev.Name); err != nil {
		return nil, err
	}
	done := false
	defer func() {
		if !done {
			gitx.Run(dir, "merge", "--abort")
		}
	}()
	_, mergeErr := gitx.Run(dir, "merge", "--no-commit", "--no-ff", upstream)
	out, err := gitx.Run(dir, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, err
	}
	conflicts := strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
	if mergeErr != nil && len(conflicts) == 0 {
		return nil, mergeErr // it did not start, for example
	}

	bySkill := map[string][]string{}
	for _, p := range conflicts {
		n := skillOfPath(p)
		if n == "" {
			unresolved = append(unresolved, p)
			continue
		}
		bySkill[n] = append(bySkill[n], p)
	}
	names := make([]string, 0, len(bySkill))
	for n := range bySkill {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		ok, err := settleSkill(dir, base, upstream, n, bySkill[n])
		if err != nil {
			return nil, err
		}
		if !ok {
			unresolved = append(unresolved, bySkill[n]...)
		}
	}
	if len(unresolved) > 0 {
		sort.Strings(unresolved)
		return unresolved, nil
	}
	if _, err := gitx.Run(dir, "commit", "-q", "-m", "lss: merge updates from another device\n\nlss-device: "+c.dev.ID); err != nil {
		return nil, err
	}
	done = true
	if len(names) > 0 {
		a.printf("Also updated on another device, merged automatically: %s\n", strings.Join(names, ", "))
	}
	return nil, nil
}

// skillOfPath returns the skill a hub path belongs to, or "".
func skillOfPath(p string) string {
	parts := strings.Split(p, "/")
	switch {
	case len(parts) > 2 && parts[0] == hub.SkillsDir:
		return parts[1]
	case len(parts) == 2 && parts[0] == hub.SourcesDir && strings.HasSuffix(parts[1], ".yaml"):
		return strings.TrimSuffix(parts[1], ".yaml")
	}
	return ""
}

// settleSkill resolves one skill's conflicts during a merge. It reports false
// when they are not simply two updates from the same source.
func settleSkill(dir, base, upstream, name string, conflicts []string) (bool, error) {
	srcFile := hub.SourcesDir + "/" + name + ".yaml"
	files := hub.SkillsDir + "/" + name
	if !slices.Contains(conflicts, srcFile) {
		return false, nil // only the files differ: someone edited them
	}
	ours, theirs := infoAt(dir, "HEAD", srcFile), infoAt(dir, upstream, srcFile)
	if ours == nil || theirs == nil {
		return false, nil // removed on one device
	}
	if ours.Source != theirs.Source || ours.Path != theirs.Path || ours.Ref != theirs.Ref {
		return false, nil
	}
	old := infoAt(dir, base, srcFile)
	if old == nil {
		old = &hub.SkillInfo{}
	}
	targets, ok := merge3(old.Targets, ours.Targets, theirs.Targets, slices.Equal[[]string])
	if !ok {
		return false, nil
	}
	pinned, _ := merge3(old.Pinned, ours.Pinned, theirs.Pinned, func(a, b bool) bool { return a == b })

	useOurs := laterTime(ours.UpdatedAt, theirs.UpdatedAt)
	if !old.Pinned && ours.Pinned != theirs.Pinned {
		useOurs = ours.Pinned // a new pin means: stay at this version
	}
	side, other, info := upstream, "HEAD", *theirs
	if useOurs {
		side, other, info = "HEAD", upstream, *ours
	}
	info.Targets, info.Pinned = targets, pinned

	if ours.Commit != theirs.Commit {
		// two versions: take one whole, never a mix of both
		if edited, err := editedByHand(dir, base, other, files, srcFile); err != nil || edited {
			return false, err
		}
		if _, err := gitx.Run(dir, "rev-parse", "--verify", "--quiet", side+":"+files); err != nil {
			return false, nil
		}
		if _, err := gitx.Run(dir, "rm", "-rfq", "--ignore-unmatch", "--", files); err != nil {
			return false, err
		}
		if _, err := gitx.Run(dir, "checkout", side, "--", files); err != nil {
			return false, err
		}
	} else if len(conflicts) > 1 {
		return false, nil // same version, different files: edited by hand
	}
	b, err := hub.EncodeInfo(&info)
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(srcFile)), b, 0o644); err != nil {
		return false, err
	}
	_, err = gitx.Run(dir, "add", "--", srcFile)
	return err == nil, err
}

// editedByHand reports whether side's latest change to a skill's files since
// base came without a change to its source record, which an install or update
// always makes.
func editedByHand(dir, base, side, files, srcFile string) (bool, error) {
	last, err := gitx.Run(dir, "log", "-1", "--format=%H", base+".."+side, "--", files)
	if err != nil || last == "" {
		return false, err
	}
	out, err := gitx.Run(dir, "show", "-m", "--first-parent", "--name-only", "--format=", last, "--", srcFile)
	return out == "", err
}

func infoAt(dir, rev, file string) *hub.SkillInfo {
	out, err := gitx.Run(dir, "show", rev+":"+file)
	if err != nil {
		return nil
	}
	info, err := hub.DecodeInfo([]byte(out))
	if err != nil {
		return nil
	}
	return info
}

// merge3 merges one setting; ok is false when both sides changed it
// differently.
func merge3[T any](base, ours, theirs T, eq func(a, b T) bool) (v T, ok bool) {
	switch {
	case eq(ours, theirs), eq(theirs, base):
		return ours, true
	case eq(ours, base):
		return theirs, true
	}
	return ours, false
}

func laterTime(a, b string) bool {
	ta, erra := time.Parse(time.RFC3339, a)
	tb, errb := time.Parse(time.RFC3339, b)
	if erra != nil || errb != nil {
		return erra == nil
	}
	return ta.After(tb)
}

// conflictError explains a conflict only a person can settle.
func conflictError(dir, upstream string, files []string) error {
	var what []string
	for _, f := range files {
		n := skillOfPath(f)
		if n == "" {
			n = f
		}
		if !slices.Contains(what, n) {
			what = append(what, n)
		}
	}
	return zh(fmt.Errorf("another device changed the same files; your hub was left unchanged:\n  %s\n"+
		"Resolve it by hand in %s (git merge %s, fix, git add -A, git commit), then run lss push.",
		strings.Join(files, "\n  "), dir, upstream),
		"兩台電腦改了同樣的內容，lss 沒辦法替你決定要留哪一份，所以這台的 hub 沒有變動。有衝突的是：%s。請到 %s 手動合併（git merge %s，改好後 git add -A、git commit），再推送一次。",
		strings.Join(what, "、"), dir, upstream)
}
