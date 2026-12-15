//go:build !windows

package deploy

import (
	"os"
	"runtime"
)

var caseInsensitiveFS = runtime.GOOS == "darwin"

func makeLink(src, dst string) (string, error) {
	if err := os.Symlink(src, dst); err != nil {
		return "", err
	}
	return "symlink", nil
}
