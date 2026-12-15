//go:build windows

package deploy

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

var caseInsensitiveFS = true

// makeLink creates a directory junction (works without admin rights or
// Developer Mode), falling back to a directory symlink.
func makeLink(src, dst string) (string, error) {
	out, err := exec.Command("cmd", "/c", "mklink", "/J", dst, src).CombinedOutput()
	if err == nil {
		return "junction", nil
	}
	if serr := os.Symlink(src, dst); serr == nil {
		return "symlink", nil
	}
	return "", fmt.Errorf("mklink /J failed: %v: %s", err, strings.TrimSpace(string(out)))
}
