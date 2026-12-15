// Command lss installs agent skills once and syncs them to every AI agent
// on every device through a GitHub repository.
package main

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
