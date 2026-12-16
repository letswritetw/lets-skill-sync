package source

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Limits for a zip: skills are small, so anything far larger is a mistake
// or a zip bomb.
const (
	zipMaxFiles = 20000
	zipMaxBytes = 500 << 20 // unpacked
)

// unzip unpacks a zip into a temporary folder. Entries that would land
// outside it, links, and macOS resource forks are left out.
func unzip(file string) (*Fetched, error) {
	r, err := zip.OpenReader(file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, err
		}
		return nil, fmt.Errorf("%s is not a zip file lss can open: %w", filepath.Base(file), err)
	}
	defer r.Close()
	if len(r.File) > zipMaxFiles {
		return nil, fmt.Errorf("%s holds %d files, more than the %d lss accepts", filepath.Base(file), len(r.File), zipMaxFiles)
	}
	tmp, err := os.MkdirTemp("", "lss-zip-")
	if err != nil {
		return nil, err
	}
	var total int64
	for _, f := range r.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		rel := path.Clean("/" + name)[1:]
		if rel == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "../") || strings.Contains(rel, ":") {
			continue // outside the folder, or a drive letter
		}
		top := strings.SplitN(rel, "/", 2)[0]
		if top == "__MACOSX" || path.Base(rel) == ".DS_Store" {
			continue
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsRegular() && !mode.IsDir()) {
			continue
		}
		dst := filepath.Join(tmp, filepath.FromSlash(rel))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				os.RemoveAll(tmp)
				return nil, err
			}
			continue
		}
		total += int64(f.UncompressedSize64)
		if total > zipMaxBytes {
			os.RemoveAll(tmp)
			return nil, fmt.Errorf("%s unpacks to more than %d MB", filepath.Base(file), zipMaxBytes>>20)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			os.RemoveAll(tmp)
			return nil, err
		}
		if err := writeEntry(f, dst, zipMaxBytes); err != nil {
			os.RemoveAll(tmp)
			return nil, err
		}
	}
	return &Fetched{Root: tmp, clean: func() { os.RemoveAll(tmp) }}, nil
}

func writeEntry(f *zip.File, dst string, limit int64) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	perm := os.FileMode(0o644)
	if f.Mode()&0o111 != 0 {
		perm = 0o755
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	// the header's size can lie: stop at the limit whatever it says
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = fmt.Errorf("%s is larger than %d MB unpacked", f.Name, limit>>20)
	}
	return err
}
