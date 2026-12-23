// Package fsutil copies and hashes folders.
package fsutil

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// CopyDir copies src into dst (dst must not exist). Entries whose base name
// is in skip are left out. Symlinks inside src are copied as the files they
// point to, so the copy works on every OS. src itself may be a link.
func CopyDir(src, dst string, skip map[string]bool) error {
	src, err := RealPath(src)
	if err != nil {
		return err
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if rel != "." && skip[d.Name()] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		fi, err := os.Stat(p) // follow links
		if err != nil {
			return err
		}
		if fi.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(p, target, fi.Mode().Perm())
	})
}

func copyFile(src, dst string, perm fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm|0o200)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// HashDir returns a stable hash of a folder's file names and contents.
// Entries in skip are ignored. CRLF is normalised to LF so a checkout on
// Windows hashes the same as one on macOS.
func HashDir(dir string, skip map[string]bool) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != dir && skip[d.Name()] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil {
			return "", err
		}
		io.WriteString(h, f+"\x00")
		h.Write([]byte(strings.ReplaceAll(string(b), "\r\n", "\n")))
		io.WriteString(h, "\x00")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ReplaceDir atomically-ish swaps dst for a fresh copy of src.
func ReplaceDir(src, dst string, skip map[string]bool) error {
	tmp := filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+".lss-new")
	os.RemoveAll(tmp)
	if err := CopyDir(src, tmp, skip); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	old := filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+".lss-old")
	os.RemoveAll(old)
	if _, err := os.Lstat(dst); err == nil {
		if err := os.Rename(dst, old); err != nil {
			os.RemoveAll(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Rename(old, dst)
		return err
	}
	return os.RemoveAll(old)
}

// Diff is how two folders differ, by slash-separated relative file path.
type Diff struct {
	Changed []string `json:"changed,omitempty"` // in both, different content (CRLF ignored)
	OnlyA   []string `json:"only_a,omitempty"`
	OnlyB   []string `json:"only_b,omitempty"`
}

// Empty reports whether the two folders hold the same files.
func (d Diff) Empty() bool { return len(d.Changed)+len(d.OnlyA)+len(d.OnlyB) == 0 }

// DiffDirs compares the files of a and b, leaving out entries whose base
// name is in skip.
func DiffDirs(a, b string, skip map[string]bool) (Diff, error) {
	read := func(dir string) (map[string]string, error) {
		m := map[string]string{}
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if p != dir && skip[d.Name()] {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			bs, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			m[filepath.ToSlash(rel)] = strings.ReplaceAll(string(bs), "\r\n", "\n")
			return nil
		})
		return m, err
	}
	ma, err := read(a)
	if err != nil {
		return Diff{}, err
	}
	mb, err := read(b)
	if err != nil {
		return Diff{}, err
	}
	var d Diff
	for f, ca := range ma {
		cb, ok := mb[f]
		switch {
		case !ok:
			d.OnlyA = append(d.OnlyA, f)
		case ca != cb:
			d.Changed = append(d.Changed, f)
		}
	}
	for f := range mb {
		if _, ok := ma[f]; !ok {
			d.OnlyB = append(d.OnlyB, f)
		}
	}
	sort.Strings(d.Changed)
	sort.Strings(d.OnlyA)
	sort.Strings(d.OnlyB)
	return d, nil
}
