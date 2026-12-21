package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Cloudy listens on a Unix socket in the listener's temporary folder
// (cloudy-automation.sock), which only their account can open, for as long
// as it runs: there, as the single-instance lock's, since Windows refuses
// Unix sockets in other folders of some profiles (bind or connect fails
// with WSAEINVAL under AppData\Roaming and AppData\Local). The
// listener asked for no setting, AI control being there whenever wanted:
// the MCP server connects there and sends one JSON request a line, each
// answered by a line (automationRequest, automationResponse).
//
// An isolated profile, for tests (CLOUDY_MCP_PROFILE), keeps its data
// apart and listens where CLOUDY_AUTOMATION_SOCKET says, always, and quits
// when the MCP server that started it lets go of its input.

// isolatedProfile is set when Cloudy runs on a profile of its own for the
// MCP server: no sign-in, no global keys, nothing registered in Windows.
var isolatedProfile bool

// prepareIsolatedProfile puts every folder of the app under
// CLOUDY_MCP_PROFILE, when the MCP server set it, before the app starts.
//
// A build the MCP server made from a worktree finds its resources (fonts,
// icons) in the worktree, where CLOUDY_RESOURCES says.
func prepareIsolatedProfile() error {
	if res := os.Getenv("CLOUDY_RESOURCES"); filepath.IsAbs(res) {
		mygo.App.SetPath(mygo.PathResources, res)
	}
	dir := os.Getenv("CLOUDY_MCP_PROFILE")
	if dir == "" {
		return nil
	}
	id := os.Getenv("CLOUDY_MCP_SESSION")
	if !filepath.IsAbs(dir) || id == "" || strings.Trim(id, "0123456789") != "" {
		return errors.New("CLOUDY_MCP_PROFILE needs an absolute folder and a numeric CLOUDY_MCP_SESSION")
	}
	isolatedProfile = true
	// Its own name, for its own single-instance lock beside the listener's
	// Cloudy.
	mygo.App.SetName("Cloudy MCP Test " + id)
	for name, sub := range map[mygo.PathName]string{
		mygo.PathUserData: "app", mygo.PathCache: "cache", mygo.PathLogs: "logs",
		mygo.PathDownloads: "downloads", mygo.PathMusic: "music", mygo.PathTemp: "temp",
	} {
		path := filepath.Join(dir, sub)
		if err := os.MkdirAll(path, 0o700); err != nil {
			return err
		}
		mygo.App.SetPath(name, path)
	}
	return nil
}

// isolatedVolume is an isolated profile's: silent unless the MCP server
// asked for sound, as tests run beside the listener's music.
func isolatedVolume() float64 {
	if os.Getenv("CLOUDY_MCP_AUDIBLE") == "1" {
		return 0.08
	}
	return 0
}

// automationSocket is where Cloudy listens for the MCP server.
func automationSocket() (string, error) {
	if p := os.Getenv("CLOUDY_AUTOMATION_SOCKET"); p != "" {
		return p, nil
	}
	return filepath.Join(os.TempDir(), "cloudy-automation.sock"), nil
}

// automationServer is the socket tools operate the app through.
type automationServer struct {
	mu    sync.Mutex
	ln    net.Listener
	conns map[net.Conn]bool
	// busy lets one request at a time drive the app.
	busy sync.Mutex
}

// syncAutomation starts listening. It runs on the main thread.
func (a *app) syncAutomation() {
	want := true
	if a.automation == nil {
		a.automation = &automationServer{}
	}
	s := a.automation
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case want && s.ln == nil:
		path, err := automationSocket()
		if err != nil {
			log.Printf("cloudy: AI control: %v", err)
			return
		}
		ln, err := takeSocket(path)
		if err != nil {
			log.Printf("cloudy: AI control: %v", err)
			return
		}
		s.ln, s.conns = ln, map[net.Conn]bool{}
		go a.acceptAutomation(ln)
	case !want && s.ln != nil:
		s.ln.Close()
		for c := range s.conns {
			c.Close()
		}
		s.ln, s.conns = nil, nil
	}
}

// errSocketTaken is another Cloudy listening on the socket already.
var errSocketTaken = errors.New("another Cloudy listens on the socket")

// takeSocket listens on path, unless another Cloudy listens there: a test
// build ("Cloudy Test") runs beside the listener's own, the single-instance
// lock being by name, and took its socket, which the MCP server could then
// not reach. A socket left by a Cloudy that did not quit cleanly answers
// nothing, and is taken over.
func takeSocket(path string) (net.Listener, error) {
	if c, err := net.DialTimeout("unix", path, 300*time.Millisecond); err == nil {
		c.Close()
		return nil, errSocketTaken
	}
	_ = os.Remove(path)
	return net.Listen("unix", path)
}

// stopAutomation lets go of the socket as the app quits.
func (a *app) stopAutomation() {
	s := a.automation
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln != nil {
		path := s.ln.Addr().String()
		s.ln.Close()
		for c := range s.conns {
			c.Close()
		}
		s.ln, s.conns = nil, nil
		_ = os.Remove(path)
	}
}

func (a *app) acceptAutomation(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		s := a.automation
		s.mu.Lock()
		if s.ln != ln {
			s.mu.Unlock()
			c.Close()
			return
		}
		s.conns[c] = true
		s.mu.Unlock()
		go func() {
			a.serveAutomation(c, c)
			c.Close()
			s.mu.Lock()
			delete(s.conns, c)
			s.mu.Unlock()
		}()
	}
}

// serveAutomation answers the requests read from in, a line each.
func (a *app) serveAutomation(in io.Reader, out io.Writer) {
	lines := bufio.NewScanner(in)
	lines.Buffer(make([]byte, 8*1024), 1024*1024)
	encoder := json.NewEncoder(out)
	for lines.Scan() {
		var req automationRequest
		var resp automationResponse
		if err := json.Unmarshal(lines.Bytes(), &req); err != nil {
			resp.Error = "invalid automation request"
		} else {
			a.automation.busy.Lock()
			var err error
			resp, err = a.automate(req)
			a.automation.busy.Unlock()
			if err != nil {
				resp.Error = err.Error()
			}
		}
		if encoder.Encode(resp) != nil {
			return
		}
		if req.Action == "quit" && isolatedProfile {
			mygo.App.Quit()
			return
		}
	}
}

// quitWithParent quits an isolated profile once the MCP server that
// started it is gone: its input closes then.
func quitWithParent() {
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		mygo.App.Quit()
	}()
}

// hasArg reports whether Cloudy was started with the argument.
func hasArg(args []string, arg string) bool {
	for _, a := range args {
		if a == arg {
			return true
		}
	}
	return false
}
