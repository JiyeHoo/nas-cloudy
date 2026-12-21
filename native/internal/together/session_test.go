package together

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

const (
	me    = 100
	other = 200
	room  = "abc_1"
)

// fake answers as a room would, and keeps what was sent to it.
type fake struct {
	clock    *clock
	status   netease.TogetherState
	snap     netease.TogetherSnapshot
	syncErr  error
	beat     netease.TogetherBeat
	sent     []netease.TogetherReport
	replaced [][]int64
	versions [][]netease.TogetherVersion
	modes    []string
	beats    []int64
	accepted []string
	ended    []string
}

func (f *fake) Status() (netease.TogetherState, error) { return f.status, nil }
func (f *fake) Create() (netease.TogetherRoom, error) {
	r := netease.TogetherRoom{RoomID: room, CreatorID: me, Users: []netease.TogetherUser{{UserID: me}}}
	f.status = netease.TogetherState{InRoom: true, Room: r, Status: "NOT_CONNECTED"}
	return r, nil
}
func (f *fake) Accept(id string, inviter int64) (netease.TogetherRoom, error) {
	f.accepted = append(f.accepted, id)
	r := netease.TogetherRoom{RoomID: id, CreatorID: netease.TogetherID(inviter),
		Users: []netease.TogetherUser{{UserID: netease.TogetherID(inviter)}, {UserID: me}}}
	f.status = netease.TogetherState{InRoom: true, Room: r, Status: "CONNECTED"}
	return r, nil
}
func (f *fake) Sync(string) (netease.TogetherSnapshot, error) { return f.snap, f.syncErr }
func (f *fake) Heartbeat(_ string, song int64, _ bool, _ time.Duration) (netease.TogetherBeat, error) {
	f.beats = append(f.beats, song)
	b := f.beat
	if b.Server.IsZero() {
		b.Server = f.clock.server()
	}
	return b, nil
}
func (f *fake) Send(_ string, r netease.TogetherReport) error {
	f.sent = append(f.sent, r)
	// NetEase takes it at once, by its clock.
	f.snap.Command = &netease.TogetherCommand{UserID: me, CommandType: r.Type, Progress: r.Progress.Milliseconds(),
		PlayStatus:   map[bool]string{true: netease.TogetherPlay, false: netease.TogetherPause}[r.Playing],
		FormerSongID: netease.TogetherID(r.Former), TargetSongID: netease.TogetherID(r.Song),
		ClientSeq: r.Seq, ServerSeq: f.clock.server().UnixMilli()}
	return nil
}
func (f *fake) Replace(_ string, display, random []int64, mode string, versions []netease.TogetherVersion) error {
	f.replaced = append(f.replaced, display)
	f.versions = append(f.versions, versions)
	f.modes = append(f.modes, mode)
	f.snap.List = &netease.TogetherList{Display: tids(display), Random: tids(random), Mode: mode, Versions: versions}
	if mode != netease.TogetherRandom {
		f.snap.List.Random = nil // as NetEase answers
	}
	return nil
}
func (f *fake) End(id string) (netease.TogetherTotals, error) {
	f.ended = append(f.ended, id)
	f.status = netease.TogetherState{}
	return netease.TogetherTotals{Songs: 4, Seconds: 438}, nil
}

// clock is this machine's; NetEase's runs skew ahead of it, as measured.
type clock struct {
	t    time.Time
	skew time.Duration
}

func (c *clock) now() time.Time          { return c.t }
func (c *clock) server() time.Time       { return c.t.Add(c.skew) }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func tids(list []int64) []netease.TogetherID {
	out := make([]netease.TogetherID, len(list))
	for i, id := range list {
		out[i] = netease.TogetherID(id)
	}
	return out
}

func newSession() (*Session, *fake, *clock) {
	c := &clock{t: time.UnixMilli(1796140458000), skew: 3 * time.Second}
	f := &fake{clock: c}
	f.beat = netease.TogetherBeat{Next: 30 * time.Second}
	return New(f, me, c.now), f, c
}

// remote is the other member doing kind to song at progress, NetEase taking
// it now by its clock.
func remote(f *fake, c *clock, kind string, song int64, playing bool, progress time.Duration, seq int64) {
	status := netease.TogetherPause
	if playing {
		status = netease.TogetherPlay
	}
	f.snap.Command = &netease.TogetherCommand{UserID: other, CommandType: kind, Progress: progress.Milliseconds(),
		PlayStatus: status, TargetSongID: netease.TogetherID(song), ClientSeq: seq, ServerSeq: c.server().UnixMilli()}
}

func link(id string, inviter int64) string {
	return netease.TogetherLink(id, inviter, 0)
}

// Creating a room beats at once (a room nobody beats for is not one others
// join), shares the queue and goes to what plays.
func TestCreateSharesAndGoes(t *testing.T) {
	s, f, _ := newSession()
	r, err := s.Create(Local{Song: 2, Playing: true, Position: time.Second, Queue: []int64{1, 2, 3}, Mode: netease.TogetherOrderLoop})
	if err != nil || r.ID != room || r.Creator != me {
		t.Fatalf("create: %+v %v", r, err)
	}
	if len(f.beats) != 1 || f.beats[0] != 2 {
		t.Fatalf("beats %v", f.beats)
	}
	if len(f.replaced) != 1 || !reflect.DeepEqual(f.replaced[0], []int64{1, 2, 3}) {
		t.Fatalf("replaced %v", f.replaced)
	}
	if want := []netease.TogetherVersion{{UserID: me, Version: 1}}; !reflect.DeepEqual(f.versions[0], want) {
		t.Fatalf("versions %v", f.versions[0])
	}
	if len(f.sent) != 1 || f.sent[0].Type != netease.TogetherGoto || f.sent[0].Song != 2 || f.sent[0].Seq != 1 {
		t.Fatalf("sent %+v", f.sent)
	}
	// What comes back of it is ours: nothing to follow.
	if got, err := s.Poll(Local{Song: 2, Playing: true}); got != nil || err != nil {
		t.Fatalf("own room back: %+v %v", got, err)
	}
}

// Joining hands the whole room over, with the other member's position run
// on by NetEase's clock, not this machine's.
func TestJoinHandsOverRoom(t *testing.T) {
	s, f, c := newSession()
	f.snap.List = &netease.TogetherList{Display: tids([]int64{5, 6, 7}), Mode: netease.TogetherOrderLoop}
	remote(f, c, netease.TogetherProgress, 6, true, 10*time.Second, 4)
	c.advance(2 * time.Second) // NetEase took it two seconds ago
	r, err := s.Join("一起听 " + link(room, other))
	if err != nil || r.ID != room || !r.Connected || len(f.accepted) != 1 {
		t.Fatalf("join: %+v %v %v", r, err, f.accepted)
	}
	got, err := s.Poll(Local{Song: 99, Playing: true})
	if err != nil || got == nil {
		t.Fatalf("poll: %+v %v", got, err)
	}
	want := &Follow{Queue: []int64{5, 6, 7}, Mode: netease.TogetherOrderLoop, Command: true, Song: 6, Playing: true, Position: 12 * time.Second}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("follow\n got %+v\nwant %+v", got, want)
	}
	if again, _ := s.Poll(Local{Song: 6, Playing: true}); again != nil {
		t.Fatalf("followed twice: %+v", again)
	}
}

// The other member's commands, NEXT among them, are followed once each, a
// paused one where it stopped.
func TestRemoteCommandsFollowedOnce(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: 1, Playing: true, Queue: []int64{1, 2}})
	s.Poll(Local{Song: 1, Playing: true})
	for i, step := range []struct {
		kind    string
		song    int64
		playing bool
		at      time.Duration
	}{
		{netease.TogetherNext, 2, true, 0},
		{netease.TogetherPause, 2, false, 7 * time.Second},
		{netease.TogetherPlay, 2, true, 8 * time.Second},
		{netease.TogetherProgress, 2, true, 40 * time.Second},
	} {
		c.advance(3 * time.Second)
		remote(f, c, step.kind, step.song, step.playing, step.at, int64(i+3))
		got, err := s.Poll(Local{Song: 1, Playing: true})
		if err != nil || got == nil || !got.Command || got.Song != step.song || got.Playing != step.playing || got.Position != step.at {
			t.Fatalf("%s: %+v %v", step.kind, got, err)
		}
		c.advance(time.Second)
		if again, _ := s.Poll(Local{Song: 2, Playing: step.playing}); again != nil {
			t.Fatalf("%s followed twice: %+v", step.kind, again)
		}
	}
}

// Until our own command shows in the room, a state from before it would
// undo it here, and is not followed.
func TestStaleStateDoesNotUndoOurs(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: 1, Playing: true, Queue: []int64{1, 2}})
	c.advance(time.Second)
	remote(f, c, netease.TogetherPlay, 1, true, 0, 1)
	s.Poll(Local{Song: 1, Playing: true})
	old := *f.snap.Command

	c.advance(time.Second)
	if err := s.Changed(Local{Song: 2, Playing: true, Queue: []int64{1, 2}}, false); err != nil {
		t.Fatal(err)
	}
	f.snap.Command = &old // NetEase has not taken ours yet
	c.advance(time.Second)
	if got, _ := s.Poll(Local{Song: 2, Playing: true}); got != nil {
		t.Fatalf("followed a state from before ours: %+v", got)
	}
	c.advance(echoWait)
	if got, _ := s.Poll(Local{Song: 2, Playing: true}); got != nil {
		t.Fatalf("followed an old command once ours timed out: %+v", got)
	}
	// The other member acting after ours is followed at once.
	s.Changed(Local{Song: 1, Playing: true, Queue: []int64{1, 2}}, false)
	f.snap.Command = &old
	c.advance(time.Second)
	remote(f, c, netease.TogetherPause, 1, false, 5*time.Second, 2)
	if got, _ := s.Poll(Local{Song: 1, Playing: true}); got == nil || got.Playing {
		t.Fatalf("other's later pause: %+v", got)
	}
}

// What the listener does here goes to the room as the command it is.
func TestChangedSendsWhatHappened(t *testing.T) {
	s, f, c := newSession()
	q := []int64{1, 2}
	s.Create(Local{Song: 1, Playing: true, Queue: q})
	s.Poll(Local{Song: 1, Playing: true, Queue: q})
	for _, step := range []struct {
		l    Local
		seek bool
		want string
	}{
		{Local{Song: 1, Playing: false, Position: 5 * time.Second, Queue: q}, false, netease.TogetherPause},
		{Local{Song: 1, Playing: false, Position: 5 * time.Second, Queue: q}, false, ""},
		{Local{Song: 1, Playing: true, Position: 5 * time.Second, Queue: q}, false, netease.TogetherPlay},
		{Local{Song: 1, Playing: true, Position: 60 * time.Second, Queue: q}, true, netease.TogetherProgress},
		{Local{Song: 2, Playing: true, Queue: q}, true, netease.TogetherGoto},
	} {
		c.advance(time.Second)
		n := len(f.sent)
		if err := s.Changed(step.l, step.seek); err != nil {
			t.Fatal(err)
		}
		if step.want == "" {
			if len(f.sent) != n {
				t.Fatalf("sent %+v for no change", f.sent[n:])
			}
			continue
		}
		if len(f.sent) != n+1 {
			t.Fatalf("%s: sent %d", step.want, len(f.sent)-n)
		}
		r := f.sent[n]
		if r.Type != step.want || r.Song != step.l.Song || r.Playing != step.l.Playing || r.Progress != step.l.Position || r.Seq != int64(n+1) {
			t.Fatalf("%s: sent %+v", step.want, r)
		}
		if got, _ := s.Poll(step.l); got != nil {
			t.Fatalf("%s came back as something to follow: %+v", step.want, got)
		}
	}
	if len(f.replaced) != 1 {
		t.Fatalf("list sent again unchanged: %v", f.replaced)
	}
}

// A song the room has not got goes into its list before the room goes to
// it, the other member's version kept and ours one up.
func TestNewSongSharedFirst(t *testing.T) {
	s, f, c := newSession()
	s.Join(link(room, other))
	f.snap.List = &netease.TogetherList{Display: tids([]int64{5, 6}), Mode: netease.TogetherOrderLoop,
		Versions: []netease.TogetherVersion{{UserID: other, Version: 3}, {UserID: me, Version: 1}}}
	remote(f, c, netease.TogetherPlay, 5, true, 0, 1)
	s.Poll(Local{})
	c.advance(time.Second)
	if err := s.Changed(Local{Song: 9, Playing: true, Queue: []int64{5, 6}}, false); err != nil {
		t.Fatal(err)
	}
	if len(f.replaced) != 1 || !reflect.DeepEqual(f.replaced[0], []int64{5, 6, 9}) {
		t.Fatalf("replaced %v", f.replaced)
	}
	want := []netease.TogetherVersion{{UserID: other, Version: 3}, {UserID: me, Version: 2}}
	if !reflect.DeepEqual(f.versions[0], want) {
		t.Fatalf("versions %v", f.versions[0])
	}
	if last := f.sent[len(f.sent)-1]; last.Type != netease.TogetherGoto || last.Song != 9 || last.Former != 5 {
		t.Fatalf("sent %+v", last)
	}
}

// The other member's new list is followed once; ours coming back is not.
func TestListFollowedOnce(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: 1, Playing: true, Queue: []int64{1, 2}})
	c.advance(time.Second)
	// The phone joining puts its own list in, with the start command
	// NetEase signs with the creator's id, which is not to be followed.
	f.snap.List = &netease.TogetherList{Display: tids([]int64{7, 8, 9}), Mode: netease.TogetherOrderLoop}
	f.snap.Command = &netease.TogetherCommand{UserID: me, CommandType: netease.TogetherPlay, PlayStatus: netease.TogetherPlay, TargetSongID: 7}
	got, err := s.Poll(Local{Song: 1, Playing: true})
	if err != nil || got == nil || got.Command || !reflect.DeepEqual(got.Queue, []int64{7, 8, 9}) {
		t.Fatalf("joiner's list: %+v %v", got, err)
	}
	c.advance(time.Second)
	if again, _ := s.Poll(Local{Song: 1, Playing: true}); again != nil {
		t.Fatalf("list followed twice: %+v", again)
	}
}

// Random play shares its order, and follows the room's.
func TestRandomOrder(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: 1, Playing: true, Queue: []int64{1, 2, 3}, Shuffled: []int64{3, 1, 2}, Mode: netease.TogetherRandom})
	if f.modes[0] != netease.TogetherRandom || !reflect.DeepEqual(f.snap.List.Random, tids([]int64{3, 1, 2})) {
		t.Fatalf("shared %v %+v", f.modes, f.snap.List)
	}
	c.advance(time.Second)
	f.snap.List = &netease.TogetherList{Display: tids([]int64{1, 2, 3}), Random: tids([]int64{2, 3, 1}), Mode: netease.TogetherRandom}
	got, _ := s.Poll(Local{Song: 1, Playing: true})
	if got == nil || !reflect.DeepEqual(got.Shuffled, []int64{2, 3, 1}) || got.Mode != netease.TogetherRandom {
		t.Fatalf("follow %+v", got)
	}
}

// Moving to something that cannot be shared pauses the room where its song
// had got to.
func TestUnshareablePausesRoom(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: 1, Playing: true, Position: 10 * time.Second, Queue: []int64{1}})
	c.advance(5 * time.Second)
	if err := s.Changed(Local{}, false); err != nil {
		t.Fatal(err)
	}
	r := f.sent[len(f.sent)-1]
	if r.Type != netease.TogetherPause || r.Song != 1 || r.Playing || r.Progress != 15*time.Second {
		t.Fatalf("sent %+v", r)
	}
	if err := s.Changed(Local{}, false); err != nil || len(f.sent) != 2 {
		t.Fatalf("paused twice: %v %+v", err, f.sent)
	}
}

// Heartbeats keep NetEase's pace, between 5 s and a minute.
func TestHeartbeatPace(t *testing.T) {
	s, f, c := newSession()
	f.beat.Next = 10 * time.Second
	s.Create(Local{Song: 1, Playing: true, Queue: []int64{1}})
	for i := 0; i < 25; i++ {
		c.advance(time.Second)
		s.Poll(Local{Song: 1, Playing: true})
	}
	if len(f.beats) != 3 { // at creation, then at 10 s and 20 s
		t.Fatalf("beats %d", len(f.beats))
	}
}

// A room gone, by its status or by NetEase refusing it, ends the session.
func TestRoomEnds(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: 1, Playing: true, Queue: []int64{1}})
	c.advance(statusEvery)
	f.status = netease.TogetherState{}
	if _, err := s.Poll(Local{}); !errors.Is(err, ErrEnded) {
		t.Fatalf("status gone: %v", err)
	}
	if _, in := s.Room(); in {
		t.Fatal("still in the room")
	}

	s, f, _ = newSession()
	s.Create(Local{Song: 1, Playing: true, Queue: []int64{1}})
	f.syncErr = &netease.TogetherError{Code: 488}
	if _, err := s.Poll(Local{}); !errors.Is(err, ErrEnded) {
		t.Fatalf("488: %v", err)
	}
	if _, in := s.Room(); in {
		t.Fatal("still in the room after 488")
	}
}

// Failing calls wait longer each time, up to 30 s, and a good one goes
// back to a second.
func TestDelayBacksOff(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: 1, Playing: true, Queue: []int64{1}})
	f.syncErr = errors.New("offline")
	var got []time.Duration
	for i := 0; i < 7; i++ {
		c.advance(time.Second)
		s.Poll(Local{})
		got = append(got, s.Delay())
	}
	want := []time.Duration{2, 4, 8, 16, 30, 30, 30}
	for i := range want {
		if got[i] != want[i]*time.Second {
			t.Fatalf("delays %v", got)
		}
	}
	f.syncErr = nil
	c.advance(time.Second)
	if _, err := s.Poll(Local{}); err != nil || s.Delay() != time.Second {
		t.Fatalf("after: %v %s", err, s.Delay())
	}
}

// The creator's player moves on at a song's end; with the creator gone,
// the lowest id's.
func TestLeader(t *testing.T) {
	s, _, _ := newSession()
	if !s.Leader() {
		t.Fatal("no room: not leader")
	}
	s.Create(Local{})
	if !s.Leader() {
		t.Fatal("creator: not leader")
	}
	s, _, _ = newSession()
	s.Join(link(room, other))
	if s.Leader() {
		t.Fatal("joiner: leader")
	}
	s.mu.Lock()
	s.room.Members = []netease.TogetherUser{{UserID: me}, {UserID: other}}
	s.room.Creator = 1
	s.mu.Unlock()
	if !s.Leader() {
		t.Fatal("lowest id with the creator gone: not leader")
	}
}

// After a restart the room the account is in is taken up whole, our own
// last command of before followed too.
func TestRestore(t *testing.T) {
	s, f, c := newSession()
	f.Create()
	f.snap.List = &netease.TogetherList{Display: tids([]int64{1, 2}), Mode: netease.TogetherOrderLoop}
	f.snap.Command = &netease.TogetherCommand{UserID: me, CommandType: netease.TogetherGoto, PlayStatus: netease.TogetherPause,
		TargetSongID: 2, Progress: 3000, ClientSeq: 9, ServerSeq: c.server().UnixMilli()}
	r, in, err := s.Restore()
	if err != nil || !in || r.ID != room {
		t.Fatalf("restore %+v %v %v", r, in, err)
	}
	got, _ := s.Poll(Local{})
	if got == nil || !got.Command || got.Song != 2 || got.Playing || got.Position != 3*time.Second {
		t.Fatalf("follow %+v", got)
	}
	// Numbering goes on above what the account sent before.
	s.Changed(Local{Song: 2, Playing: true, Position: 3 * time.Second, Queue: []int64{1, 2}}, false)
	if r := f.sent[len(f.sent)-1]; r.Seq != 10 {
		t.Fatalf("seq %d", r.Seq)
	}
}

func TestLeave(t *testing.T) {
	s, f, _ := newSession()
	s.Create(Local{})
	tot, err := s.Leave()
	if err != nil || tot.Songs != 4 || len(f.ended) != 1 {
		t.Fatalf("leave %+v %v %v", tot, err, f.ended)
	}
	if _, in := s.Room(); in {
		t.Fatal("still in the room")
	}
	if _, err := s.Join(link(room, other)); err != nil {
		t.Fatalf("join after leaving: %v", err)
	}
	if _, err := s.Join(link("other_2", other)); !errors.Is(err, ErrInRoom) {
		t.Fatalf("second join: %v", err)
	}
}
