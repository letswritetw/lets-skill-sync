package skill

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidName(t *testing.T) {
	for _, ok := range []string{"pdf", "code-review", "a1-b2"} {
		if err := ValidName(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "PDF", "a--b", "-a", "a_b", "con", "com1", "a/b"} {
		if ValidName(bad) == nil {
			t.Errorf("%q should be invalid", bad)
		}
	}
	if got := NormalizeName("Code_Review!"); got != "code-review" {
		t.Errorf("got %q", got)
	}
}

func TestReadMeta(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, FileName), []byte("\ufeff---\r\nname: x-y\r\ndescription: \"Hello\"\r\n---\r\nbody"), 0o644)
	m, err := ReadMeta(d)
	if err != nil || m.Name != "x-y" || m.Description != "Hello" {
		t.Fatalf("%+v %v", m, err)
	}
	os.WriteFile(filepath.Join(d, FileName), []byte("---\nname: z\ndescription: >\n  folded\n  text\n---\n"), 0o644)
	if m, _ := ReadMeta(d); m.Description != "folded text" {
		t.Fatalf("folded: %q", m.Description)
	}
}

func TestCheckPortable(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "aux.txt"), nil, 0o644)
	os.WriteFile(filepath.Join(d, "ok.md"), nil, 0o644)
	probs, err := CheckPortable(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(probs) != 1 || probs[0].Path != "aux.txt" {
		t.Fatalf("%+v", probs)
	}
}
