package discord

import (
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"
)

// A fakeApp is the Discord app's end of the socket.
type fakeApp struct {
	conns chan net.Conn // each connection, as it is dialed
	off   atomic.Bool   // the app does not run
}

func newFake() *fakeApp { return &fakeApp{conns: make(chan net.Conn, 4)} }

func (f *fakeApp) dial() (conn, error) {
	if f.off.Load() {
		return nil, errors.New("not running")
	}
	a, b := net.Pipe()
	f.conns <- b
	return a, nil
}

// accept shakes hands with the client's next connection.
func (f *fakeApp) accept(t *testing.T) net.Conn {
	t.Helper()
	c := <-f.conns
	op, b, err := readFrame(c)
	if err != nil || op != opHandshake || !strings.Contains(string(b), `"client_id":"42"`) {
		t.Fatalf("handshake %d %s %v", op, b, err)
	}
	if err := writeFrame(c, opFrame, []byte(`{"cmd":"DISPATCH","evt":"READY"}`)); err != nil {
		t.Fatal(err)
	}
	return c
}

// next is the activity the client sends next, nil for none.
func next(t *testing.T, c net.Conn) *activity {
	t.Helper()
	var s struct {
		Cmd  string
		Args struct{ Activity *activity }
	}
	op, b, err := readFrame(c)
	if err != nil || op != opFrame || json.Unmarshal(b, &s) != nil || s.Cmd != "SET_ACTIVITY" {
		t.Fatalf("frame %d %s %v", op, b, err)
	}
	return s.Args.Activity
}

func TestShowsAndClears(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newFake()
		c := newClient("42", app.dial)
		defer c.Close()
		start := time.Now()
		c.Set(&Activity{Title: "Song", Artists: "A / B", Album: "Album", Cover: "https://x/y.jpg", Start: start, End: start.Add(time.Minute)})
		cn := app.accept(t)
		defer cn.Close()
		a := next(t, cn)
		if a == nil || a.Type != 2 || a.Details != "Song" || a.State != "A / B" || a.Assets["large_image"] != "https://x/y.jpg" ||
			a.Assets["large_text"] != "Album" || a.Timestamps.Start != start.UnixMilli() || a.Timestamps.End != start.Add(time.Minute).UnixMilli() {
			t.Fatalf("showed %+v", a)
		}
		c.Set(nil)
		if a := next(t, cn); a != nil {
			t.Fatalf("cleared with %+v", a)
		}
	})
}

// Skipping through songs sends the one come to, not each.
func TestSkippingSendsTheLast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newFake()
		c := newClient("42", app.dial)
		defer c.Close()
		c.Set(&Activity{Title: "one"})
		cn := app.accept(t)
		defer cn.Close()
		next(t, cn)
		first := time.Now()
		for _, s := range []string{"two", "three", "four"} {
			c.Set(&Activity{Title: s})
			time.Sleep(300 * time.Millisecond)
		}
		if a := next(t, cn); a.Details != "four" {
			t.Fatalf("sent %q", a.Details)
		}
		if d := time.Since(first); d < updateGap {
			t.Fatalf("sent after %v", d)
		}
	})
}

// The app quitting and starting again is told anew.
func TestReconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newFake()
		c := newClient("42", app.dial)
		defer c.Close()
		c.Set(&Activity{Title: "one"})
		cn := app.accept(t)
		next(t, cn)
		cn.Close()
		cn = app.accept(t)
		defer cn.Close()
		if a := next(t, cn); a.Details != "one" {
			t.Fatalf("told anew %+v", a)
		}
	})
}

func TestAppStartsLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newFake()
		app.off.Store(true)
		c := newClient("42", app.dial)
		defer c.Close()
		c.Set(&Activity{Title: "one"})
		time.Sleep(3 * time.Minute)
		app.off.Store(false)
		cn := app.accept(t)
		defer cn.Close()
		if a := next(t, cn); a.Details != "one" {
			t.Fatalf("told %+v", a)
		}
	})
}

// With nothing playing, the app is not even looked for.
func TestNothingPlayingConnectsToNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newFake()
		c := newClient("42", app.dial)
		defer c.Close()
		c.Set(nil)
		time.Sleep(3 * time.Minute)
		if len(app.conns) > 0 {
			t.Fatal("connected")
		}
	})
}

// An app that refuses the handshake, or never answers it, is let go.
func TestRefusedHandshake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newFake()
		c := newClient("42", app.dial)
		defer c.Close()
		c.Set(&Activity{Title: "one"})
		cn := <-app.conns
		readFrame(cn)
		writeFrame(cn, opClose, []byte(`{"code":4000,"message":"Invalid Client ID"}`))
		cn = <-app.conns
		readFrame(cn)
		// No answer: the client gives up, and tries again.
		cn = app.accept(t)
		defer cn.Close()
		next(t, cn)
	})
}

func TestPingIsAnswered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newFake()
		c := newClient("42", app.dial)
		defer c.Close()
		c.Set(&Activity{Title: "one"})
		cn := app.accept(t)
		defer cn.Close()
		next(t, cn)
		if err := writeFrame(cn, opPing, []byte(`{"a":1}`)); err != nil {
			t.Fatal(err)
		}
		if op, b, err := readFrame(cn); op != opPong || string(b) != `{"a":1}` || err != nil {
			t.Fatalf("answered %d %s %v", op, b, err)
		}
	})
}

// A position wandering a little sends nothing more; a seek does.
func TestSame(t *testing.T) {
	now := time.Now()
	a := &Activity{Title: "one", Start: now, End: now.Add(time.Minute)}
	if !a.same(&Activity{Title: "one", Start: now.Add(time.Second), End: now.Add(61 * time.Second)}) {
		t.Error("wandering is an update")
	}
	if a.same(&Activity{Title: "one", Start: now.Add(-20 * time.Second), End: now.Add(40 * time.Second)}) {
		t.Error("a seek is none")
	}
	var none *Activity
	if none.same(a) || a.same(nil) || !none.same(nil) {
		t.Error("nothing is something")
	}
}

func TestText(t *testing.T) {
	if s := text("光"); utf8.RuneCountInString(s) != 2 || !strings.HasPrefix(s, "光") {
		t.Errorf("%q", s)
	}
	if n := utf8.RuneCountInString(text(strings.Repeat("歌", 200))); n != 128 {
		t.Errorf("%d long", n)
	}
}
