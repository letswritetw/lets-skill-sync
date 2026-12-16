package app

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const releaseRepo = "letswritetw/lets-skill-sync"

// selfPath is where the program file lives; tests point it elsewhere. It is
// looked up once at start: after a self-update renames the running file to
// lss.old, the system reports that name (Linux: the deleted lss.old), but the
// new version is at the original path, and that is what a restart must run.
var selfPath = func() (string, error) { return startPath, startPathErr }

var startPath, startPathErr = func() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}()

// latestInfo is what self-update --check found, for the interface.
type latestInfo struct {
	Version string `json:"version"`
	Newer   bool   `json:"newer"`
}

// latestRelease asks GitHub for the newest release tag.
// LSS_RELEASE_API replaces https://api.github.com (tests, mirrors).
func latestRelease() (string, error) {
	api := strings.TrimRight(orDefault(os.Getenv("LSS_RELEASE_API"), "https://api.github.com"), "/")
	b, err := httpGet(api + "/repos/" + releaseRepo + "/releases/latest")
	if err != nil {
		return "", err
	}
	var r struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.Tag == "" {
		return "", fmt.Errorf("unexpected answer from GitHub releases")
	}
	return r.Tag, nil
}

func httpGet(url string) ([]byte, error) {
	c := &http.Client{Timeout: 2 * time.Minute}
	res, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 200<<20))
}

// newer reports whether tag is a higher vMAJOR.MINOR.PATCH than cur.
// A development build ("dev") is never considered older.
func newer(tag, cur string) bool {
	t, ok1 := semver(tag)
	c, ok2 := semver(cur)
	if !ok1 || !ok2 {
		return false
	}
	for i := range t {
		if t[i] != c[i] {
			return t[i] > c[i]
		}
	}
	return false
}

func semver(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3)
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(strings.SplitN(p, "-", 2)[0])
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func (a *App) cmdSelfUpdate(args []string) error {
	fs := flag.NewFlagSet("self-update", flag.ContinueOnError)
	check := fs.Bool("check", false, "only report whether a newer lss exists")
	force := fs.Bool("force", false, "install the latest release even if it is not newer")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	tag, err := latestRelease()
	if err != nil {
		return zh(err, "連不上 GitHub，查不到 lss 的最新版本。請確認網路後再試。")
	}
	isNewer := newer(tag, Version)
	a.note(func(r *report) { r.Latest = &latestInfo{Version: tag, Newer: isNewer} })
	if *check {
		if isNewer {
			a.printf("lss %s is available (you have %s). Update with `lss self-update`.\n", tag, Version)
		} else {
			a.printf("lss %s is the latest release (you have %s).\n", tag, Version)
		}
		return nil
	}
	if !isNewer && !*force {
		a.printf("Already up to date (%s; latest release %s).\n", Version, tag)
		return nil
	}

	exe, err := selfPath()
	if err != nil {
		return err
	}
	base := orDefault(os.Getenv("LSS_DOWNLOAD_BASE"), "https://github.com/"+releaseRepo+"/releases/download/"+tag)
	base = strings.TrimRight(base, "/")
	sums, err := httpGet(base + "/checksums.txt")
	if err != nil {
		return zh(err, "下載不了新版的檢查碼檔案，沒有做任何變更。")
	}

	// The macOS installer puts lss in /usr/local/bin, which needs an
	// administrator: hand the new installer to macOS instead.
	if runtime.GOOS == "darwin" && !writable(filepath.Dir(exe)) {
		pkg, err := fetchVerified(base, "lss-macos.pkg", sums)
		if err != nil {
			return err
		}
		dst := filepath.Join(os.TempDir(), "lss-"+tag+".pkg")
		if err := os.WriteFile(dst, pkg, 0o644); err != nil {
			return err
		}
		if err := exec.Command("open", dst).Run(); err != nil {
			return zh(err, "新版安裝程式已下載到 %s，但打不開，請自己雙擊它。", dst)
		}
		a.printf("Opened the lss %s installer (%s); follow its steps to finish.\n", tag, dst)
		a.note(func(r *report) { r.Installer = true })
		return nil
	}
	if !writable(filepath.Dir(exe)) {
		return zh(fmt.Errorf("cannot write to %s; reinstall lss the way you installed it, or run with the needed permission", filepath.Dir(exe)),
			"lss 裝在 %s，這個位置不能寫入，所以沒有更新。請用當初安裝的方式重裝新版。", filepath.Dir(exe))
	}

	name := fmt.Sprintf("lss_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	bin := "lss"
	if runtime.GOOS == "windows" {
		name, bin = fmt.Sprintf("lss_%s_%s.zip", runtime.GOOS, runtime.GOARCH), "lss.exe"
	}
	archive, err := fetchVerified(base, name, sums)
	if err != nil {
		return err
	}
	data, err := extract(name, archive, bin)
	if err != nil {
		return err
	}
	if err := replaceSelf(exe, data); err != nil {
		return zh(err, "新版下載好了，但替換 %s 時失敗，原本的版本沒有變動。", exe)
	}
	a.printf("Updated lss %s → %s (%s). Restart lss to use it.\n", Version, tag, exe)
	return nil
}

// fetchVerified downloads one release file and checks it against
// checksums.txt, so a tampered or truncated download is never installed.
func fetchVerified(base, name string, sums []byte) ([]byte, error) {
	want := ""
	for _, l := range strings.Split(string(sums), "\n") {
		f := strings.Fields(l)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = f[0]
		}
	}
	if want == "" {
		return nil, zh(fmt.Errorf("%s is not listed in checksums.txt", name), "這一版沒有提供這台電腦用的檔案（%s），沒有做任何變更。", name)
	}
	b, err := httpGet(base + "/" + name)
	if err != nil {
		return nil, zh(err, "下載 %s 失敗，沒有做任何變更。", name)
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != want {
		return nil, zh(fmt.Errorf("%s does not match its checksum", name), "下載的 %s 和官方檢查碼不符，可能下載不完整或被竄改，已停止更新。", name)
	}
	return b, nil
}

func extract(name string, archive []byte, bin string) ([]byte, error) {
	if strings.HasSuffix(name, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if f.Name == bin {
				r, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer r.Close()
				return io.ReadAll(r)
			}
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(archive))
		if err != nil {
			return nil, err
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err != nil {
				break
			}
			if h.Name == bin {
				return io.ReadAll(tr)
			}
		}
	}
	return nil, fmt.Errorf("%s not found in %s", bin, name)
}

// replaceSelf swaps the binary in place. The running file is renamed out of
// the way first, which Windows allows for a running program; the old copy is
// removed on the next start (see cleanOldSelf).
func replaceSelf(exe string, data []byte) error {
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Rename(old, exe) // put the working version back
		return err
	}
	if runtime.GOOS != "windows" {
		os.Remove(old)
	}
	return nil
}

// cleanOldSelf removes the copy a Windows self-update had to leave behind.
func cleanOldSelf() {
	if exe, err := selfPath(); err == nil {
		os.Remove(exe + ".old")
	}
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".lss-write-test-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}
