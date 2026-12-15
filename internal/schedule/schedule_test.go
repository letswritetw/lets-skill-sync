package schedule

import (
	"strings"
	"testing"
	"time"
)

func spec(goos string) *Spec {
	return &Spec{Exe: "/opt/lss", Every: 30 * time.Minute, Home: "/home/u", LssHome: "/home/u/.lss",
		Log: "/home/u/.lss/logs/pull.log", PathEnv: "/usr/bin", GOOS: goos, DryRun: true}
}

func TestFiles(t *testing.T) {
	for _, goos := range []string{"darwin", "windows", "linux"} {
		s := spec(goos)
		if _, err := Install(s); err != nil {
			t.Fatalf("%s: %v", goos, err)
		}
		all := ""
		for p, body := range Files(s) {
			all += p + "\n" + body
		}
		if !strings.Contains(all, "/opt/lss") || !strings.Contains(all, "pull") {
			t.Errorf("%s: %s", goos, all)
		}
		if len(s.Commands) == 0 {
			t.Errorf("%s: no commands", goos)
		}
	}
	if !strings.Contains(launchdPlist(spec("darwin")), "<integer>1800</integer>") {
		t.Error("interval")
	}
	if l := cronLine(spec("linux")); !strings.HasPrefix(l, "*/30 * * * *") {
		t.Error(l)
	}
}
