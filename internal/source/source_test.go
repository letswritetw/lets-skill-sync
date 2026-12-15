package source

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in                 string
		id, url, path, ref string
	}{
		{"anthropics/skills", "github.com/anthropics/skills", "https://github.com/anthropics/skills.git", "", ""},
		{"anthropics/skills/skills/pdf", "github.com/anthropics/skills", "https://github.com/anthropics/skills.git", "skills/pdf", ""},
		{"anthropics/skills/skills/pdf@v1.2", "github.com/anthropics/skills", "https://github.com/anthropics/skills.git", "skills/pdf", "v1.2"},
		{"github.com/o/r", "github.com/o/r", "https://github.com/o/r.git", "", ""},
		{"https://github.com/o/r.git", "github.com/o/r", "https://github.com/o/r.git", "", ""},
		{"https://github.com/o/r/tree/dev/a/b", "github.com/o/r", "https://github.com/o/r.git", "a/b", "dev"},
		{"https://github.com/o/r/blob/main/a/b/SKILL.md", "github.com/o/r", "https://github.com/o/r.git", "a/b", "main"},
		{"git@github.com:o/r.git", "git@github.com:o/r.git", "git@github.com:o/r.git", "", ""},
		{"https://gitlab.com/o/r.git@v2", "https://gitlab.com/o/r.git", "https://gitlab.com/o/r.git", "", "v2"},
	}
	for _, c := range cases {
		s, err := Parse(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if s.ID != c.id || s.CloneURL != c.url || s.Path != c.path || s.Ref != c.ref || s.Local {
			t.Errorf("%s: got %+v", c.in, s)
		}
	}
	if s, _ := Parse("./x"); !s.Local {
		t.Error("./x should be local")
	}
	if _, err := Parse("justone"); err == nil {
		t.Error("expected error")
	}
}
