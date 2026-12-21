// Package discord tells the Discord app running on this computer what the
// listener hears, for it to show on their profile (Rich Presence). It talks
// to the app over its local socket: nothing signs in, and nothing is sent
// anywhere but to the app.
package discord

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

// What the socket's frames are.
const (
	opHandshake = iota
	opFrame
	opClose
	opPing
	opPong
)

// maxFrame is the largest frame taken: the app's are far smaller.
const maxFrame = 64 << 10

const (
	// updateGap is how long apart updates are sent: the app takes a few
	// every 20 seconds, and drops those past them.
	updateGap = 5 * time.Second
	// settle waits for a listener skipping through songs to come to rest.
	settle = time.Second
	// retryGap is how long until the app is looked for again.
	retryGap = 20 * time.Second
	// answerTime is how long the app has to answer the handshake, and to
	// take a frame.
	answerTime = 5 * time.Second
	// sameStart is how far apart two starts of a song may be and be one:
	// the position wanders a little as it plays.
	sameStart = 2 * time.Second
)

// Activity is what the listener hears. Start is when the song would have
// started, played from its start to where it is, and End when it ends; zero
// if unknown.
type Activity struct {
	Title, Artists, Album string
	// Cover is the https address of the cover, "" for the application's
	// own icon.
	Cover      string
	Start, End time.Time
}

// same reports whether the app shows a and b alike.
func (a *Activity) same(b *Activity) bool {
	if a == nil || b == nil {
		return a == b
	}
	near := func(x, y time.Time) bool { return x.IsZero() == y.IsZero() && x.Sub(y).Abs() < sameStart }
	return a.Title == b.Title && a.Artists == b.Artists && a.Album == b.Album && a.Cover == b.Cover &&
		near(a.Start, b.Start) && near(a.End, b.End)
}

// A conn is a connection to the app's socket.
type conn interface {
	io.ReadWriteCloser
	SetDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
}

// Client keeps the app told, connecting to it as it runs and there is
// something to tell.
type Client struct {
	id   string
	dial func() (conn, error)

	mu   sync.Mutex
	want *Activity
	wake chan struct{}
	stop chan struct{}
	once sync.Once
}

// New returns a client of the application registered with Discord as id.
func New(id string) *Client { return newClient(id, dial) }

func newClient(id string, dial func() (conn, error)) *Client {
	c := &Client{id: id, dial: dial, wake: make(chan struct{}, 1), stop: make(chan struct{})}
	go c.run()
	return c
}

// Set shows a, or nothing with nil. It does not wait.
func (c *Client) Set(a *Activity) {
	c.mu.Lock()
	same := a.same(c.want)
	if !same {
		c.want = a
	}
	c.mu.Unlock()
	if same {
		return
	}
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Close disconnects, and the app shows nothing any more.
func (c *Client) Close() { c.once.Do(func() { close(c.stop) }) }

func (c *Client) wanted() *Activity {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.want
}

// run keeps the app told until the client closes.
func (c *Client) run() {
	var l *link
	var shown *Activity
	var sent time.Time
	nonce := 0
	drop := func() {
		if l != nil {
			l.Close()
			l, shown = nil, nil
		}
	}
	defer func() { drop() }()
	for {
		var gone <-chan struct{}
		if l != nil {
			gone = l.gone
		}
		// What could not be told is tried again in a while.
		var retry <-chan time.Time
		if !c.wanted().same(shown) {
			retry = time.After(retryGap)
		}
		select {
		case <-c.stop:
			return
		case <-gone:
			drop()
			continue
		case <-c.wake:
			if !c.sleep(max(settle, updateGap-time.Since(sent))) {
				return
			}
		case <-retry:
		}
		select {
		case <-c.wake:
		default:
		}
		want := c.wanted()
		if want.same(shown) {
			continue
		}
		if l == nil {
			var err error
			if l, err = c.connect(); err != nil {
				l = nil
				continue
			}
		}
		nonce++
		if err := l.send(opFrame, command(want, nonce)); err != nil {
			drop()
			continue
		}
		shown, sent = want, time.Now()
	}
}

// sleep waits for d, or reports false as the client closes.
func (c *Client) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-c.stop:
		return false
	}
}

// A link is a connection past its handshake. gone closes as it ends.
type link struct {
	conn
	mu   sync.Mutex
	gone chan struct{}
}

// connect finds the app and shakes hands with it.
func (c *Client) connect() (*link, error) {
	cn, err := c.dial()
	if err != nil {
		return nil, err
	}
	if err := c.shake(cn); err != nil {
		cn.Close()
		return nil, err
	}
	l := &link{conn: cn, gone: make(chan struct{})}
	go l.listen()
	return l, nil
}

func (c *Client) shake(cn conn) error {
	if err := cn.SetDeadline(time.Now().Add(answerTime)); err != nil {
		return err
	}
	hello, err := json.Marshal(map[string]any{"v": 1, "client_id": c.id})
	if err != nil {
		return err
	}
	if err := writeFrame(cn, opHandshake, hello); err != nil {
		return err
	}
	op, b, err := readFrame(cn)
	if err != nil {
		return err
	}
	var res struct {
		Evt string `json:"evt"`
	}
	if op != opFrame || json.Unmarshal(b, &res) != nil || res.Evt != "READY" {
		return fmt.Errorf("discord: handshake answered %d %s", op, b)
	}
	return cn.SetDeadline(time.Time{})
}

// listen reads what the app says, until it hangs up.
func (l *link) listen() {
	defer close(l.gone)
	for {
		op, b, err := readFrame(l.conn)
		if err != nil || op == opClose {
			return
		}
		if op == opPing && l.send(opPong, b) != nil {
			return
		}
	}
}

func (l *link) send(op int, b []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.SetWriteDeadline(time.Now().Add(answerTime)); err != nil {
		return err
	}
	return writeFrame(l.conn, op, b)
}

// writeFrame writes a frame in one write.
func writeFrame(w io.Writer, op int, b []byte) error {
	f := make([]byte, 8, 8+len(b))
	binary.LittleEndian.PutUint32(f, uint32(op))
	binary.LittleEndian.PutUint32(f[4:], uint32(len(b)))
	_, err := w.Write(append(f, b...))
	return err
}

func readFrame(r io.Reader) (int, []byte, error) {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.LittleEndian.Uint32(head[4:])
	if n > maxFrame {
		return 0, nil, errors.New("discord: frame too large")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return 0, nil, err
	}
	return int(binary.LittleEndian.Uint32(head[:])), b, nil
}

// listening is the type of an activity that is listening to something.
const listening = 2

type (
	activity struct {
		Type       int               `json:"type"`
		Details    string            `json:"details"`
		State      string            `json:"state,omitempty"`
		Timestamps *timestamps       `json:"timestamps,omitempty"`
		Assets     map[string]string `json:"assets,omitempty"`
	}
	timestamps struct {
		Start int64 `json:"start"`
		End   int64 `json:"end,omitempty"`
	}
)

// command is the SET_ACTIVITY that shows a, or nothing with nil.
func command(a *Activity, nonce int) []byte {
	args := map[string]any{"pid": os.Getpid()}
	if a != nil {
		act := activity{Type: listening, Details: text(a.Title), Assets: map[string]string{}}
		if a.Artists != "" {
			act.State = text(a.Artists)
		}
		if !a.Start.IsZero() {
			act.Timestamps = &timestamps{Start: a.Start.UnixMilli()}
			if !a.End.IsZero() {
				act.Timestamps.End = a.End.UnixMilli()
			}
		}
		if a.Cover != "" && len(a.Cover) <= 256 {
			act.Assets["large_image"] = a.Cover
			if a.Album != "" {
				act.Assets["large_text"] = text(a.Album)
			}
		}
		args["activity"] = act
	}
	// Of strings and numbers alone, it always encodes.
	b, _ := json.Marshal(map[string]any{"cmd": "SET_ACTIVITY", "args": args, "nonce": strconv.Itoa(nonce)})
	return b
}

// blank fills a text too short, and shows as nothing.
const blank = "​"

// text is s as the app takes it, of 2 to 128 characters.
func text(s string) string {
	for utf8.RuneCountInString(s) < 2 {
		s += blank
	}
	if r := []rune(s); len(r) > 128 {
		s = string(r[:127]) + "…"
	}
	return s
}
