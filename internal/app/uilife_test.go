package app

import (
	"bytes"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
)

// A second `lss ui` opens the running interface; an older one is asked to quit
// and its address is taken over.
func TestSingleInterface(t *testing.T) {
	t.Setenv("LSS_HOME", t.TempDir())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &uiServer{token: strings.Repeat("ab", 16), addr: ln.Addr().String()}
	srv.server = &http.Server{Handler: srv.handler()}
	go srv.server.Serve(ln)
	t.Cleanup(func() { srv.server.Close() })
	writeUIInfo(uiInfo{Addr: srv.addr, Token: srv.token, PID: os.Getpid(), Version: Version})

	var out bytes.Buffer
	a := &App{Out: &out, Err: &out}
	if done, _ := a.reuseUI(false); !done || !strings.Contains(out.String(), srv.addr) {
		t.Fatalf("running interface not reused: %q", out.String())
	}

	srv.version = "v0.0.1" // as if lss was updated after it started
	done, take := a.reuseUI(false)
	if done || take == nil || take.Addr != srv.addr || take.Token != srv.token {
		t.Fatalf("older interface not taken over: %v %+v", done, take)
	}
	<-srv.closed()
	if _, ok := readUIInfo(); ok {
		t.Fatal("ui.json left behind after quit")
	}
	if _, ok := runningUI(); ok {
		t.Fatal("server still answers after quit")
	}
}
