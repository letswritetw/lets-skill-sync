// Package schedule runs `lss pull` in the background with each OS's own
// scheduler: launchd on macOS, Task Scheduler on Windows, a systemd user
// timer (or cron) on Linux. Output goes to ~/.lss/logs/pull.log.
package schedule

import (
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	Label    = "tw.letswrite.lss.pull" // launchd label
	TaskName = "lets-skill-sync pull"  // Windows task name; kept so existing schedules keep working
	Unit     = "lss-pull"              // systemd unit
	cronMark = "# lss-pull"
)

// Spec describes the job.
type Spec struct {
	Exe      string        // absolute path of the lss binary
	Every    time.Duration // interval
	Home     string        // user home
	LssHome  string        // ~/.lss
	Log      string        // log file
	PathEnv  string        // PATH for the job (so git is found)
	LssEnv   []string      // LSS_HOME etc. to pass through
	GOOS     string
	DryRun   bool
	Commands [][]string // filled by Install: commands run (for dry-run output)
}

// Files maps paths to contents written by Install for s.GOOS.
func Files(s *Spec) map[string]string {
	switch s.GOOS {
	case "darwin":
		return map[string]string{launchdPath(s): launchdPlist(s)}
	case "windows":
		cmd, vbs := windowsWrappers(s)
		return map[string]string{
			filepath.Join(s.LssHome, "bin", "lss-pull.cmd"): cmd,
			filepath.Join(s.LssHome, "bin", "lss-pull.vbs"): vbs,
		}
	default:
		dir := filepath.Join(s.Home, ".config", "systemd", "user")
		svc, timer := systemdUnits(s)
		return map[string]string{
			filepath.Join(dir, Unit+".service"): svc,
			filepath.Join(dir, Unit+".timer"):   timer,
		}
	}
}

func launchdPath(s *Spec) string {
	return filepath.Join(s.Home, "Library", "LaunchAgents", Label+".plist")
}

func launchdPlist(s *Spec) string {
	esc := html.EscapeString
	var env strings.Builder
	env.WriteString("\t\t<key>PATH</key><string>" + esc(s.PathEnv) + "</string>\n")
	for _, kv := range s.LssEnv {
		k, v, _ := strings.Cut(kv, "=")
		env.WriteString("\t\t<key>" + esc(k) + "</key><string>" + esc(v) + "</string>\n")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + Label + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + esc(s.Exe) + `</string>
		<string>pull</string>
	</array>
	<key>StartInterval</key><integer>` + strconv.Itoa(int(s.Every.Seconds())) + `</integer>
	<key>RunAtLoad</key><true/>
	<key>ProcessType</key><string>Background</string>
	<key>LowPriorityIO</key><true/>
	<key>StandardOutPath</key><string>` + esc(s.Log) + `</string>
	<key>StandardErrorPath</key><string>` + esc(s.Log) + `</string>
	<key>EnvironmentVariables</key>
	<dict>
` + env.String() + `	</dict>
</dict>
</plist>
`
}

// windowsWrappers returns a .cmd that runs the pull with logging and a
// .vbs that starts the .cmd without flashing a console window.
func windowsWrappers(s *Spec) (string, string) {
	var cmd strings.Builder
	cmd.WriteString("@echo off\r\n")
	for _, kv := range s.LssEnv {
		cmd.WriteString("set \"" + kv + "\"\r\n")
	}
	cmd.WriteString(`echo [%date% %time%] >> "` + s.Log + `"` + "\r\n")
	cmd.WriteString(`"` + s.Exe + `" pull >> "` + s.Log + `" 2>&1` + "\r\n")
	cmdPath := filepath.Join(s.LssHome, "bin", "lss-pull.cmd")
	vbs := `CreateObject("WScript.Shell").Run """` + cmdPath + `""", 0, False` + "\r\n"
	return cmd.String(), vbs
}

func systemdUnits(s *Spec) (string, string) {
	var env strings.Builder
	env.WriteString("Environment=\"PATH=" + s.PathEnv + "\"\n")
	for _, kv := range s.LssEnv {
		env.WriteString("Environment=\"" + kv + "\"\n")
	}
	svc := "[Unit]\nDescription=Let's Skills Sync: pull skills from GitHub and sync\n\n[Service]\nType=oneshot\n" +
		env.String() + "ExecStart=\"" + s.Exe + "\" pull\nStandardOutput=append:" + s.Log + "\nStandardError=append:" + s.Log + "\n"
	timer := fmt.Sprintf("[Unit]\nDescription=Run lss pull every %s\n\n[Timer]\nOnBootSec=2min\nOnUnitActiveSec=%ds\nPersistent=true\n\n[Install]\nWantedBy=timers.target\n",
		s.Every, int(s.Every.Seconds()))
	return svc, timer
}

func cronLine(s *Spec) string {
	m := int(s.Every.Minutes())
	if m < 1 {
		m = 1
	}
	when := fmt.Sprintf("*/%d * * * *", m)
	if m >= 60 {
		when = fmt.Sprintf("0 */%d * * *", m/60)
	}
	var env string
	for _, kv := range s.LssEnv {
		env += kv + " "
	}
	return fmt.Sprintf("%s PATH=%q %s%q pull >> %q 2>&1 %s", when, s.PathEnv, env, s.Exe, s.Log, cronMark)
}

// run executes (or, in dry-run, records) a command.
func (s *Spec) run(name string, args ...string) error {
	s.Commands = append(s.Commands, append([]string{name}, args...))
	if s.DryRun {
		return nil
	}
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func writeFiles(s *Spec) error {
	for p, body := range Files(s) {
		if s.DryRun {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Install registers the background job. It returns a short description of
// the mechanism used.
func Install(s *Spec) (string, error) {
	if s.Every < time.Minute {
		return "", errors.New("interval must be at least 1m")
	}
	if !s.DryRun {
		if err := os.MkdirAll(filepath.Dir(s.Log), 0o755); err != nil {
			return "", err
		}
	}
	switch s.GOOS {
	case "darwin":
		if err := writeFiles(s); err != nil {
			return "", err
		}
		domain := "gui/" + strconv.Itoa(os.Getuid())
		s.run("launchctl", "bootout", domain+"/"+Label) // ignore: not loaded yet
		if err := s.run("launchctl", "bootstrap", domain, launchdPath(s)); err != nil {
			return "", err
		}
		return "launchd agent " + Label, nil
	case "windows":
		if err := writeFiles(s); err != nil {
			return "", err
		}
		vbs := filepath.Join(s.LssHome, "bin", "lss-pull.vbs")
		mins := int(s.Every.Minutes())
		if mins > 1439 {
			mins = 1439
		}
		if err := s.run("schtasks", "/Create", "/F", "/SC", "MINUTE", "/MO", strconv.Itoa(mins),
			"/TN", TaskName, "/TR", `wscript.exe "`+vbs+`"`); err != nil {
			return "", err
		}
		return "Task Scheduler task \"" + TaskName + "\"", nil
	default:
		if systemdUserAvailable() || s.DryRun {
			if err := writeFiles(s); err != nil {
				return "", err
			}
			if err := s.run("systemctl", "--user", "daemon-reload"); err == nil {
				if err := s.run("systemctl", "--user", "enable", "--now", Unit+".timer"); err != nil {
					return "", err
				}
				return "systemd user timer " + Unit + ".timer", nil
			}
		}
		if err := installCron(s); err != nil {
			return "", err
		}
		return "crontab entry", nil
	}
}

// Remove unregisters the job. Missing jobs are not an error.
func Remove(s *Spec) error {
	switch s.GOOS {
	case "darwin":
		s.run("launchctl", "bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+Label)
	case "windows":
		s.run("schtasks", "/Delete", "/F", "/TN", TaskName)
	default:
		if systemdUserAvailable() {
			s.run("systemctl", "--user", "disable", "--now", Unit+".timer")
		}
		removeCron(s)
	}
	if !s.DryRun {
		for p := range Files(s) {
			os.Remove(p)
		}
	}
	return nil
}

// Installed reports whether the job appears to be registered.
func Installed(s *Spec) bool {
	switch s.GOOS {
	case "windows":
		return exec.Command("schtasks", "/Query", "/TN", TaskName).Run() == nil
	case "darwin":
		_, err := os.Stat(launchdPath(s))
		return err == nil
	default:
		for p := range Files(s) {
			if _, err := os.Stat(p); err == nil {
				return true
			}
		}
		out, _ := exec.Command("crontab", "-l").Output()
		return strings.Contains(string(out), cronMark)
	}
}

func systemdUserAvailable() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	return exec.Command("systemctl", "--user", "show-environment").Run() == nil
}

func installCron(s *Spec) error {
	line := cronLine(s)
	s.Commands = append(s.Commands, []string{"crontab", "(add) " + line})
	if s.DryRun {
		return nil
	}
	if _, err := exec.LookPath("crontab"); err != nil {
		return errors.New("neither a systemd user session nor crontab is available; run `lss pull` yourself or add it to your scheduler")
	}
	cur, _ := exec.Command("crontab", "-l").Output()
	var keep []string
	for _, l := range strings.Split(string(cur), "\n") {
		if l != "" && !strings.Contains(l, cronMark) {
			keep = append(keep, l)
		}
	}
	keep = append(keep, line)
	cmd := exec.Command("crontab", "-")
	cmd.Stdin = strings.NewReader(strings.Join(keep, "\n") + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("crontab: %v: %s", err, out)
	}
	return nil
}

func removeCron(s *Spec) {
	if s.DryRun {
		return
	}
	cur, err := exec.Command("crontab", "-l").Output()
	if err != nil || !strings.Contains(string(cur), cronMark) {
		return
	}
	var keep []string
	for _, l := range strings.Split(string(cur), "\n") {
		if l != "" && !strings.Contains(l, cronMark) {
			keep = append(keep, l)
		}
	}
	cmd := exec.Command("crontab", "-")
	cmd.Stdin = strings.NewReader(strings.Join(keep, "\n") + "\n")
	cmd.Run()
}
