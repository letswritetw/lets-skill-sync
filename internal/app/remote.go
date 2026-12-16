package app

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/letswritetw/lets-skill-sync/internal/fsutil"
	"github.com/letswritetw/lets-skill-sync/internal/gitx"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
)

// cmdRemote shows or changes the GitHub repo the hub syncs through.
//
//   - an empty repo: the hub moves there, history and all;
//   - the same repo under another address (renamed, https or ssh): only the
//     address changes;
//   - a repo holding another hub: refused unless --replace, which backs up
//     this hub and takes that one instead.
func (a *App) cmdRemote(args []string) error {
	fs := flag.NewFlagSet("remote", flag.ContinueOnError)
	replace := fs.Bool("replace", false, "use the skills already in that repo; this hub is backed up first")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("%w: lss remote [<url>] [--replace]", ErrUsage)
	}
	c, err := a.open()
	if err != nil {
		return err
	}
	dir := c.hub.Dir
	cur := ""
	if gitx.HasRemote(dir) {
		cur, _ = gitx.Run(dir, "remote", "get-url", "origin")
	}
	if len(pos) == 0 {
		if cur == "" {
			a.printf("(no remote yet)\n")
		} else {
			a.printf("%s\n", cur)
		}
		return nil
	}
	url := strings.TrimSpace(pos[0])
	if url == "" {
		return fmt.Errorf("%w: empty url", ErrUsage)
	}
	if url == cur {
		a.printf("The hub already syncs through %s\n", url)
		return nil
	}

	a.step("fetch")
	heads, err := gitx.Run("", "ls-remote", "--heads", url)
	if err != nil {
		return zh(fmt.Errorf("cannot reach %s: %w", url, err), "連不到 %s。請確認網址正確，而且這台電腦登入的 GitHub 帳號能讀寫它（私有 repo 要先 gh auth login）。", url)
	}
	setURL := func() error {
		if cur == "" {
			_, err := gitx.Run(dir, "remote", "add", "origin", url)
			return err
		}
		_, err := gitx.Run(dir, "remote", "set-url", "origin", url)
		return err
	}

	if strings.TrimSpace(heads) == "" {
		// an empty repo: move everything there
		if err := setURL(); err != nil {
			return err
		}
		a.step("hub")
		if err := c.commit("lss: move hub to " + url); err != nil {
			return err
		}
		if err := a.pushHub(c, true); err != nil {
			return a.undoURL(dir, cur, err)
		}
		a.note(func(r *report) { r.Remote = "moved" })
		a.printf("The hub now syncs through %s (moved from %s)\n", url, orDefault(cur, "nowhere"))
		return nil
	}

	if a.sameHistory(dir, url) {
		if err := setURL(); err != nil {
			return err
		}
		if _, err := gitx.Run(dir, "fetch", "--quiet", "origin"); err != nil {
			return a.undoURL(dir, cur, err)
		}
		a.note(func(r *report) { r.Remote = "renamed" })
		a.printf("The hub now syncs through %s (the same hub as before)\n", url)
		return nil
	}

	if !*replace {
		a.note(func(r *report) { r.Remote = "conflict" })
		return zh(fmt.Errorf("%s already holds another hub; add --replace to use it instead (this hub is backed up first)", url),
			"%s 裡已經有另一套 skills，跟這台的不是同一份紀錄。要改用那邊的 skills，這台目前的 hub 會先備份。", url)
	}

	// take the other hub: back this one up, then clone in its place (the
	// same folder, so the links in the agents' folders keep their target)
	home, err := paths.Home()
	if err != nil {
		return err
	}
	backup := filepath.Join(home, "backups", "hub-"+time.Now().Format("20060102-150405"))
	a.step("hub")
	if err := fsutil.CopyDir(dir, backup, nil); err != nil {
		return err
	}
	a.printf("Backed up this hub to %s\n", backup)
	name, mode := c.dev.Name, orDefault(c.dev.Mode, "auto")
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	a.note(func(r *report) { r.Remote = "replaced"; r.Backup = backup })
	return a.cmdInit([]string{"--repo", url, "--name", name, "--mode", mode})
}

// sameHistory tells whether url holds this hub (or a later state of it):
// their histories meet.
func (a *App) sameHistory(dir, url string) bool {
	if !gitx.HasCommits(dir) {
		return false
	}
	const probe = "refs/lss-probe/"
	defer func() {
		if refs, err := gitx.Run(dir, "for-each-ref", "--format=%(refname)", probe); err == nil {
			for _, r := range strings.Fields(refs) {
				gitx.Run(dir, "update-ref", "-d", r)
			}
		}
	}()
	if _, err := gitx.Run(dir, "fetch", "--quiet", "--no-tags", url, "+refs/heads/*:"+probe+"*"); err != nil {
		return false
	}
	refs, err := gitx.Run(dir, "for-each-ref", "--format=%(refname)", probe)
	if err != nil {
		return false
	}
	for _, r := range strings.Fields(refs) {
		if _, err := gitx.Run(dir, "merge-base", "HEAD", r); err == nil {
			return true
		}
	}
	return false
}

// undoURL puts the old address back after a failed change.
func (a *App) undoURL(dir, old string, cause error) error {
	if old == "" {
		gitx.Run(dir, "remote", "remove", "origin")
	} else {
		gitx.Run(dir, "remote", "set-url", "origin", old)
	}
	return zh(cause, "沒有改成功，已經換回原本的網址。請確認這台電腦登入的 GitHub 帳號能推送到新的 repo。")
}
