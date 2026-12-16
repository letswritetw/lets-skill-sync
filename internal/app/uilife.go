package app

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/letswritetw/lets-skill-sync/internal/paths"
)

// The interface runs as one server per user. ~/.lss/ui.json says where it
// is, so starting lss again opens the running one instead of a second copy,
// and an update can hand the same address and token to the new program.

type uiInfo struct {
	Addr    string `json:"addr"`
	Token   string `json:"token"`
	PID     int    `json:"pid"`
	Version string `json:"version"`
}

func uiInfoPath() (string, error) {
	h, err := paths.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "ui.json"), nil
}

func writeUIInfo(i uiInfo) {
	p, err := uiInfoPath()
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.Marshal(i)
	os.WriteFile(p, b, 0o600) // the token is a secret
}

// forgetUIInfo removes ui.json when it still describes this server (after
// a restart it describes the new one, on the same address).
func forgetUIInfo(addr string) {
	p, err := uiInfoPath()
	if err != nil {
		return
	}
	if i, ok := readUIInfo(); ok && i.Addr == addr && i.PID == os.Getpid() {
		os.Remove(p)
	}
}

func readUIInfo() (uiInfo, bool) {
	var i uiInfo
	p, err := uiInfoPath()
	if err != nil {
		return i, false
	}
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &i) != nil || i.Addr == "" || i.Token == "" {
		return i, false
	}
	return i, true
}

// runningUI finds a live interface server and its version.
func runningUI() (uiInfo, bool) {
	i, ok := readUIInfo()
	if !ok {
		return i, false
	}
	var pong struct {
		Version string `json:"version"`
	}
	if err := uiCall(i, "GET", "/api/ping", &pong); err != nil {
		return i, false
	}
	i.Version = pong.Version
	return i, true
}

func uiCall(i uiInfo, method, path string, out any) error {
	req, err := http.NewRequest(method, "http://"+i.Addr+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-LSS-Token", i.Token)
	c := &http.Client{Timeout: 2 * time.Second}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s %s: %s", method, path, res.Status)
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

func uiURL(i uiInfo) string { return "http://" + i.Addr + "/#" + i.Token }

// reuseUI opens the interface that is already running, if there is one of
// this version. An older one (lss was updated meanwhile) is asked to quit,
// and its address is returned so the new server takes it over.
func (a *App) reuseUI(open bool) (done bool, takeover *uiInfo) {
	i, ok := runningUI()
	if !ok {
		return false, nil
	}
	if i.Version == Version {
		a.printf("lss interface is already running: %s\n", uiURL(i))
		if open {
			openBrowser(uiURL(i))
		}
		return true, nil
	}
	uiCall(i, "POST", "/api/quit", nil)
	return false, &i
}

// listenRetry binds addr, waiting for a server that is quitting to let go.
func listenRetry(addr string, wait time.Duration) (net.Listener, error) {
	deadline := time.Now().Add(wait)
	for {
		ln, err := net.Listen("tcp", addr)
		if err == nil || time.Now().After(deadline) {
			return ln, err
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// handedToken is the token a restarting server passes on, so the open page
// keeps working.
func handedToken() string {
	t := os.Getenv("LSS_UI_TOKEN")
	if b, err := hex.DecodeString(t); err == nil && len(b) == 16 {
		return t
	}
	return ""
}

// startBackground starts `lss ui` with no window of its own and returns.
// Its messages go to ~/.lss/logs/ui.log.
func startBackground(args []string, env ...string) error {
	exe, err := selfPath()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, append([]string{"ui"}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	if h, err := paths.Home(); err == nil {
		os.MkdirAll(filepath.Join(h, "logs"), 0o755)
		if f, err := os.OpenFile(filepath.Join(h, "logs", "ui.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			cmd.Stdout, cmd.Stderr = f, f
			defer f.Close()
		}
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// restartUI starts the (possibly updated) program on the same address with
// the same token, then this one exits.
func (s *uiServer) restart() error {
	port := s.addr[strings.LastIndex(s.addr, ":")+1:]
	return startBackground([]string{"--port", port, "--no-open", "--takeover"}, "LSS_UI_TOKEN="+s.token)
}

// diskVersion asks the program file on disk which version it is: after the
// macOS installer finishes it is newer than the running one.
func diskVersion() string {
	exe, err := selfPath()
	if err != nil {
		return ""
	}
	out, err := exec.Command(exe, "version").Output()
	if err != nil {
		return ""
	}
	f := strings.Fields(string(out)) // lss v0.3.5 (os/arch)
	if len(f) >= 2 {
		return f[1]
	}
	return ""
}
