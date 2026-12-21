// Package together keeps a player in step with a NetEase 一起听 room: what
// the listener does here goes to the room, and what the other member does
// comes back as what to play. It knows nothing of the player itself: the
// app tells it what plays (Local) and does what it answers (Follow).
//
// NetEase pushes nothing to a third party. The app calls Poll every Delay,
// which asks for the room's state, now and then for its members, and
// keeps it alive with heartbeats at the pace NetEase asks for.
package together

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"netease-music-mygo/internal/netease"
)

// API is the room's calls: NetEase's (NetEase), or a fake in tests.
type API interface {
	Status() (netease.TogetherState, error)
	Create() (netease.TogetherRoom, error)
	Accept(room string, inviter int64) (netease.TogetherRoom, error)
	Sync(room string) (netease.TogetherSnapshot, error)
	Heartbeat(room string, song int64, playing bool, pos time.Duration) (netease.TogetherBeat, error)
	Send(room string, r netease.TogetherReport) error
	Replace(room string, display, random []int64, mode string, versions []netease.TogetherVersion) error
	End(room string) (netease.TogetherTotals, error)
}

// Local is what plays here, of what can be shared: NetEase songs, not
// local files, private cloud songs or podcasts.
type Local struct {
	Song     int64 // 0 when what plays cannot be shared, or nothing does
	Playing  bool
	Position time.Duration
	Queue    []int64 // the songs to share, in listed order
	Shuffled []int64 // in the order they play, when Mode is random
	Mode     string  // netease.TogetherOrderLoop, SingleLoop or Random
}

// Follow is what the room asks of the player here.
type Follow struct {
	// Queue, when not nil, is the room's list to play from now on, with
	// Shuffled its order when Mode is random.
	Queue    []int64
	Shuffled []int64
	Mode     string
	// With Command set: play Song from Position, playing or paused.
	Command  bool
	Song     int64
	Playing  bool
	Position time.Duration
}

// Room is the room the listener is in.
type Room struct {
	ID        string
	Creator   int64
	Members   []netease.TogetherUser
	Connected bool // somebody else has come in
}

// ErrEnded is the room being gone: ended by the other member, lapsed, or
// left from another device. The session is then in no room.
var ErrEnded = errors.New("together: the room has ended")

// ErrInRoom is the account being in another room already.
var ErrInRoom = errors.New("together: already in a room")

const (
	pollEvery   = time.Second
	statusEvery = 5 * time.Second
	beatEvery   = 30 * time.Second // until NetEase says otherwise
	echoWait    = 10 * time.Second // how long our own command may take to show
	maxDelay    = 30 * time.Second
)

// Session is the listener's part in one room at a time. Its methods may be
// called from any goroutine; they wait for each other.
type Session struct {
	api API
	me  int64
	now func() time.Time

	mu       sync.Mutex
	room     Room
	full     bool  // the next Poll hands over the whole room
	seq      int64 // the last clientSeq sent
	sentMax  int64 // the highest clientSeq sent this session
	newest   int64 // the newest serverSeq taken
	awaiting *echo
	listKey  string
	versions []netease.TogetherVersion
	last     struct {
		song    int64
		playing bool
		pos     time.Duration // at, by this machine's clock
		at      time.Time
	}
	skew       time.Duration // NetEase's clock less this machine's
	beat       time.Duration
	nextBeat   time.Time
	nextStatus time.Time
	failures   int
}

// echo is a command sent and not yet seen back in the room.
type echo struct {
	seq int64
	at  time.Time
}

// New starts a session for the account me, in no room. now is the clock,
// time.Now outside tests.
func New(api API, me int64, now func() time.Time) *Session {
	return &Session{api: api, me: me, now: now}
}

// Room is the room the listener is in, and whether there is one.
func (s *Session) Room() (Room, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.room
	r.Members = slices.Clone(r.Members)
	return r, r.ID != ""
}

// Leader reports whether the player here moves on when a song ends by
// itself: the creator's does, or, the creator gone, the lowest id's. The
// other waits for the room, so the two do not each skip a song.
func (s *Session) Leader() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return true
	}
	lowest := s.me
	for _, m := range s.room.Members {
		if int64(m.UserID) == s.room.Creator {
			return s.room.Creator == s.me
		}
		lowest = min(lowest, int64(m.UserID))
	}
	return lowest == s.me
}

// Delay is how long to wait before the next Poll: a second, longer after
// failures.
func (s *Session) Delay() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := pollEvery
	for i := 0; i < s.failures && d < maxDelay; i++ {
		d *= 2
	}
	return min(d, maxDelay)
}

// Restore finds the room the account is in already, as after a restart,
// and reports whether there is one. The next Poll hands it over whole.
func (s *Session) Restore() (Room, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.api.Status()
	if err != nil || !st.InRoom || st.Room.RoomID == "" {
		return Room{}, false, err
	}
	s.attach(st.Room, st.Status)
	s.full = true
	return s.room, true, nil
}

// Create opens a room with the listener in it, sharing l. A room the
// account is in already is taken up instead.
func (s *Session) Create(l Local) (Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID != "" {
		return s.room, ErrInRoom
	}
	st, err := s.api.Status()
	if err != nil {
		return Room{}, err
	}
	if st.InRoom && st.Room.RoomID != "" {
		s.attach(st.Room, st.Status)
		s.full = true
		return s.room, nil
	}
	r, err := s.api.Create()
	if err != nil {
		return Room{}, err
	}
	s.attach(r, "")
	// A heartbeat at once: a room nobody beats for is not one others join.
	if l.Song > 0 {
		s.heartbeat(l.Song, l.Playing, l.Position)
		if err := s.share(l); err != nil {
			return s.room, err
		}
		if err := s.send(netease.TogetherGoto, l); err != nil {
			return s.room, err
		}
	}
	return s.room, nil
}

// Join comes into the room a shared link asks the listener to. The next
// Poll hands the room over whole.
func (s *Session) Join(link string) (Room, error) {
	id, inviter, err := netease.ParseTogetherLink(link)
	if err != nil {
		return Room{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID != "" {
		return s.room, ErrInRoom
	}
	st, err := s.api.Status()
	if err != nil {
		return Room{}, err
	}
	if st.InRoom && st.Room.RoomID != "" && st.Room.RoomID != id {
		return Room{}, ErrInRoom
	}
	r, status := st.Room, st.Status
	if !st.InRoom {
		if r, err = s.api.Accept(id, inviter); err != nil {
			return Room{}, err
		}
		if r.RoomID == "" {
			r.RoomID = id
		}
		status = "CONNECTED" // the inviter is in it
	}
	s.attach(r, status)
	s.full = true
	return s.room, nil
}

// Leave leaves the room, which may end it, and returns what NetEase counted
// of it. The session is in no room after, whatever NetEase answers.
func (s *Session) Leave() (netease.TogetherTotals, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return netease.TogetherTotals{}, nil
	}
	id := s.room.ID
	s.reset()
	return s.api.End(id)
}

// Forget drops the room here without telling NetEase, as when the account
// signs out.
func (s *Session) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reset()
}

// Changed tells the room what the listener just did here, l being what
// plays after: another song, play or pause, a seek (seek true), or a change
// to what is queued. Changes the room asked for (Follow) are not to be
// told back.
func (s *Session) Changed(l Local, seek bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return nil
	}
	if l.Song == 0 {
		// Something that cannot be shared: the room pauses on the last song.
		if s.last.song != 0 && s.last.playing {
			return s.fail(s.send(netease.TogetherPause, Local{Song: s.last.song, Position: s.lastPos()}))
		}
		return nil
	}
	if err := s.share(l); err != nil {
		return s.fail(err)
	}
	kind := ""
	switch {
	case l.Song != s.last.song:
		kind = netease.TogetherGoto
	case seek:
		kind = netease.TogetherProgress
	case l.Playing != s.last.playing:
		kind = netease.TogetherPause
		if l.Playing {
			kind = netease.TogetherPlay
		}
	}
	if kind == "" {
		return nil
	}
	if err := s.send(kind, l); err != nil {
		return s.fail(err)
	}
	s.heartbeat(l.Song, l.Playing, l.Position)
	return nil
}

// Poll asks for the room and returns what the player here is to do, nil
// for nothing. l is what plays here, for the heartbeat. ErrEnded is the
// room gone; other errors are passing, and lengthen Delay.
func (s *Session) Poll(l Local) (*Follow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return nil, nil
	}
	now := s.now()
	if !now.Before(s.nextStatus) {
		st, err := s.api.Status()
		if err != nil {
			return nil, s.fail(err)
		}
		if !st.InRoom || st.Room.RoomID != s.room.ID {
			s.reset()
			return nil, ErrEnded
		}
		s.attach(st.Room, st.Status)
		s.nextStatus = now.Add(statusEvery)
	}
	snap, err := s.api.Sync(s.room.ID)
	if err != nil {
		return nil, s.fail(err)
	}
	f, c := s.take(snap, now)
	if !now.Before(s.nextBeat) {
		song, playing, pos := l.Song, l.Playing, l.Position
		if song == 0 {
			song, playing, pos = s.last.song, false, s.lastPos()
		}
		if c != nil {
			song, playing, pos = f.Song, f.Playing, c.Position(now.Add(s.skew))
		}
		if song > 0 {
			// Before the position is worked out: it learns NetEase's clock.
			s.heartbeat(song, playing, pos)
		}
	}
	if c != nil {
		f.Position = c.Position(s.now().Add(s.skew))
		s.remember(f.Song, f.Playing, f.Position)
	}
	s.failures = 0
	return f, nil
}

// take reads the room's state and returns what is new in it for the
// player here, with the command to follow, if any, for its position.
func (s *Session) take(snap netease.TogetherSnapshot, now time.Time) (*Follow, *netease.TogetherCommand) {
	var f Follow
	full := s.full
	s.full = false
	if l := snap.List; l != nil {
		s.versions = l.Versions
		display, random := ids(l.Display), ids(l.Random)
		if key := listKey(display, random, l.Mode); key != s.listKey || full {
			s.listKey = key
			f.Queue, f.Mode = display, l.Mode
			if f.Queue == nil {
				f.Queue = []int64{}
			}
			if l.Mode == netease.TogetherRandom {
				f.Shuffled = random
			}
		}
	}
	var cmd *netease.TogetherCommand
	if c := snap.Command; c != nil && c.TargetSongID > 0 &&
		(c.PlayStatus == netease.TogetherPlay || c.PlayStatus == netease.TogetherPause) {
		if s.follows(*c, now, full) {
			f.Command = true
			f.Song = int64(c.TargetSongID)
			f.Playing = c.PlayStatus == netease.TogetherPlay
			cmd = c
		}
	}
	if f.Queue == nil && !f.Command {
		return nil, nil
	}
	return &f, cmd
}

// follows reports whether the player here is to do what c says.
func (s *Session) follows(c netease.TogetherCommand, now time.Time, full bool) bool {
	mine := int64(c.UserID) == s.me && c.ClientSeq <= s.sentMax && s.sentMax > 0
	if int64(c.UserID) == s.me {
		s.seq = max(s.seq, c.ClientSeq)
	}
	if s.awaiting != nil {
		switch {
		case mine && c.ClientSeq >= s.awaiting.seq:
			// Our own, back: what plays here is it already.
			s.awaiting = nil
			s.newest = max(s.newest, c.ServerSeq)
			return false
		case !mine && c.ServerSeq > s.newest:
			// The other member did something after.
			s.awaiting = nil
		case now.Sub(s.awaiting.at) < echoWait:
			// A state from before ours took: it would undo ours here.
			return false
		default:
			s.awaiting = nil
		}
	}
	if full {
		s.newest = max(s.newest, c.ServerSeq)
		return true
	}
	if c.ServerSeq == 0 || c.ServerSeq <= s.newest {
		// The command a room starts with, or one taken already.
		return false
	}
	s.newest = c.ServerSeq
	return !mine
}

// share puts l's queue in the room when it is not what the room has.
func (s *Session) share(l Local) error {
	queue := l.Queue
	if !slices.Contains(queue, l.Song) {
		queue = append(slices.Clone(queue), l.Song)
	}
	random := l.Shuffled
	if l.Mode != netease.TogetherRandom || random == nil {
		random = queue
	}
	mode := l.Mode
	if mode == "" {
		mode = netease.TogetherOrderLoop
	}
	key := listKey(queue, random, mode)
	if key == s.listKey {
		return nil
	}
	versions := make([]netease.TogetherVersion, 0, len(s.versions)+1)
	own := int64(0)
	for _, v := range s.versions {
		if int64(v.UserID) == s.me {
			own = v.Version
		} else {
			versions = append(versions, v)
		}
	}
	versions = append(versions, netease.TogetherVersion{UserID: netease.TogetherID(s.me), Version: own + 1})
	if err := s.api.Replace(s.room.ID, queue, random, mode, versions); err != nil {
		return err
	}
	s.versions, s.listKey = versions, key
	return nil
}

// send sends one command of l, and waits for it to come back.
func (s *Session) send(kind string, l Local) error {
	s.seq++
	r := netease.TogetherReport{Type: kind, Former: s.last.song, Song: l.Song,
		Playing: l.Playing, Progress: l.Position, Seq: s.seq}
	if err := s.api.Send(s.room.ID, r); err != nil {
		return err
	}
	s.sentMax = max(s.sentMax, s.seq)
	s.awaiting = &echo{seq: s.seq, at: s.now()}
	s.remember(l.Song, l.Playing, l.Position)
	return nil
}

// remember takes song at pos, playing or not, as what plays in the room.
func (s *Session) remember(song int64, playing bool, pos time.Duration) {
	s.last.song, s.last.playing, s.last.pos, s.last.at = song, playing, pos, s.now()
}

// lastPos is where the room's song is now, as far as the session knows.
func (s *Session) lastPos() time.Duration {
	if !s.last.playing {
		return s.last.pos
	}
	return s.last.pos + s.now().Sub(s.last.at)
}

// heartbeat tells the room what plays here, and learns NetEase's pace and
// clock from its answer. A failed one is tried again at the next Poll.
func (s *Session) heartbeat(song int64, playing bool, pos time.Duration) {
	sent := s.now()
	b, err := s.api.Heartbeat(s.room.ID, song, playing, pos)
	if err != nil {
		return
	}
	got := s.now()
	if b.Next > 0 {
		s.beat = min(max(b.Next, 5*time.Second), time.Minute)
	}
	if !b.Server.IsZero() {
		s.skew = b.Server.Sub(sent.Add(got.Sub(sent) / 2))
	}
	s.nextBeat = got.Add(s.beat)
}

// attach takes r as the room the listener is in.
func (s *Session) attach(r netease.TogetherRoom, status string) {
	if r.RoomID != s.room.ID {
		s.reset()
		s.room.ID = r.RoomID
	}
	s.room.Creator = int64(r.CreatorID)
	if r.Users != nil {
		s.room.Members = r.Users
	}
	if status != "" {
		s.room.Connected = status == "CONNECTED"
	}
	if s.beat == 0 {
		s.beat = beatEvery
	}
}

// reset puts the session in no room.
func (s *Session) reset() {
	s.room, s.full = Room{}, false
	s.seq, s.sentMax, s.newest, s.awaiting = 0, 0, 0, nil
	s.listKey, s.versions = "", nil
	s.last.song, s.last.playing, s.last.pos, s.last.at = 0, false, 0, time.Time{}
	s.skew, s.beat, s.nextBeat, s.nextStatus, s.failures = 0, 0, time.Time{}, time.Time{}, 0
}

// fail counts err as a failed call; a room NetEase says is gone ends here.
func (s *Session) fail(err error) error {
	if err == nil {
		return nil
	}
	var te *netease.TogetherError
	if errors.As(err, &te) && te.Gone() {
		s.reset()
		return ErrEnded
	}
	s.failures++
	return err
}

func ids(list []netease.TogetherID) []int64 {
	if list == nil {
		return nil
	}
	out := make([]int64, len(list))
	for i, id := range list {
		out[i] = int64(id)
	}
	return out
}

// listKey is what tells one room list from another. Out of random play the
// shuffled order means nothing, and NetEase sends none back.
func listKey(display, random []int64, mode string) string {
	var b strings.Builder
	b.WriteString(mode)
	write := func(list []int64) {
		b.WriteByte('|')
		for _, id := range list {
			b.WriteString(strconv.FormatInt(id, 10))
			b.WriteByte(',')
		}
	}
	write(display)
	if mode == netease.TogetherRandom {
		write(random)
	}
	return b.String()
}

// NetEase is the API as NetEase answers it.
func NetEase() API { return netAPI{} }

type netAPI struct{}

func (netAPI) Status() (netease.TogetherState, error) { return netease.TogetherStatus() }
func (netAPI) Create() (netease.TogetherRoom, error)  { return netease.TogetherCreate() }
func (netAPI) Accept(room string, inviter int64) (netease.TogetherRoom, error) {
	return netease.TogetherAccept(room, inviter)
}
func (netAPI) Sync(room string) (netease.TogetherSnapshot, error) { return netease.TogetherSync(room) }
func (netAPI) Heartbeat(room string, song int64, playing bool, pos time.Duration) (netease.TogetherBeat, error) {
	return netease.TogetherHeartbeat(room, song, playing, pos)
}
func (netAPI) Send(room string, r netease.TogetherReport) error { return netease.TogetherSend(room, r) }
func (netAPI) Replace(room string, display, random []int64, mode string, versions []netease.TogetherVersion) error {
	return netease.TogetherReplace(room, display, random, mode, versions)
}
func (netAPI) End(room string) (netease.TogetherTotals, error) { return netease.TogetherEnd(room) }

// String shows the room for logs.
func (r Room) String() string {
	return fmt.Sprintf("room %s creator %d members %d connected %v", r.ID, r.Creator, len(r.Members), r.Connected)
}
