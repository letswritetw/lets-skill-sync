package source

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeZip(t *testing.T, file string, entries map[string]string) {
	t.Helper()
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, body := range entries {
		e, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		e.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestZipSource(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "My Skills.ZIP")
	makeZip(t, file, map[string]string{
		"pack/one/SKILL.md":            "---\nname: one\ndescription: first\n---\n",
		"pack/two/SKILL.md":            "---\nname: two\ndescription: second\n---\n",
		"pack/two/scripts/run.sh":      "echo hi\n",
		"__MACOSX/pack/one/._SKILL.md": "junk",
		"../escape.txt":                "nope",
		"pack/.DS_Store":               "junk",
	})
	s, err := Parse(file)
	if err != nil || !s.Zip || !s.Local || s.Recorded() != "zip:My Skills.ZIP" {
		t.Fatalf("parse: %+v %v", s, err)
	}
	f, err := Fetch(s)
	if err != nil {
		t.Fatal(err)
	}
	found, err := Discover(f.Root, "")
	if err != nil || len(found) != 2 || found[0].Name != "one" || found[1].Name != "two" {
		t.Fatalf("found %+v %v", found, err)
	}
	if _, err := os.Stat(filepath.Join(f.Root, "pack", "two", "scripts", "run.sh")); err != nil {
		t.Fatal("scripts missing")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(f.Root), "escape.txt")); err == nil {
		t.Fatal("an entry escaped the folder")
	}
	if _, err := os.Stat(filepath.Join(f.Root, "__MACOSX")); err == nil {
		t.Fatal("__MACOSX unpacked")
	}
	root := f.Root
	f.Close()
	if _, err := os.Stat(root); err == nil {
		t.Fatal("temporary folder left behind")
	}
}

func TestNotAZip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fake.zip")
	os.WriteFile(file, []byte("not a zip"), 0o644)
	s, _ := Parse(file)
	if _, err := Fetch(s); err == nil || !strings.Contains(err.Error(), "not a zip") {
		t.Fatalf("got %v", err)
	}
}
