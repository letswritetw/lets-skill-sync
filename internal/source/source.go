// Package source parses install sources and fetches skills from them.
package source

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/gitx"
	"github.com/letswritetw/lets-skill-sync/internal/skill"
)

// Source is a parsed install argument.
type Source struct {
	// ID is what sources/<name>.yaml stores: "github.com/owner/repo", a git URL, or an
	// absolute local path.
	ID       string
	CloneURL string // empty for local folders
	Path     string // subfolder inside the repo, forward slashes
	Ref      string // branch or tag; empty = default branch
	Local    bool
	Zip      bool // Local, and ID is a .zip file
}

// Recorded is what the manifest keeps as the skill's source: "local" for a
// folder on this computer, "zip:<file name>" for a zip, else the ID.
func (s Source) Recorded() string {
	switch {
	case s.Zip:
		return "zip:" + filepath.Base(s.ID)
	case s.Local:
		return "local"
	}
	return s.ID
}

// Parse understands:
//
//	owner/repo
//	owner/repo/sub/dir
//	owner/repo@ref  or  owner/repo/sub/dir@ref
//	github.com/owner/repo[/sub/dir]
//	https://github.com/owner/repo[.git]
//	https://github.com/owner/repo/tree/<ref>/<sub/dir>
//	git@host:owner/repo.git, https://gitlab.com/... (any git URL)
//	./local/folder or an absolute path
func Parse(arg string) (Source, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return Source{}, fmt.Errorf("empty source")
	}
	if isLocal(arg) || isZip(arg) {
		abs, err := filepath.Abs(arg)
		if err != nil {
			return Source{}, err
		}
		return Source{ID: abs, Local: true, Zip: isZip(arg)}, nil
	}

	ref := ""
	// "@ref" suffix (not part of git@host:)
	if i := strings.LastIndex(arg, "@"); i > 0 && !strings.HasPrefix(arg, "git@") && !strings.Contains(arg[i:], "/") {
		ref = arg[i+1:]
		arg = arg[:i]
	}

	if strings.HasPrefix(arg, "git@") || strings.HasPrefix(arg, "ssh://") ||
		(strings.Contains(arg, "://") && !isGitHubHTTP(arg)) {
		return Source{ID: arg, CloneURL: arg, Ref: ref}, nil
	}

	s := strings.TrimPrefix(arg, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "www.")
	s = strings.TrimPrefix(s, "github.com/")
	s = strings.Trim(s, "/")
	parts := strings.Split(s, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return Source{}, fmt.Errorf("cannot understand source %q (expected owner/repo, a GitHub URL or a local folder)", arg)
	}
	owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
	rest := parts[2:]
	if len(rest) >= 2 && (rest[0] == "tree" || rest[0] == "blob") {
		if ref == "" {
			ref = rest[1]
		}
		rest = rest[2:]
	}
	sub := strings.Join(rest, "/")
	sub = strings.TrimSuffix(sub, "/SKILL.md")
	if sub == "SKILL.md" {
		sub = ""
	}
	return Source{
		ID:       "github.com/" + owner + "/" + repo,
		CloneURL: "https://github.com/" + owner + "/" + repo + ".git",
		Path:     sub,
		Ref:      ref,
	}, nil
}

func isGitHubHTTP(s string) bool {
	return strings.HasPrefix(s, "https://github.com/") || strings.HasPrefix(s, "http://github.com/") ||
		strings.HasPrefix(s, "https://www.github.com/")
}

// isZip is true for a path ending in .zip that is a file on this computer
// (a missing one too, when it is clearly a path, so the error says so).
func isZip(s string) bool {
	if !strings.EqualFold(filepath.Ext(s), ".zip") {
		return false
	}
	if fi, err := os.Stat(s); err == nil {
		return !fi.IsDir()
	}
	return isLocal(s)
}

func isLocal(s string) bool {
	if strings.HasPrefix(s, ".") || strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~") || filepath.IsAbs(s) {
		return true
	}
	if len(s) >= 2 && s[1] == ':' { // C:\...
		return true
	}
	if fi, err := os.Stat(s); err == nil && fi.IsDir() {
		return true
	}
	return false
}

// FromManifest rebuilds a Source from what sources/<name>.yaml stored.
func FromManifest(id, path, ref string) Source {
	if strings.HasPrefix(id, "github.com/") {
		return Source{ID: id, CloneURL: "https://" + id + ".git", Path: path, Ref: ref}
	}
	if filepath.IsAbs(id) {
		return Source{ID: id, Local: true, Path: path}
	}
	return Source{ID: id, CloneURL: id, Path: path, Ref: ref}
}

// Fetched is a checked-out source ready to copy skills from.
type Fetched struct {
	Root   string // folder to search (repo root + Path)
	Commit string
	clean  func()
}

// Close removes the temporary checkout.
func (f *Fetched) Close() {
	if f.clean != nil {
		f.clean()
	}
}

// Fetch clones the source into a temporary folder (shallow) or, for a local
// source, points at it directly.
func Fetch(s Source) (*Fetched, error) {
	if s.Zip {
		return unzip(s.ID)
	}
	if s.Local {
		root := filepath.Join(s.ID, filepath.FromSlash(s.Path))
		if _, err := os.Stat(root); err != nil {
			return nil, err
		}
		return &Fetched{Root: root}, nil
	}
	if err := gitx.Available(); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "lss-src-")
	if err != nil {
		return nil, err
	}
	clean := func() { os.RemoveAll(tmp) }
	args := []string{"clone", "--depth", "1", "--quiet"}
	if s.Ref != "" {
		args = append(args, "--branch", s.Ref)
	}
	args = append(args, s.CloneURL, tmp)
	if _, err := gitx.Run("", args...); err != nil {
		clean()
		return nil, err
	}
	commit, err := gitx.Run(tmp, "rev-parse", "HEAD")
	if err != nil {
		clean()
		return nil, err
	}
	root := filepath.Join(tmp, filepath.FromSlash(s.Path))
	if _, err := os.Stat(root); err != nil {
		clean()
		return nil, fmt.Errorf("path %q not found in %s", s.Path, s.ID)
	}
	return &Fetched{Root: root, Commit: commit, clean: clean}, nil
}

// Found is one skill discovered inside a fetched source.
type Found struct {
	Name        string // valid skill name
	Dir         string // absolute folder
	RelPath     string // path relative to the repo root (for sources/<name>.yaml)
	Description string
}

// Discover finds skill folders (folders containing SKILL.md) under root.
// basePath is root's path inside the repo, used to build RelPath.
func Discover(root, basePath string) ([]Found, error) {
	var out []Found
	add := func(dir string) error {
		meta, err := skill.ReadMeta(dir)
		if err != nil {
			return err
		}
		name := meta.Name
		if skill.ValidName(name) != nil {
			name = skill.NormalizeName(filepath.Base(dir))
		}
		rel, _ := filepath.Rel(root, dir)
		rp := strings.Trim(pathJoin(basePath, filepath.ToSlash(rel)), "/")
		out = append(out, Found{Name: name, Dir: dir, RelPath: rp, Description: meta.Description})
		return nil
	}
	if _, err := os.Stat(filepath.Join(root, skill.FileName)); err == nil {
		return out, add(root)
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		n := d.Name()
		if p != root && (strings.HasPrefix(n, ".") || n == "node_modules" || n == "vendor") {
			return filepath.SkipDir
		}
		depth := strings.Count(strings.TrimPrefix(p, root), string(filepath.Separator))
		if depth > 6 {
			return filepath.SkipDir
		}
		if _, err := os.Stat(filepath.Join(p, skill.FileName)); err == nil {
			if err := add(p); err != nil {
				return err
			}
			return filepath.SkipDir // skills do not nest
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}

func pathJoin(a, b string) string {
	if b == "." || b == "" {
		return a
	}
	if a == "" {
		return b
	}
	return a + "/" + b
}
