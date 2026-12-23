package fsutil

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LinkTarget returns where p points if it is a symlink or a Windows junction.
// Go reports a junction as an irregular file, not as a symlink.
func LinkTarget(p string) (string, bool) {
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

// RealPath is filepath.EvalSymlinks that also follows p when it is a Windows
// junction, which EvalSymlinks returns as is. Walking an unresolved junction
// yields a single "file" that cannot be read ("Incorrect function").
func RealPath(p string) (string, error) {
	cur := p
	for i := 0; i < 40; i++ {
		real, err := filepath.EvalSymlinks(cur)
		if err != nil {
			return "", err
		}
		t, ok := LinkTarget(real)
		if !ok {
			return real, nil
		}
		cur = t
	}
	return "", fmt.Errorf("%s: too many links", p)
}
