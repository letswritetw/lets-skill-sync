// Command lss installs agent skills once and syncs them to every AI agent
// on every device through a GitHub repository.
package main

// The rsrc_windows_*.syso files give lss.exe its icon and name in Windows.
// Regenerate them after changing packaging/icons/lss.ico:
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --icon ../../packaging/icons/lss.ico --manifest none --product-name "Let's Skills Sync" --file-description "Let's Skills Sync (lss)" --original-filename lss.exe --copyright "MIT License, letswritetw"

import (
	"errors"
	"fmt"
	"os"

	"github.com/letswritetw/lets-skill-sync/internal/app"
)

func main() {
	a := &app.App{Out: os.Stdout, Err: os.Stderr}
	if err := a.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		if errors.Is(err, app.ErrUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}
