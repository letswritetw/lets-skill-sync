package app

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/letswritetw/lets-skill-sync/internal/hub"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
	"github.com/letswritetw/lets-skill-sync/internal/target"
)

// Project mode keeps skills inside a code repository:
//
//	<repo>/.lss/lss.yaml            which agents get the skills
//	<repo>/.lss/skills/<name>/      the skills
//	<repo>/.lss/sources/<name>.yaml where they came from
//
// `lss sync -p` copies them into the project folders the agents read
// (.claude/skills, .agents/skills, ...). Copies, not links, so they can be
// committed and work for teammates who never install lss, on any OS.
// lss never commits in project mode: the repo's history is yours.

const projectDir = ".lss"

// projectOK lists the commands that understand -p.
var projectOK = map[string]bool{
	"init": true, "install": true, "add": true, "i": true, "update": true, "up": true,
	"remove": true, "rm": true, "uninstall": true, "list": true, "ls": true, "sync": true,
	"new": true, "pin": true, "unpin": true, "audit": true, "targets": true, "target": true,
	"status": true, "st": true, "help": true, "ui": true,
}

// findProject walks up from the working directory to the folder holding
// .lss/lss.yaml.
func findProject() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	home, _ := paths.UserHome()
	for {
		if dir != home {
			if _, err := os.Stat(filepath.Join(dir, projectDir, hub.ManifestFile)); err == nil {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no project skills here; run `lss init -p` in your repo's root folder")
		}
		dir = parent
	}
}

func openProject() (*ctx, error) {
	root, err := findProject()
	if err != nil {
		return nil, err
	}
	h := hub.Hub{Dir: filepath.Join(root, projectDir)}
	m, err := h.LoadManifest()
	if err != nil {
		return nil, err
	}
	dev := &hub.Device{ID: "project", Name: filepath.Base(root), Mode: "copy", Targets: map[string]*hub.DeviceTarget{}}
	for _, name := range m.Targets {
		t, ok := target.Get(name)
		if !ok {
			return nil, fmt.Errorf("%s: unknown target %q", filepath.Join(projectDir, hub.ManifestFile), name)
		}
		dev.Targets[name] = &hub.DeviceTarget{Enabled: true, Path: filepath.Join(root, filepath.FromSlash(t.Project))}
	}
	return &ctx{hub: h, man: m, dev: dev, state: &localState{}, hasDev: true, project: root}, nil
}

func (a *App) initProject(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	targets := fs.String("target", "claude,agents", "agents that read the project's skills (comma-separated)")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if home, _ := paths.UserHome(); root == home {
		return errors.New("run `lss init -p` inside a project folder, not your home folder")
	}
	list := splitList(*targets)
	for _, t := range list {
		if _, ok := target.Get(t); !ok {
			return fmt.Errorf("%w: unknown target %q (known: %s)", ErrUsage, t, strings.Join(target.Names(), ", "))
		}
	}
	h := hub.Hub{Dir: filepath.Join(root, projectDir)}
	if h.Exists() {
		a.printf("Project skills already set up in %s\n", h.Dir)
	} else {
		if err := h.ScaffoldProject(list); err != nil {
			return err
		}
		a.printf("Created %s — add skills with `lss install -p <source>`, then commit the repo.\n", h.Dir)
	}
	c, err := openProject()
	if err != nil {
		return err
	}
	return a.syncDevice(c, syncOpts{quiet: true})
}

// projectTargets handles `lss targets -p ...`.
func (a *App) projectTargets(c *ctx, sub string, args []string) error {
	switch sub {
	case "list", "ls":
		a.printf("Project %s\n\n", c.project)
		for _, t := range target.Builtin {
			mark := "  "
			if contains(c.man.Targets, t.Name) {
				mark = "✓ "
			}
			a.printf("%s%-12s %-40s %s\n", mark, t.Name, t.Label, t.Project)
		}
		return nil
	case "enable", "disable":
		for _, n := range args {
			if _, ok := target.Get(n); !ok {
				return fmt.Errorf("unknown target %q", n)
			}
			var out []string
			for _, x := range c.man.Targets {
				if x != n {
					out = append(out, x)
				}
			}
			if sub == "enable" {
				out = append(out, n)
			}
			c.man.Targets = out
		}
		if err := c.hub.SaveManifest(c.man); err != nil {
			return err
		}
		nc, err := openProject()
		if err != nil {
			return err
		}
		return a.syncDevice(nc, syncOpts{quiet: true})
	}
	return fmt.Errorf("%w: lss targets -p [list|enable|disable]", ErrUsage)
}
