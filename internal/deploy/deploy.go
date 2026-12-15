// Package deploy places hub skills into an agent's skills folder.
//
// Modes:
//
//	link  macOS/Linux: symlink. Windows: directory junction (no admin or
//	      Developer Mode needed), falling back to a symlink.
//	copy  a real copy plus a .lss-managed marker file.
//	auto  link, falling back to copy if linking fails.
//
// lss only ever touches entries it manages: links that point into the hub,
// or copies that carry the marker. A skill the user made by hand in
// ~/.claude/skills is never overwritten or deleted.
package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/fsutil"
)

// Marker is written into copied skills so lss can recognise them later.
const Marker = ".lss-managed"

var copySkip = map[string]bool{".git": true, Marker: true}

// Action describes what happened to one skill in one target.
type Action struct {
	Skill  string
	Kind   string // added, updated, unchanged, removed, skipped
	Detail string
}

// Options for Sync.
type Options struct {
	Mode   string // auto | link | copy
	DryRun bool
	Force  bool // replace unmanaged entries that block a skill (backed up first)
	// BackupDir receives unmanaged folders replaced by Force. It must be
	// outside the agent's skills folder, or the agent would load the backup.
	BackupDir string
}

// LinkedFolderError reports an agent skills folder that is itself a link to
// another folder. Another tool (skillshare's symlink mode, for one) owns the
// folder behind it, so lss writes nothing there.
type LinkedFolderError struct{ Dir, Target string }

func (e *LinkedFolderError) Error() string {
	return fmt.Sprintf("%s is a link to %s, probably made by another tool (such as skillshare's symlink mode); "+
		"lss will not write into it. Switch that tool to per-skill links (skillshare: `skillshare target <name> --mode merge`), "+
		"or, if the folder behind the link is yours, point lss at it directly: lss targets path <agent> %s",
		e.Dir, e.Target, e.Target)
}

// CheckFolder returns a *LinkedFolderError if dir is a symlink or junction.
func CheckFolder(dir string) error {
	if t, ok := linkTarget(dir); ok {
		return &LinkedFolderError{Dir: dir, Target: t}
	}
	return nil
}

// Sync makes targetDir contain exactly the wanted skills (by name, from
// hubSkills) among the entries lss manages. It refuses a targetDir that is
// itself a link (see LinkedFolderError).
func Sync(hubSkills, targetDir string, wanted []string, opt Options) ([]Action, error) {
	if opt.Mode == "" {
		opt.Mode = "auto"
	}
	if err := CheckFolder(targetDir); err != nil {
		return nil, err
	}
	hubAbs, err := filepath.Abs(hubSkills)
	if err != nil {
		return nil, err
	}
	if !opt.DryRun {
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return nil, err
		}
	}
	var acts []Action
	want := map[string]bool{}
	for _, name := range wanted {
		want[name] = true
		a, err := place(filepath.Join(hubAbs, name), filepath.Join(targetDir, name), name, hubAbs, opt)
		if err != nil {
			return acts, fmt.Errorf("%s: %w", name, err)
		}
		acts = append(acts, a)
	}
	// prune managed entries that are no longer wanted
	ents, err := os.ReadDir(targetDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return acts, err
	}
	for _, e := range ents {
		name := e.Name()
		if want[name] || strings.HasPrefix(name, ".") {
			continue
		}
		p := filepath.Join(targetDir, name)
		if !Managed(p, hubAbs) {
			continue
		}
		if !opt.DryRun {
			if err := removeEntry(p); err != nil {
				return acts, err
			}
		}
		acts = append(acts, Action{Skill: name, Kind: "removed"})
	}
	sort.SliceStable(acts, func(i, j int) bool { return acts[i].Skill < acts[j].Skill })
	return acts, nil
}

func place(src, dst, name, hubAbs string, opt Options) (Action, error) {
	_, err := os.Lstat(dst)
	exists := err == nil
	if exists && !Managed(dst, hubAbs) {
		if !opt.Force {
			return Action{Skill: name, Kind: "skipped", Detail: "an unmanaged folder with this name already exists (use --force to back it up and replace)"}, nil
		}
		if !opt.DryRun {
			if opt.BackupDir == "" {
				return Action{}, fmt.Errorf("no backup folder set")
			}
			if err := os.MkdirAll(opt.BackupDir, 0o755); err != nil {
				return Action{}, err
			}
			bak := filepath.Join(opt.BackupDir, name)
			if err := os.RemoveAll(bak); err != nil {
				return Action{}, err
			}
			if err := os.Rename(dst, bak); err != nil {
				// different volume: copy, then delete
				if err := fsutil.CopyDir(dst, bak, nil); err != nil {
					return Action{}, err
				}
				if err := os.RemoveAll(dst); err != nil {
					return Action{}, err
				}
			}
		}
		exists = false
	}

	if exists {
		lt, isLink := linkTarget(dst)
		switch {
		case isLink && opt.Mode != "copy" && samePath(lt, src):
			return Action{Skill: name, Kind: "unchanged"}, nil
		case !isLink && opt.Mode != "link":
			// A managed copy. In auto mode keep copying: linking already
			// failed here once, so do not retry on every sync.
			srcHash, err := fsutil.HashDir(src, copySkip)
			if err != nil {
				return Action{}, err
			}
			old, _ := os.ReadFile(filepath.Join(dst, Marker))
			if strings.TrimSpace(string(old)) == srcHash {
				return Action{Skill: name, Kind: "unchanged"}, nil
			}
			if !opt.DryRun {
				if err := writeCopy(src, dst, srcHash); err != nil {
					return Action{}, err
				}
			}
			return Action{Skill: name, Kind: "updated", Detail: "copy"}, nil
		}
		// wrong kind of entry or a link to elsewhere: replace it
		if !opt.DryRun {
			if err := removeEntry(dst); err != nil {
				return Action{}, err
			}
		}
	}

	kind := "added"
	if exists {
		kind = "updated"
	}
	if opt.DryRun {
		return Action{Skill: name, Kind: kind, Detail: opt.Mode}, nil
	}
	if opt.Mode != "copy" {
		how, err := makeLink(src, dst)
		if err == nil {
			return Action{Skill: name, Kind: kind, Detail: how}, nil
		}
		if opt.Mode == "link" {
			return Action{}, err
		}
	}
	h, err := fsutil.HashDir(src, copySkip)
	if err != nil {
		return Action{}, err
	}
	if err := writeCopy(src, dst, h); err != nil {
		return Action{}, err
	}
	return Action{Skill: name, Kind: kind, Detail: "copy"}, nil
}

func writeCopy(src, dst, hash string) error {
	tmp := hidden(dst, "new")
	os.RemoveAll(tmp)
	if err := fsutil.CopyDir(src, tmp, copySkip); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, Marker), []byte(hash+"\n"), 0o644); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		if err := removeEntry(dst); err != nil {
			os.RemoveAll(tmp)
			return err
		}
	}
	return os.Rename(tmp, dst)
}

// Managed reports whether p was created by lss: a link into hubSkills, or a
// folder carrying the marker file.
func Managed(p, hubSkills string) bool {
	if lt, ok := linkTarget(p); ok {
		return within(lt, hubSkills)
	}
	_, err := os.Stat(filepath.Join(p, Marker))
	return err == nil
}

// linkTarget returns where p points if it is a symlink or junction.
func linkTarget(p string) (string, bool) {
	fi, err := os.Lstat(p)
	if err != nil {
		return "", false
	}
	if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
		return "", false
	}
	t, err := os.Readlink(p)
	if err != nil {
		return "", false
	}
	t = strings.TrimPrefix(t, `\??\`) // raw junction form on Windows
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(p), t)
	}
	return filepath.Clean(t), true
}

// removeEntry deletes a link (never following it) or a folder.
func removeEntry(p string) error {
	if _, ok := linkTarget(p); ok {
		return os.Remove(p)
	}
	return os.RemoveAll(p)
}

func within(p, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(p))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if caseInsensitiveFS {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// hidden returns a dot-prefixed sibling of p, so agents never load a
// half-written folder as a skill.
func hidden(p, tag string) string {
	return filepath.Join(filepath.Dir(p), "."+filepath.Base(p)+".lss-"+tag)
}
