package app

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// A Cloudy does not take the socket another listens on (a test build beside
// the listener's own took it, and the MCP server lost theirs), but takes
// over one left by a Cloudy that did not quit cleanly.
func TestTakeSocketLeavesALiveOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.sock")
	live, err := net.Listen("unix", path)
	if err != nil {
		t.Skip("no unix sockets here:", err)
	}
	go func() {
		for {
			c, err := live.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if ln, err := takeSocket(path); !errors.Is(err, errSocketTaken) {
		if ln != nil {
			ln.Close()
		}
		t.Fatalf("took a live socket: %v", err)
	}
	if c, err := net.Dial("unix", path); err != nil {
		t.Fatalf("the live one no longer answers: %v", err)
	} else {
		c.Close()
	}
	live.Close()
	// Left behind as a file, answering nothing.
	os.WriteFile(path, nil, 0o600)
	ln, err := takeSocket(path)
	if err != nil {
		t.Fatalf("did not take over a dead socket: %v", err)
	}
	ln.Close()
}
