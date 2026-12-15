// Package skill reads SKILL.md metadata and checks that a skill can be
// stored in git and checked out on macOS, Linux and Windows alike.
package skill

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// FileName is the entry file every skill directory must contain.
const FileName = "SKILL.md"

// Meta is the subset of SKILL.md frontmatter lss cares about.
type Meta struct {
	Name        string
	Description string
}

// ReadMeta parses the YAML frontmatter of dir/SKILL.md.
func ReadMeta(dir string) (Meta, error) {
	f, err := os.Open(filepath.Join(dir, FileName))
	if err != nil {
		return Meta{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var front []string
	for i := 0; sc.Scan(); i++ {
		t := strings.TrimRight(sc.Text(), "\r")
		if i == 0 {
			if strings.TrimSpace(strings.TrimPrefix(t, "\ufeff")) != "---" {
				return Meta{}, nil // no frontmatter
			}
			continue
		}
		if strings.TrimSpace(t) == "---" {
			break
		}
		front = append(front, t)
	}
	if err := sc.Err(); err != nil {
		return Meta{}, err
	}
	var raw struct {
		Name        any `yaml:"name"`
		Description any `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(strings.Join(front, "\n")), &raw); err != nil {
		return Meta{}, nil // malformed frontmatter: treat as absent
	}
	return Meta{Name: scalar(raw.Name), Description: strings.Join(strings.Fields(scalar(raw.Description)), " ")}, nil
}

func scalar(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

var nameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidName reports whether name is a safe skill directory name:
// lowercase letters, digits and single hyphens, at most 64 characters.
// Lowercase-only avoids clashes on case-insensitive file systems (macOS,
// Windows) where "PDF" and "pdf" are the same folder.
func ValidName(name string) error {
	if len(name) == 0 || len(name) > 64 {
		return fmt.Errorf("skill name %q must be 1-64 characters", name)
	}
	if !nameRe.MatchString(name) {
		return fmt.Errorf("skill name %q must use only lowercase letters, digits and single hyphens", name)
	}
	if isWindowsReserved(name) {
		return fmt.Errorf("skill name %q is a reserved device name on Windows", name)
	}
	return nil
}

// NormalizeName turns an arbitrary folder name into a valid skill name.
func NormalizeName(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if len(out) > 64 {
		out = strings.TrimRight(out[:64], "-")
	}
	return out
}

var reserved = map[string]bool{"con": true, "prn": true, "aux": true, "nul": true}

func isWindowsReserved(base string) bool {
	b := strings.ToLower(base)
	if i := strings.IndexByte(b, '.'); i >= 0 {
		b = b[:i]
	}
	if reserved[b] {
		return true
	}
	if len(b) == 4 && (strings.HasPrefix(b, "com") || strings.HasPrefix(b, "lpt")) && b[3] >= '1' && b[3] <= '9' {
		return true
	}
	return false
}

// Problem is one portability issue found inside a skill directory.
type Problem struct {
	Path   string
	Reason string
}

// CheckPortable walks dir and reports file names that would break on
// another OS: Windows-invalid characters, reserved names, trailing dots or
// spaces, and names that differ only by case.
func CheckPortable(dir string) ([]Problem, error) {
	var out []Problem
	seen := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == dir {
			return nil
		}
		if d.Name() == ".git" {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		base := d.Name()
		if strings.ContainsAny(base, `<>:"|?*\`) {
			out = append(out, Problem{rel, `contains a character Windows does not allow (<>:"|?*\)`})
		}
		for _, r := range base {
			if r < 32 {
				out = append(out, Problem{rel, "contains a control character"})
				break
			}
		}
		if strings.HasSuffix(base, ".") || strings.HasSuffix(base, " ") {
			out = append(out, Problem{rel, "ends with a dot or space (dropped by Windows)"})
		}
		if isWindowsReserved(base) {
			out = append(out, Problem{rel, "is a reserved device name on Windows"})
		}
		low := strings.ToLower(rel)
		if other, ok := seen[low]; ok {
			out = append(out, Problem{rel, "differs only by letter case from " + other + " (collides on macOS/Windows)"})
		} else {
			seen[low] = rel
		}
		if len(rel) > 200 {
			out = append(out, Problem{rel, "path is long; may exceed Windows MAX_PATH once deployed"})
		}
		return nil
	})
	return out, err
}
