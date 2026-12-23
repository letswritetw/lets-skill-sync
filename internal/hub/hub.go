// Package hub reads and writes the sync repository layout:
//
//	hub/
//	  lss.yaml              hub format version (rarely changes)
//	  skills/<name>/...     the skill files themselves (source of truth)
//	  sources/<name>.yaml   where each skill came from (one file per skill)
//	  devices/<id>.yaml     one file per device: OS, enabled targets, excludes
//	  .gitattributes        keeps line endings stable across OSes
//
// Everything that changes is split into one file per skill or per device,
// so two machines installing different skills, or changing their own
// settings, at the same time never produce a git conflict.
package hub

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	ManifestFile = "lss.yaml"
	SkillsDir    = "skills"
	SourcesDir   = "sources"
	DevicesDir   = "devices"
)

// Manifest is lss.yaml plus every sources/<name>.yaml, loaded together.
type Manifest struct {
	Version int `yaml:"version"`
	// Targets lists the agents a project hub deploys to (project mode only).
	Targets []string `yaml:"targets,omitempty"`
	// AutoUpdate names the one device that refreshes skills from their
	// sources on its background pulls, so two devices never race.
	AutoUpdate *AutoUpdate           `yaml:"auto_update,omitempty"`
	Skills     map[string]*SkillInfo `yaml:"-"`
}

// AutoUpdate is the hub-wide automatic update setting.
type AutoUpdate struct {
	Device string `yaml:"device" json:"device"` // device id
	Every  string `yaml:"every" json:"every"`   // Go duration, e.g. 24h
}

// SkillInfo records where a skill came from so `lss update` can refresh it.
type SkillInfo struct {
	// Source is "github.com/owner/repo", any git URL, or "local" for a skill
	// written directly in the hub.
	Source      string `yaml:"source"`
	Path        string `yaml:"path,omitempty"`   // subfolder inside the source repo
	Ref         string `yaml:"ref,omitempty"`    // branch/tag requested ("" = default branch)
	Commit      string `yaml:"commit,omitempty"` // commit last installed
	Description string `yaml:"description,omitempty"`
	Pinned      bool   `yaml:"pinned,omitempty"` // update skips pinned skills
	UpdatedAt   string `yaml:"updated_at,omitempty"`
	// Targets limits which agents receive this skill (empty = all enabled).
	Targets []string `yaml:"targets,omitempty"`
}

// Device is devices/<id>.yaml.
type Device struct {
	ID       string                   `yaml:"id" json:"id"`
	Name     string                   `yaml:"name" json:"name"`
	OS       string                   `yaml:"os" json:"os"`
	Arch     string                   `yaml:"arch,omitempty" json:"arch,omitempty"`
	Mode     string                   `yaml:"mode,omitempty" json:"mode,omitempty"` // auto | link | copy
	Targets  map[string]*DeviceTarget `yaml:"targets" json:"targets"`
	Exclude  []string                 `yaml:"exclude,omitempty" json:"exclude,omitempty"` // skills not deployed here
	AutoPush bool                     `yaml:"auto_push,omitempty" json:"auto_push,omitempty"`
}

// DeviceTarget is one agent's setting on one device.
type DeviceTarget struct {
	Enabled bool   `yaml:"enabled" json:"enabled"`
	Path    string `yaml:"path,omitempty" json:"path,omitempty"` // portable override of the skills folder
	Mode    string `yaml:"mode,omitempty" json:"mode,omitempty"` // override of Device.Mode
}

// Hub is an opened hub directory.
type Hub struct {
	Dir string
}

func (h Hub) SkillsPath() string        { return filepath.Join(h.Dir, SkillsDir) }
func (h Hub) SkillPath(n string) string { return filepath.Join(h.Dir, SkillsDir, n) }
func (h Hub) DevicePath(id string) string {
	return filepath.Join(h.Dir, DevicesDir, id+".yaml")
}

// Exists reports whether dir looks like an initialised hub.
func (h Hub) Exists() bool {
	_, err := os.Stat(filepath.Join(h.Dir, ManifestFile))
	return err == nil
}

// Scaffold creates the hub layout if missing. It never overwrites files.
func (h Hub) Scaffold() error {
	for _, d := range []string{h.SkillsPath(), filepath.Join(h.Dir, SourcesDir), filepath.Join(h.Dir, DevicesDir)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		keep := filepath.Join(d, ".gitkeep")
		if _, err := os.Stat(keep); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(keep, nil, 0o644); err != nil {
				return err
			}
		}
	}
	files := map[string]string{
		".gitattributes": "# Written by lss: identical bytes on macOS, Linux and Windows.\n" +
			"* text=auto eol=lf\n*.png binary\n*.jpg binary\n*.jpeg binary\n*.gif binary\n*.pdf binary\n*.zip binary\n" +
			"*.ps1 text eol=crlf\n*.bat text eol=crlf\n*.cmd text eol=crlf\n",
		"README.md": "# My skills hub\n\nManaged by [lets-skill-sync](https://github.com/letswritetw/lets-skill-sync).\n\n" +
			"- `skills/` — skill folders (each has a SKILL.md)\n- `sources/` — where each skill came from\n- `devices/` — per-device settings\n",
	}
	for name, body := range files {
		p := filepath.Join(h.Dir, name)
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				return err
			}
		}
	}
	if !h.Exists() {
		return h.SaveManifest(&Manifest{Version: 1, Skills: map[string]*SkillInfo{}})
	}
	return nil
}

// ScaffoldProject creates a project hub (.lss/ inside a code repo).
func (h Hub) ScaffoldProject(targets []string) error {
	for _, d := range []string{h.SkillsPath(), filepath.Join(h.Dir, SourcesDir)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return h.SaveManifest(&Manifest{Version: 1, Targets: targets, Skills: map[string]*SkillInfo{}})
}

// LoadManifest reads lss.yaml and sources/*.yaml.
func (h Hub) LoadManifest() (*Manifest, error) {
	m := &Manifest{}
	if err := readYAML(filepath.Join(h.Dir, ManifestFile), m); err != nil {
		return nil, err
	}
	if m.Version == 0 {
		m.Version = 1
	}
	m.Skills = map[string]*SkillInfo{}
	ents, err := os.ReadDir(filepath.Join(h.Dir, SourcesDir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || filepath.Ext(n) != ".yaml" {
			continue
		}
		info := &SkillInfo{}
		if err := readYAML(filepath.Join(h.Dir, SourcesDir, n), info); err != nil {
			return nil, err
		}
		m.Skills[strings.TrimSuffix(n, ".yaml")] = info
	}
	return m, nil
}

// SaveManifest writes lss.yaml and one sources/<name>.yaml per skill,
// deleting files of skills no longer present. Unchanged files are not
// rewritten, so git sees only real changes.
func (h Hub) SaveManifest(m *Manifest) error {
	if m.Version == 0 {
		m.Version = 1
	}
	if err := writeYAMLIfChanged(filepath.Join(h.Dir, ManifestFile), m); err != nil {
		return err
	}
	dir := filepath.Join(h.Dir, SourcesDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, info := range m.Skills {
		if err := writeYAMLIfChanged(filepath.Join(dir, name+".yaml"), info); err != nil {
			return err
		}
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		n := e.Name()
		if filepath.Ext(n) == ".yaml" && m.Skills[strings.TrimSuffix(n, ".yaml")] == nil {
			if err := os.Remove(filepath.Join(dir, n)); err != nil {
				return err
			}
		}
	}
	return nil
}

// LoadDevice reads devices/<id>.yaml; ok is false when it does not exist.
func (h Hub) LoadDevice(id string) (*Device, bool, error) {
	d := &Device{}
	err := readYAML(h.DevicePath(id), d)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if d.Targets == nil {
		d.Targets = map[string]*DeviceTarget{}
	}
	return d, true, nil
}

// SaveDevice writes devices/<id>.yaml.
func (h Hub) SaveDevice(d *Device) error {
	if err := os.MkdirAll(filepath.Join(h.Dir, DevicesDir), 0o755); err != nil {
		return err
	}
	return writeYAMLIfChanged(h.DevicePath(d.ID), d)
}

// Devices lists every device registered in the hub.
func (h Hub) Devices() ([]*Device, error) {
	ents, err := os.ReadDir(filepath.Join(h.Dir, DevicesDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Device
	for _, e := range ents {
		if e.IsDir() || filepath.Ext(e.Name()) != ".yaml" {
			continue
		}
		d := &Device{}
		if err := readYAML(filepath.Join(h.Dir, DevicesDir, e.Name()), d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// SkillNames lists the skill folders present in hub/skills.
func (h Hub) SkillNames() ([]string, error) {
	ents, err := os.ReadDir(h.SkillsPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(h.SkillsPath(), e.Name(), "SKILL.md")); err == nil {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// DecodeInfo parses the contents of a sources/<name>.yaml.
func DecodeInfo(b []byte) (*SkillInfo, error) {
	info := &SkillInfo{}
	return info, yaml.Unmarshal(b, info)
}

// EncodeInfo is the reverse of DecodeInfo, as SaveManifest writes it.
func EncodeInfo(info *SkillInfo) ([]byte, error) { return yaml.Marshal(info) }

func readYAML(p string, v any) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	return nil
}

func writeYAMLIfChanged(p string, v any) error {
	b, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, b) {
		return nil
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
