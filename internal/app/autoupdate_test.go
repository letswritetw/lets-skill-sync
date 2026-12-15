package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoUpdateRunsOnOneDevice(t *testing.T) {
	root, remote, src := setup(t)
	srcURL := "file://" + filepath.ToSlash(src)
	if !strings.HasPrefix(srcURL, "file:///") {
		srcURL = "file:///" + filepath.ToSlash(src)
	}
	mac := newDevice(t, root, "mac", ".claude")
	mac.ok("init", "--name", "mac-mini", "--repo", remote)
	mac.ok("install", srcURL, "--skill", "pdf-tools")
	mac.ok("push")
	pc := newDevice(t, root, "pc", ".claude")
	pc.ok("init", "--name", "win-pc", "--repo", remote)

	if out := pc.ok("config", "auto-update", "daily"); !strings.Contains(out, "every 24h on win-pc") {
		t.Fatalf("config auto-update:\n%s", out)
	}
	if _, err := pc.run("config", "auto-update", "10m"); err == nil {
		t.Fatal("intervals under an hour must be refused")
	}
	pc.ok("push")

	writeSkill(t, filepath.Join(src, "skills", "pdf-tools"), "pdf-tools", "v2")
	git(t, src, "commit", "-qam", "v2")

	// the mac is not the auto-update device: its pull leaves sources alone
	if out := mac.ok("pull"); strings.Contains(out, "Auto-update") {
		t.Fatalf("mac must not auto-update:\n%s", out)
	}
	if !strings.Contains(mac.ok("config"), "every 24h on win-pc") {
		t.Fatal("mac should see which device updates")
	}
	// the pc updates on its pull and pushes, so the mac gets v2 next time
	out := pc.ok("pull")
	if !strings.Contains(out, "Auto-update: 1 skill(s) updated") {
		t.Fatalf("pc pull:\n%s", out)
	}
	if !strings.Contains(readSkill(t, pc.path(".claude", "skills", "pdf-tools")), "v2") {
		t.Fatal("pc did not deploy v2")
	}
	mac.ok("pull")
	if !strings.Contains(readSkill(t, mac.path(".claude", "skills", "pdf-tools")), "v2") {
		t.Fatal("mac did not receive the automatic update")
	}
	// once per interval
	if out := pc.ok("pull"); strings.Contains(out, "Auto-update") {
		t.Fatalf("second pull within a day checked again:\n%s", out)
	}

	// moving it to the mac, then off
	if out := mac.ok("config", "auto-update", "weekly"); !strings.Contains(out, "moves here from win-pc") {
		t.Fatalf("move:\n%s", out)
	}
	mac.ok("config", "auto-update", "off")
	if !strings.Contains(mac.ok("config"), "auto-update  off") {
		t.Fatal("auto-update should be off")
	}
}

func TestUpdateCheckMarksSkillsInTheInterface(t *testing.T) {
	root, remote, src := setup(t)
	srcURL := "file://" + filepath.ToSlash(src)
	if !strings.HasPrefix(srcURL, "file:///") {
		srcURL = "file:///" + filepath.ToSlash(src)
	}
	mac := newDevice(t, root, "mac", ".claude")
	mac.ok("init", "--name", "mac-mini", "--repo", remote)
	mac.ok("install", srcURL, "--all")

	updateTo := func() map[string]string {
		mac.ok("version") // points LSS_HOME at the mac
		m := map[string]string{}
		for _, s := range buildState().Skills {
			m[s.Name] = s.UpdateTo
		}
		return m
	}
	mac.ok("update", "--check")
	if u := updateTo(); u["pdf-tools"] != "" || u["code-review"] != "" {
		t.Fatalf("nothing should be waiting yet: %v", u)
	}
	writeSkill(t, filepath.Join(src, "skills", "pdf-tools"), "pdf-tools", "v2")
	git(t, src, "commit", "-qam", "v2")
	head := git(t, src, "rev-parse", "HEAD")
	mac.ok("update", "--check")
	if u := updateTo(); u["pdf-tools"] != head || u["code-review"] != "" {
		t.Fatalf("pdf-tools should point at %s: %v", head, u)
	}
	if buildState().UpdatesChecked == "" {
		t.Fatal("check time missing")
	}
	mac.ok("update", "pdf-tools")
	if u := updateTo(); u["pdf-tools"] != "" {
		t.Fatalf("updated skill still marked: %v", u)
	}

	// the mark disappears when another route brings the skill up to date
	writeSkill(t, filepath.Join(src, "skills", "pdf-tools"), "pdf-tools", "v3")
	git(t, src, "commit", "-qam", "v3")
	mac.ok("update", "--check")
	st, err := loadState()
	must(t, err)
	if len(st.Updates.Skills) != 1 {
		t.Fatalf("cache: %+v", st.Updates)
	}
	mac.ok("update")
	if u := updateTo(); u["pdf-tools"] != "" {
		t.Fatalf("still marked after update: %v", u)
	}
}

// The interface gets the skills to choose from, a Chinese explanation, and
// which agents received what, without reading the English output.
func TestRunReportsChoicesAndDeploys(t *testing.T) {
	root, _, src := setup(t)
	d := newDevice(t, root, "d", ".claude")
	d.ok("init")
	d.ok("targets", "enable", "claude")
	s := &uiServer{token: "secret", addr: "127.0.0.1:1"}
	h := s.handler()
	runUI := func(args ...string) map[string]any {
		body, _ := json.Marshal(map[string]any{"args": args})
		r := httptest.NewRequest("POST", "/api/run", strings.NewReader(string(body)))
		r.Host = s.addr
		r.Header.Set("X-LSS-Token", "secret")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var res map[string]any
		must(t, json.Unmarshal(w.Body.Bytes(), &res))
		return res
	}

	res := runUI("install", src)
	ch, _ := res["choices"].([]any)
	if res["ok"] == true || len(ch) != 2 || !strings.Contains(res["error_zh"].(string), "2 個 skill") {
		t.Fatalf("multi-skill install: %v", res)
	}

	res = runUI("install", src, "--skill", "pdf-tools")
	rep := res["report"].(map[string]any)
	if res["ok"] != true || fmt.Sprint(rep["installed"]) != "[pdf-tools]" || rep["synced"] != true {
		t.Fatalf("install report: %v", res)
	}
	dep := rep["deployed"].([]any)[0].(map[string]any)
	if !strings.Contains(fmt.Sprint(dep["agents"]), "claude") || !strings.Contains(fmt.Sprint(dep["changed"]), "pdf-tools") {
		t.Fatalf("deployed: %v", dep)
	}

	res = runUI("update", "nope")
	if res["error_zh"] != "找不到叫 nope 的 skill。" {
		t.Fatalf("chinese error: %v", res)
	}
}
