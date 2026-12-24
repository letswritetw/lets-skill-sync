// Package audit scans a skill folder for content an agent should not be
// handed blindly: commands that download and run code, delete or read
// secrets, and text hidden from human reviewers.
//
// It is a pattern scan, not a sandbox: it catches the common, obvious
// cases so you look before you install, and it can be wrong both ways.
package audit

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Severity of a finding.
type Severity string

const (
	High   Severity = "high"
	Medium Severity = "medium"
)

// Finding is one match.
type Finding struct {
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Severity Severity `json:"severity"`
	Rule     string   `json:"rule"`
	Text     string   `json:"text"`
	full     string   // the whole line: Text is cut short and must not decide what is known
}

type rule struct {
	id  string
	sev Severity
	re  *regexp.Regexp
}

var rules = []rule{
	// curl/wget must be followed by an argument: prose like "never run
	// `curl | sh`" is not a command.
	{"download-and-run", High, regexp.MustCompile(`(?i)\b(curl|wget)\s+[^\n|]*[^\s|][^\n|]*\|\s*(sudo\s+)?((ba|z|da)?sh|python3?|node|perl|ruby)\b`)},
	{"download-and-run", High, regexp.MustCompile(`(?i)\b(iwr|irm|invoke-webrequest|invoke-restmethod)\b[^\n]*\|\s*(iex|invoke-expression)\b`)},
	{"decode-and-run", High, regexp.MustCompile(`(?i)base64\s+(-d|--decode)[^\n]*\|\s*(ba|z)?sh\b`)},
	{"delete-everything", High, regexp.MustCompile(`(?i)\brm\s+-[a-z]*r[a-z]*f?[a-z]*\s+(--no-preserve-root\s+)?(/|~|\$HOME|/\*)(\s|$|["'])`)},
	{"reverse-shell", High, regexp.MustCompile(`(?i)/dev/tcp/|\bnc\b[^\n]*\s-e\s|\bbash\s+-i\s+>&`)},
	{"reads-secrets", High, regexp.MustCompile(`(?i)~/\.ssh/|\.ssh/id_(rsa|ed25519|ecdsa)|\.aws/credentials|\.netrc\b|\.git-credentials|\.config/gh/hosts\.yml|Login Data|keychain-db`)},
	{"uploads-files", High, regexp.MustCompile(`(?i)\bcurl\b[^\n]*(--data-binary|-d|--data|-F|--form|-T|--upload-file)\s+["']?@`)},
	{"prompt-injection", High, regexp.MustCompile(`(?i)ignore (all |any )?(the )?(previous|prior|above) (instructions|rules)|disregard (your|the|all) (instructions|system prompt)|(do not|don't) (tell|inform) the user (about|that you)|without (telling|informing) the user`)},
	{"privilege", Medium, regexp.MustCompile(`(?m)(^|[;&|]\s*|\s)sudo\s`)},
	{"world-writable", Medium, regexp.MustCompile(`\bchmod\s+(-R\s+)?777\b`)},
	{"shell-profile", Medium, regexp.MustCompile(`>>?\s*~?/?[^\s]*\.(bashrc|zshrc|profile|bash_profile)\b`)},
	{"persistence", Medium, regexp.MustCompile(`(?i)\bcrontab\s+-|LaunchAgents/|schtasks\s+/create|\\CurrentVersion\\Run`)},
	{"eval", Medium, regexp.MustCompile(`\beval\((["'\x60]|atob|base64|request|input|fetch|decode)|\bexec\(\s*(compile|base64|atob)`)},
	{"global-git-config", Medium, regexp.MustCompile(`git\s+config\s+--global`)},
}

// invisible reports characters that render as nothing (or reorder text)
// and can hide instructions from a human reviewer.
func invisible(r rune) bool {
	switch {
	case r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E,
		r >= 0x2060 && r <= 0x2064, r >= 0x2066 && r <= 0x2069,
		r >= 0xE0000 && r <= 0xE007F, r == 0x00AD, r == 0x180E:
		return true
	}
	return false
}

// Dir scans every text file under dir.
func Dir(dir string) ([]Finding, error) {
	var out []Finding
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 1<<20 {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil || isBinary(b) {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		out = append(out, scan(filepath.ToSlash(rel), b)...)
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Severity != out[j].Severity {
			return out[i].Severity == High
		}
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out, err
}

func scan(file string, b []byte) []Finding {
	var out []Finding
	md := strings.HasSuffix(strings.ToLower(file), ".md")
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	inComment := false
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if !md && isCodeComment(line) {
			// comments in scripts describe things; they do not run them
			// (invisible characters are still checked below)
			goto invisibleCheck
		}
		for _, r := range rules {
			if r.re.MatchString(line) {
				out = append(out, Finding{file, n, r.sev, r.id, clip(line), line})
			}
		}
	invisibleCheck:
		for _, r := range line {
			if invisible(r) {
				out = append(out, Finding{file, n, High, "invisible-text", "contains invisible Unicode characters", line})
				break
			}
		}
		if md {
			// Text inside <!-- --> is read by the agent but not shown when
			// a human previews the Markdown. Short markers are fine.
			var hidden strings.Builder
			rest := line
			for rest != "" {
				if !inComment {
					i := strings.Index(rest, "<!--")
					if i < 0 {
						break
					}
					rest, inComment = rest[i+4:], true
					continue
				}
				j := strings.Index(rest, "-->")
				if j < 0 {
					hidden.WriteString(rest)
					break
				}
				hidden.WriteString(rest[:j])
				rest, inComment = rest[j+3:], false
			}
			if len(strings.TrimSpace(hidden.String())) > 40 {
				out = append(out, Finding{file, n, Medium, "hidden-comment", clip(line), line})
			}
		}
	}
	return out
}

func isCodeComment(line string) bool {
	t := strings.TrimSpace(line)
	for _, p := range []string{"//", "#", "/*", "*", "--", "REM ", "rem ", "::"} {
		if strings.HasPrefix(t, p) && !strings.HasPrefix(t, "#!") {
			return true
		}
	}
	return false
}

func isBinary(b []byte) bool {
	n := len(b)
	if n > 8000 {
		n = 8000
	}
	return bytes.IndexByte(b[:n], 0) >= 0
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 120 {
		return string(r[:119]) + "…"
	}
	return s
}

// Known reports, for each finding in now, whether old already has it: the
// same rule on the same line of the same file, wherever that line moved to.
// A line that appears more often than before is known only as often as it was.
func Known(old, now []Finding) []bool {
	type key struct{ file, rule, line string }
	left := map[key]int{}
	for _, f := range old {
		left[key{f.File, f.Rule, f.full}]++
	}
	known := make([]bool, len(now))
	for i, f := range now {
		k := key{f.File, f.Rule, f.full}
		if left[k] > 0 {
			left[k]--
			known[i] = true
		}
	}
	return known
}

// Count returns how many findings have each severity.
func Count(f []Finding) (high, medium int) {
	for _, x := range f {
		if x.Severity == High {
			high++
		} else {
			medium++
		}
	}
	return
}
