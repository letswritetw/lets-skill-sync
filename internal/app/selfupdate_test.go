package app

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeRelease serves a GitHub-like latest-release API and download folder
// holding a new "binary" for this platform.
func fakeRelease(t *testing.T, tag string, payload []byte, corrupt bool) {
	t.Helper()
	name := fmt.Sprintf("lss_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	var buf bytes.Buffer
	if runtime.GOOS == "windows" {
		name = fmt.Sprintf("lss_%s_%s.zip", runtime.GOOS, runtime.GOARCH)
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create("lss.exe")
		w.Write(payload)
		zw.Close()
	} else {
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: "README.md", Mode: 0o644, Size: 2})
		tw.Write([]byte("hi"))
		tw.WriteHeader(&tar.Header{Name: "lss", Mode: 0o755, Size: int64(len(payload))})
		tw.Write(payload)
		tw.Close()
		gz.Close()
	}
	archive := buf.Bytes()
	sum := sha256.Sum256(archive)
	if corrupt {
		sum[0] ^= 0xff
	}
	sums := hex.EncodeToString(sum[:]) + "  " + name + "\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + releaseRepo + "/releases/latest":
			fmt.Fprintf(w, `{"tag_name":%q}`, tag)
		case "/dl/checksums.txt":
			w.Write([]byte(sums))
		case "/dl/" + name:
			w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("LSS_RELEASE_API", srv.URL)
	t.Setenv("LSS_DOWNLOAD_BASE", srv.URL+"/dl")
}

func fakeSelf(t *testing.T, version string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "lss")
	if err := os.WriteFile(exe, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldPath, oldVer := selfPath, Version
	selfPath = func() (string, error) { return exe, nil }
	Version = version
	t.Cleanup(func() { selfPath, Version = oldPath, oldVer })
	return exe
}

func runApp(args ...string) (string, *report, error) {
	var out bytes.Buffer
	rep := &report{}
	err := (&App{Out: &out, Err: &out, report: rep}).Run(args)
	return out.String(), rep, err
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		tag, cur string
		want     bool
	}{
		{"v0.3.0", "v0.2.1", true}, {"v0.10.0", "v0.9.9", true}, {"v1.0.0", "v0.99.0", true},
		{"v0.2.1", "v0.2.1", false}, {"v0.2.0", "v0.2.1", false}, {"v0.3.0", "dev", false},
	} {
		if got := newer(c.tag, c.cur); got != c.want {
			t.Errorf("newer(%s, %s) = %v", c.tag, c.cur, got)
		}
	}
}

func TestSelfUpdateReplacesTheProgram(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS may hand off to the installer; covered by the writable path on Linux and Windows")
	}
	exe := fakeSelf(t, "v0.2.1")
	fakeRelease(t, "v0.3.0", []byte("new binary"), false)

	out, rep, err := runApp("self-update", "--check")
	if err != nil || !strings.Contains(out, "v0.3.0 is available") || rep.Latest == nil || !rep.Latest.Newer {
		t.Fatalf("check: %v\n%s %+v", err, out, rep.Latest)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old binary" {
		t.Fatal("--check must not change the program")
	}
	if out, _, err = runApp("self-update"); err != nil || !strings.Contains(out, "Updated lss v0.2.1 → v0.3.0") {
		t.Fatalf("self-update: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new binary" {
		t.Fatalf("program not replaced: %q", b)
	}
	if fi, _ := os.Stat(exe); runtime.GOOS != "windows" && fi.Mode()&0o111 == 0 {
		t.Fatal("new program is not executable")
	}

	Version = "v0.3.0"
	if out, _, _ := runApp("self-update"); !strings.Contains(out, "Already up to date") {
		t.Fatalf("up to date:\n%s", out)
	}
}

func TestSelfUpdateRefusesABadDownload(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("see TestSelfUpdateReplacesTheProgram")
	}
	exe := fakeSelf(t, "v0.2.1")
	fakeRelease(t, "v0.3.0", []byte("evil"), true)
	_, _, err := runApp("self-update")
	if err == nil || !strings.Contains(chinese(err), "檢查碼不符") {
		t.Fatalf("want checksum refusal, got %v / %s", err, chinese(err))
	}
	if b, _ := os.ReadFile(exe); string(b) != "old binary" {
		t.Fatal("a bad download must leave the program alone")
	}
}

func TestDevBuildNeedsForce(t *testing.T) {
	fakeSelf(t, "dev")
	fakeRelease(t, "v0.3.0", []byte("x"), false)
	if out, _, _ := runApp("self-update"); !strings.Contains(out, "Already up to date") {
		t.Fatalf("dev build should not update without --force:\n%s", out)
	}
}
