package app

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/letswritetw/lets-skill-sync/internal/paths"
	"github.com/letswritetw/lets-skill-sync/internal/schedule"
)

func (a *App) scheduleSpec(every time.Duration, dry bool) (*schedule.Spec, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	home, err := paths.UserHome()
	if err != nil {
		return nil, err
	}
	lh, err := paths.Home()
	if err != nil {
		return nil, err
	}
	var env []string
	for _, k := range []string{"LSS_HOME", "LSS_USER_HOME"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return &schedule.Spec{
		Exe: exe, Every: every, Home: home, LssHome: lh,
		Log:     filepath.Join(lh, "logs", "pull.log"),
		PathEnv: os.Getenv("PATH"), LssEnv: env, GOOS: runtime.GOOS, DryRun: dry,
	}, nil
}

func (a *App) cmdSchedule(args []string) error {
	fs := flag.NewFlagSet("schedule", flag.ContinueOnError)
	every := fs.Duration("every", 30*time.Minute, "how often to pull (e.g. 15m, 1h)")
	dry := fs.Bool("dry-run", false, "show what would be set up")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	sub := "status"
	if len(pos) > 0 {
		sub = pos[0]
	}
	if _, err := a.open(); err != nil {
		return err
	}
	spec, err := a.scheduleSpec(*every, *dry)
	if err != nil {
		return err
	}
	switch sub {
	case "on", "install", "enable":
		how, err := schedule.Install(spec)
		if err != nil {
			return err
		}
		if *dry {
			for p, body := range schedule.Files(spec) {
				a.printf("--- %s\n%s\n", p, body)
			}
			for _, c := range spec.Commands {
				a.printf("$ %s\n", strings.Join(c, " "))
			}
			return nil
		}
		a.printf("Background sync on: `lss pull` every %s via %s.\nLog: %s\n", *every, how, spec.Log)
		return nil
	case "off", "remove", "disable":
		if err := schedule.Remove(spec); err != nil {
			return err
		}
		a.printf("Background sync off.\n")
		return nil
	case "status":
		if schedule.Installed(spec) {
			a.printf("Background sync: on (log: %s)\n", spec.Log)
		} else {
			a.printf("Background sync: off (turn on with `lss schedule on`)\n")
		}
		return nil
	}
	return fmt.Errorf("%w: lss schedule on [--every 30m] | off | status", ErrUsage)
}
