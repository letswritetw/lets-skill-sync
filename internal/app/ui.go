package app

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/letswritetw/lets-skill-sync/internal/audit"
	"github.com/letswritetw/lets-skill-sync/internal/gitx"
	"github.com/letswritetw/lets-skill-sync/internal/hub"
	"github.com/letswritetw/lets-skill-sync/internal/paths"
	"github.com/letswritetw/lets-skill-sync/internal/schedule"
	"github.com/letswritetw/lets-skill-sync/internal/skill"
	"github.com/letswritetw/lets-skill-sync/internal/target"
)

// The interface is a Vue app in web/, built into ui/dist (see web/README.md).
//
//go:embed ui/dist
var uiFiles embed.FS

// uiCSP allows only the interface's own files. Inline style attributes stay
// allowed because the components set CSS variables through them.
const uiCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'"

// uiCommands are the commands the web interface may run.
var uiCommands = map[string]bool{
	"init": true, "install": true, "update": true, "remove": true, "sync": true,
	"push": true, "pull": true, "targets": true, "exclude": true, "include": true,
	"pin": true, "unpin": true, "new": true, "import": true, "audit": true,
	"doctor": true, "status": true, "config": true, "schedule": true, "list": true,
	"self-update": true, "reattach": true,
}

func (a *App) cmdUI(args []string) error {
	fs := flag.NewFlagSet("ui", flag.ContinueOnError)
	port := fs.Int("port", 0, "port to listen on (default: a free one)")
	noOpen := fs.Bool("no-open", false, "do not open a browser")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	tok := make([]byte, 16)
	rand.Read(tok)
	srv := &uiServer{token: hex.EncodeToString(tok), addr: ln.Addr().String()}
	clearUploads() // zips left from an earlier session
	url := "http://" + srv.addr + "/#" + srv.token
	a.printf("lss interface: %s\n(Ctrl+C to stop)\n", url)
	if !*noOpen {
		openBrowser(url)
	}
	return http.Serve(ln, srv.handler())
}

type uiServer struct {
	token string
	addr  string
	mu    sync.Mutex

	stepMu sync.Mutex
	step   string // what the running command is doing, for /api/progress
}

func (s *uiServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		b, _ := uiFiles.ReadFile("ui/dist/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", uiCSP)
		w.Write(b)
	})
	// built files carry a content hash in their names, so they never go stale
	mux.HandleFunc("/assets/", func(w http.ResponseWriter, r *http.Request) {
		name := "ui/dist" + path.Clean(r.URL.Path)
		b, err := uiFiles.ReadFile(name)
		if err != nil || !strings.HasPrefix(name, "ui/dist/assets/") {
			http.NotFound(w, r)
			return
		}
		if path.Ext(name) == ".woff2" { // not in Go's built-in table
			w.Header().Set("Content-Type", "font/woff2")
		} else if t := mime.TypeByExtension(path.Ext(name)); t != "" {
			w.Header().Set("Content-Type", t)
		}
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		w.Write(b)
	})
	mux.HandleFunc("/api/state", s.guard(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		writeJSON(w, buildState())
	}))
	mux.HandleFunc("/api/skill", s.guard(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		project := r.URL.Query().Get("project") == "1"
		if skill.ValidName(name) != nil {
			http.Error(w, "bad name", 400)
			return
		}
		a := &App{project: project}
		c, err := a.open()
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		b, err := os.ReadFile(filepath.Join(c.hub.SkillPath(name), skill.FileName))
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		fs, _ := audit.Dir(c.hub.SkillPath(name))
		writeJSON(w, map[string]any{"content": string(b), "findings": fs})
	}))
	mux.HandleFunc("/api/run", s.guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		var req struct {
			Args []string `json:"args"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil || len(req.Args) == 0 {
			http.Error(w, "bad request", 400)
			return
		}
		first := req.Args[0]
		if first == "-p" && len(req.Args) > 1 {
			first = req.Args[1]
		}
		if !uiCommands[first] {
			http.Error(w, "command not allowed", 403)
			return
		}
		// the background update check only reads, and may take a while:
		// let the user keep working while it runs
		var progress func(string) // only the command holding the lock reports steps
		if !(len(req.Args) == 2 && (req.Args[0] == "update" || req.Args[0] == "self-update") && req.Args[1] == "--check") {
			s.mu.Lock()
			defer s.mu.Unlock()
			progress = s.setStep
			s.setStep("")
			defer s.setStep("")
		}
		var out bytes.Buffer
		rep := &report{}
		err := (&App{Out: &out, Err: &out, report: rep, progress: progress}).Run(req.Args)
		res := map[string]any{"ok": err == nil, "output": out.String(), "report": rep}
		if err != nil {
			res["error"] = err.Error()
			res["error_zh"] = chinese(err)
			var ce *choiceError
			if errors.As(err, &ce) {
				res["choices"] = ce.choices
			}
		}
		writeJSON(w, res)
	}))
	// a zip chosen in the browser: the page cannot give its path, so it sends
	// the bytes and installs from the copy kept here
	mux.HandleFunc("/api/upload", s.guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		name := filepath.Base(strings.ReplaceAll(r.URL.Query().Get("name"), "\\", "/"))
		if !strings.EqualFold(filepath.Ext(name), ".zip") || strings.ContainsAny(name, ":*?\"<>|") || strings.HasPrefix(name, ".") {
			http.Error(w, "only .zip files", 400)
			return
		}
		p, err := saveUpload(name, http.MaxBytesReader(w, r.Body, maxUpload))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]string{"path": p})
	}))
	// which step the running command is on; read while /api/run waits
	mux.HandleFunc("/api/progress", s.guard(func(w http.ResponseWriter, r *http.Request) {
		s.stepMu.Lock()
		st := s.step
		s.stepMu.Unlock()
		writeJSON(w, map[string]string{"step": st})
	}))
	return mux
}

const maxUpload = 100 << 20

func uploadDir() (string, error) {
	h, err := paths.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "uploads"), nil
}

func clearUploads() {
	if d, err := uploadDir(); err == nil {
		os.RemoveAll(d)
	}
}

// saveUpload keeps one uploaded zip at a time, under its own name so the
// source reads "zip:<name>".
func saveUpload(name string, body io.Reader) (string, error) {
	d, err := uploadDir()
	if err != nil {
		return "", err
	}
	os.RemoveAll(d)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	p := filepath.Join(d, name)
	f, err := os.Create(p)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(p)
		return "", fmt.Errorf("the zip did not arrive whole (the limit is %d MB): %w", maxUpload>>20, err)
	}
	return p, nil
}

func (s *uiServer) setStep(st string) {
	s.stepMu.Lock()
	s.step = st
	s.stepMu.Unlock()
}

// guard rejects requests without the session token or with a foreign Host
// header, so other web pages (or DNS-rebinding tricks) cannot drive lss.
func (s *uiServer) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if host != s.addr && host != strings.Replace(s.addr, "127.0.0.1", "localhost", 1) {
			http.Error(w, "forbidden", 403)
			return
		}
		if r.Header.Get("X-LSS-Token") != s.token {
			http.Error(w, "forbidden", 403)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// ---- state for the interface ----

type uiSkill struct {
	Name        string   `json:"name"`
	Source      string   `json:"source"`
	Path        string   `json:"path,omitempty"`
	Ref         string   `json:"ref,omitempty"`
	Commit      string   `json:"commit,omitempty"`
	Description string   `json:"description,omitempty"`
	Pinned      bool     `json:"pinned"`
	Targets     []string `json:"targets,omitempty"`
	Excluded    bool     `json:"excluded"`
	High        int      `json:"high"`
	Medium      int      `json:"medium"`
	UpdatedAt   string   `json:"updated_at,omitempty"`
	// UpdateTo is the upstream commit of a newer version found by the last
	// update check (empty when none is waiting).
	UpdateTo string `json:"update_to,omitempty"`
	// Orphan marks a skill folder in the hub with no record of where it came
	// from, as an install that failed halfway used to leave behind.
	Orphan bool `json:"orphan,omitempty"`
}

type uiTarget struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Path     string `json:"path"`
	Custom   bool   `json:"custom"`
	Enabled  bool   `json:"enabled"`
	Detected bool   `json:"detected"`
	Mode     string `json:"mode,omitempty"`
}

type uiState struct {
	Version     string      `json:"version"`
	OS          string      `json:"os"`
	Initialized bool        `json:"initialized"`
	Error       string      `json:"error,omitempty"`
	Device      *hub.Device `json:"device,omitempty"`
	Hub         string      `json:"hub,omitempty"`
	Remote      string      `json:"remote,omitempty"`
	Ahead       int         `json:"ahead"`
	Behind      int         `json:"behind"`
	Pushed      bool        `json:"pushed"`
	Dirty       bool        `json:"dirty"`
	LastSync    string      `json:"last_sync,omitempty"`
	Schedule    bool        `json:"schedule"`
	// UpdatesChecked is when sources were last checked for new versions.
	UpdatesChecked string        `json:"updates_checked,omitempty"`
	AutoUpdate     *uiAutoUpdate `json:"auto_update,omitempty"`
	Skills         []uiSkill     `json:"skills"`
	Targets        []uiTarget    `json:"targets"`
	Devices        []*hub.Device `json:"devices"`
	Project        *uiProject    `json:"project,omitempty"`
}

type uiAutoUpdate struct {
	Device string `json:"device"`
	Name   string `json:"name"`
	Every  string `json:"every"`
	Mine   bool   `json:"mine"`
}

type uiProject struct {
	Root    string    `json:"root"`
	Targets []string  `json:"targets"`
	Skills  []uiSkill `json:"skills"`
}

func skillsOf(c *ctx) []uiSkill {
	names, _ := c.hub.SkillNames()
	out := []uiSkill{}
	for _, n := range names {
		s := uiSkill{Name: n, Source: "local", Orphan: true}
		if info := c.man.Skills[n]; info != nil {
			s.Orphan = false
			s.Source, s.Path, s.Ref, s.Commit = info.Source, info.Path, info.Ref, info.Commit
			s.Description, s.Pinned, s.Targets, s.UpdatedAt = info.Description, info.Pinned, info.Targets, info.UpdatedAt
		}
		if s.Description == "" {
			if m, err := skill.ReadMeta(c.hub.SkillPath(n)); err == nil {
				s.Description = m.Description
			}
		}
		s.Excluded = contains(c.dev.Exclude, n)
		if fs, err := audit.Dir(c.hub.SkillPath(n)); err == nil {
			s.High, s.Medium = audit.Count(fs)
		}
		out = append(out, s)
	}
	return out
}

func buildState() *uiState {
	st := &uiState{Version: Version, OS: runtime.GOOS, Skills: []uiSkill{}, Targets: []uiTarget{}, Devices: []*hub.Device{}}
	if pc, err := openProject(); err == nil {
		st.Project = &uiProject{Root: pc.project, Targets: pc.man.Targets, Skills: skillsOf(pc)}
	}
	c, err := (&App{}).open()
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.Initialized = true
	st.Device = c.dev
	st.Hub = c.hub.Dir
	st.LastSync = c.state.LastSync
	st.Skills = skillsOf(c)
	if ls, err := loadState(); err == nil && ls.Updates != nil {
		st.UpdatesChecked = ls.Updates.CheckedAt
		for i := range st.Skills {
			sk := &st.Skills[i]
			// trust the cache only while the skill is still at the commit it
			// was checked at: another device may have updated it since
			if p, ok := ls.Updates.Skills[sk.Name]; ok && p.From == sk.Commit && !sk.Pinned {
				sk.UpdateTo = p.To
			}
		}
	}
	if au := c.man.AutoUpdate; au != nil {
		st.AutoUpdate = &uiAutoUpdate{Device: au.Device, Name: deviceName(c, au.Device), Every: au.Every, Mine: au.Device == c.dev.ID}
	}
	for _, t := range target.Builtin {
		if !t.On(runtime.GOOS) {
			continue
		}
		dt := c.dev.Targets[t.Name]
		ut := uiTarget{Name: t.Name, Label: t.Label, Path: t.SkillsPath(runtime.GOOS), Detected: t.Detected()}
		if dt != nil {
			ut.Enabled, ut.Mode = dt.Enabled, dt.Mode
			if dt.Path != "" {
				ut.Path, ut.Custom = dt.Path, true
			}
		}
		st.Targets = append(st.Targets, ut)
	}
	if devs, err := c.hub.Devices(); err == nil {
		st.Devices = devs
	}
	dir := c.hub.Dir
	if gitx.HasRemote(dir) {
		st.Remote, _ = gitx.Run(dir, "remote", "get-url", "origin")
		st.Remote = redact(st.Remote)
		if gitx.HasUpstream(dir) {
			st.Pushed = true
			st.Ahead, st.Behind, _ = gitx.AheadBehind(dir)
		}
	}
	st.Dirty, _ = gitx.Dirty(dir)
	if spec, err := (&App{}).scheduleSpec(30*time.Minute, true); err == nil {
		st.Schedule = schedule.Installed(spec)
	}
	return st
}

// redact hides a token embedded in a remote URL (https://user:token@host).
func redact(u string) string {
	if i := strings.Index(u, "://"); i >= 0 {
		if j := strings.Index(u[i+3:], "@"); j >= 0 && !strings.Contains(u[i+3:i+3+j], "/") {
			return u[:i+3] + "***@" + u[i+3+j+1:]
		}
	}
	return u
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}
