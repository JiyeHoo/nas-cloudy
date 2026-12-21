package app

import (
	"context"
	"errors"
	"hash/fnv"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/together"
)

// togetherState is the listener's part in a NetEase 一起听 room: the room
// itself, kept by a together.Session that goroutines drive, and what the
// views show of it. Everything here is read and changed on the main thread;
// the session, whose calls wait on NetEase, only from goroutines.
type togetherState struct {
	s   *together.Session
	gen int // counts rooms and accounts: what an older one answers is dropped

	in   bool
	room together.Room
	busy string // "create", "join", "invite" or "leave" while on its way
	stop chan struct{}
	sent chan togetherReport // what the listener did here, to tell the room

	// unstable is whether NetEase stopped answering for a while.
	unstable bool
	// told is what the room was last told, or asked the player here to
	// do: only what differs from it is told.
	told togetherTold
	// them is where the other member was last known to be, for the two
	// drops on the progress bar.
	them togetherTold
	// fresh is whether the next room state is the first, which is taken
	// as it is, without telling the listener what changed.
	fresh bool
	// natural is whether the song before ended by itself: only the
	// leader tells the room to go on, the other waits for it.
	natural bool
	since   time.Time // when the two came to listen together
	songs   int       // the songs they heard, here

	// The panel.
	open    bool
	song    *netease.Track // the song its menu opened it on, to start from
	pasting bool
	linkBox ui.Handle
	link    string // what was typed or pasted in it
	clip    string // an invitation found on the clipboard as it opened
	friends []netease.MessageUser
	asked   bool // whether friends were asked for, this account
	invited map[int64]bool

	// The dialog that says the room ended.
	endOpen bool
	end     togetherEnd
}

type togetherTold struct {
	song    int64
	playing bool
	pos     time.Duration
	at      time.Time
	list    uint64
}

// at is where t's song is at now.
func (t togetherTold) posAt(now time.Time) time.Duration {
	if !t.playing || t.at.IsZero() {
		return t.pos
	}
	return t.pos + now.Sub(t.at)
}

type togetherReport struct {
	l    together.Local
	seek bool
}

// togetherEnd is what the dialog says of a room that ended.
type togetherEnd struct {
	partner string
	left    bool // the other member left, rather than the listener
	songs   int64
	length  time.Duration
	total   time.Duration // all they listened to together, as NetEase counts
}

// newTogetherSession is the session of an account; tests replace it.
var newTogetherSession = func(me int64) *together.Session {
	return together.New(together.NetEase(), me, time.Now)
}

// togetherSignedIn leaves the room of the account before, here only, and
// finds the room the new one is in already, as after a restart.
func (a *app) togetherSignedIn(prof *netease.Profile) {
	t := &a.together
	a.togetherStop()
	t.gen++
	*t = togetherState{gen: t.gen}
	if prof == nil || isolatedProfile {
		return
	}
	t.s = newTogetherSession(prof.UserID)
	gen, s := t.gen, t.s
	go func() {
		room, ok, _ := s.Restore()
		if !ok {
			return
		}
		a.post(func() {
			if gen == a.together.gen && !a.together.in {
				a.togetherEnter(room, true)
			}
		})
	}()
}

// togetherStop stops talking to the room, without leaving it.
func (a *app) togetherStop() {
	t := &a.together
	if t.stop != nil {
		close(t.stop)
		t.stop = nil
	}
}

// inTogether reports whether the listener is in a room.
func (a *app) inTogether() bool { return a.together.in }

// togetherPartner is the other member, if one has come in.
func (a *app) togetherPartner() (netease.TogetherUser, bool) {
	t := &a.together
	if !t.in || !t.room.Connected {
		return netease.TogetherUser{}, false
	}
	for _, m := range t.room.Members {
		if a.profile == nil || int64(m.UserID) != a.profile.UserID {
			return m, true
		}
	}
	return netease.TogetherUser{}, false
}

// togetherPartnerName is what the other member is called, for what is said.
func (a *app) togetherPartnerName() string {
	if m, ok := a.togetherPartner(); ok && m.Nickname != "" {
		return m.Nickname
	}
	return "对方"
}

// shareable reports whether tr can be played in a room: a NetEase song,
// not a file of the listener's own or a podcast's episode.
func shareable(tr *netease.Track) bool {
	return tr != nil && tr.ID > 0 && tr.ProgramID == 0
}

// togetherMode is the room's play mode for the player's.
func togetherMode(m player.PlayMode) string {
	switch m {
	case player.ModeOne:
		return netease.TogetherSingleLoop
	case player.ModeShuffle:
		return netease.TogetherRandom
	}
	return netease.TogetherOrderLoop
}

// playerMode is the player's mode for the room's.
func playerMode(m string) player.PlayMode {
	switch m {
	case netease.TogetherSingleLoop:
		return player.ModeOne
	case netease.TogetherRandom:
		return player.ModeShuffle
	}
	return player.ModeLoop
}

// togetherLocal is what plays here, of what can be shared.
func (a *app) togetherLocal() together.Local {
	var l together.Local
	if tr := a.pl.Current(); shareable(tr) {
		l.Song = tr.ID
		l.Playing = a.pl.Playing()
		l.Position = a.pl.Position()
	}
	queue := a.pl.Queue()
	for i := range queue {
		if shareable(&queue[i]) {
			l.Queue = append(l.Queue, queue[i].ID)
		}
	}
	l.Mode = togetherMode(a.pl.Mode())
	if l.Mode == netease.TogetherRandom {
		order, _ := a.pl.PlayOrder()
		for _, i := range order {
			if i >= 0 && i < len(queue) && shareable(&queue[i]) {
				l.Shuffled = append(l.Shuffled, queue[i].ID)
			}
		}
	}
	return l
}

// localKey tells the lists of l apart, to share them only when changed.
func localKey(l together.Local) uint64 {
	h := fnv.New64a()
	var b [8]byte
	put := func(n int64) {
		for i := range b {
			b[i] = byte(n >> (8 * i))
		}
		h.Write(b[:])
	}
	for _, id := range l.Queue {
		put(id)
	}
	h.Write([]byte(l.Mode))
	for _, id := range l.Shuffled {
		put(id)
	}
	return h.Sum64()
}

// togetherLeader reports whether me moves the room on when a song ends by
// itself: the creator, or, the creator gone, the member of the lowest id.
func togetherLeader(r together.Room, me int64) bool {
	lowest := me
	for _, m := range r.Members {
		if int64(m.UserID) == r.Creator {
			return r.Creator == me
		}
		lowest = min(lowest, int64(m.UserID))
	}
	return lowest == me
}

// togetherCreate opens a room that plays tr, or what plays when tr is nil,
// and copies its link to send. invite, if not 0, is asked in at once.
func (a *app) togetherCreate(tr *netease.Track, invite int64) {
	t := &a.together
	if t.s == nil || t.busy != "" || t.in {
		return
	}
	if tr != nil && shareable(tr) {
		if cur := a.pl.Current(); cur == nil || cur.ID != tr.ID {
			a.pl.PlayNow(*tr)
		}
	}
	l := a.togetherLocal()
	if l.Song == 0 {
		a.say("together", "这首歌不能一起听，换一首网易云上的歌试试")
		return
	}
	t.busy = "create"
	gen, s := t.gen, t.s
	go func() {
		room, err := s.Create(l)
		if err == nil && invite != 0 {
			err = netease.TogetherInvite(room.ID, invite)
		}
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			if room.ID == "" {
				a.say("together", "没能建好房间，稍后再试")
				return
			}
			a.togetherEnter(room, false)
			if invite != 0 {
				if err != nil {
					a.say("together", "邀请没发出去，可以复制链接发给对方")
					return
				}
				a.together.invited[invite] = true
				a.say("together", "已邀请，对方会在私信里收到")
				return
			}
			a.togetherCopyLink()
		})
	}()
	a.redraw()
}

// togetherLink is the link that asks somebody into the room.
func (a *app) togetherLink() string {
	t := &a.together
	if !t.in || a.profile == nil {
		return ""
	}
	return netease.TogetherLink(t.room.ID, a.profile.UserID, t.told.song)
}

// togetherCopyLink copies the room's link, to send.
func (a *app) togetherCopyLink() {
	if link := a.togetherLink(); link != "" {
		if copyText(link) == nil {
			a.say("together", "邀请链接已复制，发给对方就能一起听")
		}
	}
}

// togetherInvite asks user in, by a private message from NetEase: into the
// room, opened for it when there is none.
func (a *app) togetherInvite(user int64) {
	t := &a.together
	if t.invited[user] || t.busy != "" {
		return
	}
	if !t.in {
		a.togetherCreate(t.song, user)
		return
	}
	t.busy = "invite"
	gen, room := t.gen, t.room.ID
	go func() {
		err := netease.TogetherInvite(room, user)
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			if err != nil {
				a.say("together", "邀请没发出去，可以复制链接发给对方")
				return
			}
			a.together.invited[user] = true
			a.say("together", "已邀请，对方会在私信里收到")
		})
	}()
}

// togetherJoin comes into the room a shared link asks the listener to.
func (a *app) togetherJoin(text string) {
	t := &a.together
	if t.s == nil || t.busy != "" || t.in {
		return
	}
	t.busy = "join"
	gen, s := t.gen, t.s
	go func() {
		room, err := s.Join(expandTogetherLink(text))
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			switch {
			case errors.Is(err, netease.ErrTogetherMulti):
				a.say("together", "这是多人房间的链接，Cloudy 只能加入两个人的一起听")
			case err != nil && room.ID == "":
				a.say("together", "加入失败：链接可能已经过期，请对方重新发一次")
			default:
				a.together.pasting, a.together.link, a.together.clip = false, "", ""
				a.togetherEnter(room, false)
				a.say("together", "已加入一起听，列表换成了房间里的")
			}
		})
	}()
	a.redraw()
}

// expandTogetherLink turns the short link NetEase's apps share into the
// full one it leads to; text with a full link, or none, comes back as it
// is.
func expandTogetherLink(text string) string {
	if _, _, err := netease.ParseTogetherLink(text); err == nil || errors.Is(err, netease.ErrTogetherMulti) {
		return text
	}
	start := strings.Index(text, "http")
	if start < 0 {
		return text
	}
	raw := text[start:]
	if end := strings.IndexAny(raw, " \t\r\n\"'<>，。"); end >= 0 {
		raw = raw[:end]
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(raw)
	if err != nil {
		return text
	}
	resp.Body.Close()
	return resp.Request.URL.String()
}

// togetherLeave leaves the room, which ends it, and says how long the two
// listened.
func (a *app) togetherLeave() {
	t := &a.together
	if !t.in || t.busy == "leave" {
		return
	}
	t.busy = "leave"
	gen, s := t.gen, t.s
	end := a.togetherTally(false)
	go func() {
		totals, _ := s.Leave()
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			if totals.Seconds > 0 {
				end.songs = totals.Songs
				end.length = time.Duration(totals.Seconds) * time.Second
			}
			end.total = time.Duration(totals.AllSeconds) * time.Second
			a.togetherLeft(end)
		})
	}()
	a.redraw()
}

// togetherTally is what was heard together here, for when NetEase says
// nothing of it.
func (a *app) togetherTally(left bool) togetherEnd {
	t := &a.together
	e := togetherEnd{partner: a.togetherPartnerName(), left: left, songs: int64(t.songs)}
	if !t.since.IsZero() {
		e.length = time.Since(t.since)
	}
	return e
}

// togetherLeft is the room gone: the player here plays on by itself.
func (a *app) togetherLeft(end togetherEnd) {
	t := &a.together
	a.togetherStop()
	t.in, t.room, t.open, t.unstable = false, together.Room{}, false, false
	t.told, t.them = togetherTold{}, togetherTold{}
	t.invited = nil
	t.gen++
	if end.songs > 0 || end.length >= time.Minute {
		t.end, t.endOpen = end, true
	} else if end.left {
		a.say("together", end.partner+" 离开了，一起听已结束")
	} else {
		a.say("together", "已退出一起听")
	}
	a.redraw()
}

// togetherEnter takes the listener into room and starts keeping in step
// with it. quiet is for a room found again, as after a restart.
func (a *app) togetherEnter(room together.Room, quiet bool) {
	t := &a.together
	a.togetherStop()
	t.in, t.room, t.fresh, t.natural = true, room, true, false
	if t.invited == nil {
		t.invited = map[int64]bool{}
	}
	if room.Connected {
		t.since, t.songs = time.Now(), 1
	}
	l := a.togetherLocal()
	now := time.Now()
	t.told = togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: now, list: localKey(l)}
	t.them = t.told
	t.stop = make(chan struct{})
	t.sent = make(chan togetherReport, 16)
	go a.togetherLoop(t.gen, t.s, t.stop, t.sent)
	if quiet {
		a.say("together", "一起听还在继续")
	}
	a.redraw()
}

// togetherLoop keeps the room alive and in step: it asks for its state
// every Delay, and tells it what the listener does here, in order.
func (a *app) togetherLoop(gen int, s *together.Session, stop <-chan struct{}, sent <-chan togetherReport) {
	for {
		select {
		case <-stop:
			return
		case r := <-sent:
			s.Changed(r.l, r.seek)
			continue
		case <-time.After(s.Delay()):
		}
		local := make(chan together.Local, 1)
		// Every second: on the main thread, without redrawing the windows
		// for nothing (togetherPolled redraws what changed).
		a.onMain(func() {
			if gen == a.together.gen {
				local <- a.togetherLocal()
			} else {
				local <- together.Local{}
			}
		})
		var l together.Local
		select {
		case <-stop:
			return
		case l = <-local:
		case <-time.After(5 * time.Second):
			continue
		}
		f, err := s.Poll(l)
		room, ok := s.Room()
		slow := s.Delay() > 2*time.Second
		a.onMain(func() { a.togetherPolled(gen, f, err, room, ok, slow) })
	}
}

// togetherPolled takes what the room said.
func (a *app) togetherPolled(gen int, f *together.Follow, err error, room together.Room, ok, slow bool) {
	t := &a.together
	if gen != t.gen || !t.in {
		return
	}
	if errors.Is(err, together.ErrEnded) {
		a.togetherLeft(a.togetherTally(true))
		return
	}
	changed := t.unstable != slow || ok && !sameRoom(t.room, room)
	t.unstable = slow
	if ok {
		was := t.room.Connected
		name := a.togetherPartnerName()
		t.room = room
		switch {
		case room.Connected && !was:
			t.since, t.songs = time.Now(), 1
			a.say("together", a.togetherPartnerName()+" 加入了，现在一起听")
		case !room.Connected && was:
			a.say("together", name+" 离开了，等对方回来")
		}
	}
	if f != nil {
		a.togetherFollow(gen, f, t.fresh)
		t.fresh = false
	}
	if changed {
		a.redraw()
	}
}

// onMain runs fn on the main thread, redrawing nothing: without a window,
// as in tests, it drops fn.
func (a *app) onMain(fn func()) {
	if a.win != nil {
		mygo.RunOnMain(fn)
	}
}

// sameRoom reports whether a and b show the same: the members and whether
// the other has come in.
func sameRoom(a, b together.Room) bool {
	if a.ID != b.ID || a.Connected != b.Connected || len(a.Members) != len(b.Members) {
		return false
	}
	for i := range a.Members {
		if a.Members[i] != b.Members[i] {
			return false
		}
	}
	return true
}

// togetherFollow does what the room asks of the player here: plays its
// list, and its song where the other member is. The tracks of the list
// not in the queue are asked of NetEase first.
func (a *app) togetherFollow(gen int, f *together.Follow, fresh bool) {
	if f.Queue != nil {
		known := map[int64]netease.Track{}
		for _, tr := range a.pl.Queue() {
			known[tr.ID] = tr
		}
		var missing []int64
		for _, id := range append(append([]int64(nil), f.Queue...), f.Song) {
			if _, ok := known[id]; !ok && id > 0 {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			go func() {
				tracks, err := netease.SongDetails(missing)
				a.post(func() {
					if gen != a.together.gen {
						return
					}
					if err != nil && len(tracks) == 0 {
						a.say("together", "房间里的歌没能载入，稍后会再试")
						return
					}
					for _, tr := range tracks {
						known[tr.ID] = tr
					}
					a.togetherPlay(f, known, fresh)
				})
			}()
			return
		}
		a.togetherPlay(f, known, fresh)
		return
	}
	a.togetherPlay(f, nil, fresh)
}

// togetherPlay does f, with the tracks of its list known.
func (a *app) togetherPlay(f *together.Follow, known map[int64]netease.Track, fresh bool) {
	t := &a.together
	now := time.Now()
	cur := a.pl.Current()
	name := a.togetherPartnerName()
	said := ""
	if f.Queue != nil {
		tracks := make([]netease.Track, 0, len(f.Queue))
		index := map[int64]int{}
		for _, id := range f.Queue {
			if tr, ok := known[id]; ok {
				if _, dup := index[id]; !dup {
					index[id] = len(tracks)
					tracks = append(tracks, tr)
				}
			}
		}
		if f.Command {
			if _, ok := index[f.Song]; !ok {
				if tr, ok := known[f.Song]; ok {
					index[f.Song] = len(tracks)
					tracks = append(tracks, tr)
				}
			}
		}
		if len(tracks) > 0 {
			var order []int
			if f.Mode == netease.TogetherRandom {
				for _, id := range f.Shuffled {
					if i, ok := index[id]; ok {
						order = append(order, i)
					}
				}
			}
			start, from, play := 0, a.pl.Position(), a.pl.Playing()
			if f.Command {
				start, from, play = index[f.Song], f.Position, f.Playing
			} else if cur != nil {
				if i, ok := index[cur.ID]; ok {
					start = i
				}
			}
			a.pl.Share(tracks, order, playerMode(f.Mode), start, from, play)
		}
	}
	if f.Command {
		cur = a.pl.Current()
		switch {
		case cur == nil || cur.ID != f.Song:
			i := -1
			for k, tr := range a.pl.Queue() {
				if tr.ID == f.Song {
					i = k
					break
				}
			}
			if i >= 0 {
				a.pl.Go(i, f.Position, f.Playing)
				said = name + " 切到了《" + a.pl.Queue()[i].Name + "》"
			}
			t.songs++
		default:
			if a.pl.Playing() != f.Playing {
				a.pl.SetPlaying(f.Playing)
				said = name + " 暂停了"
				if f.Playing {
					said = name + " 继续播放"
				}
			}
			if d := a.pl.Position() - f.Position; !a.pl.Loading() && (d > 2*time.Second || d < -2*time.Second) {
				a.pl.Seek(f.Position)
				if said == "" {
					said = name + " 跳到了 " + clock(f.Position)
				}
			}
		}
		t.them = togetherTold{song: f.Song, playing: f.Playing, pos: f.Position, at: now}
	}
	l := a.togetherLocal()
	t.told = togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: now, list: localKey(l)}
	if f.Command {
		t.told.song, t.told.playing, t.told.pos = f.Song, f.Playing, f.Position
	}
	if said != "" && !fresh {
		a.say("together", said)
	}
	a.redraw()
}

// togetherNoteLocal tells the room what the listener just did here, as the
// player says something changed: another song, play or pause, a seek, or
// another list. What the room asked for is what it was told already.
func (a *app) togetherNoteLocal() {
	t := &a.together
	if !t.in || t.sent == nil {
		return
	}
	l := a.togetherLocal()
	now := time.Now()
	key := localKey(l)
	seek := false
	switch {
	case l.Song != t.told.song, l.Playing != t.told.playing, key != t.told.list:
	case l.Song != 0 && !a.pl.Loading():
		d := l.Position - t.told.posAt(now)
		if d > 2500*time.Millisecond || d < -2500*time.Millisecond {
			seek = true
			break
		}
		return
	default:
		return
	}
	if l.Song != t.told.song && l.Song != 0 {
		if t.room.Connected {
			t.songs++
		}
		if t.natural && a.profile != nil && !togetherLeader(t.room, a.profile.UserID) {
			// The song before ended by itself: the leader tells the
			// room to go on, and this follows it.
			t.natural = false
			t.told = togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: now, list: key}
			return
		}
	}
	t.natural = false
	t.told = togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: now, list: key}
	if l.Song != 0 {
		t.them = t.told
	}
	select {
	case t.sent <- togetherReport{l: l, seek: seek}:
	default:
	}
}

// togetherCrossfade is how long songs fade into each other: not at all in a
// room, where the two would change songs at different times.
func (a *app) togetherCrossfade() time.Duration {
	if a.together.in {
		return 0
	}
	return a.crossfade()
}

// openTogether opens the panel of 一起听, to start from tr if not in a room.
func (a *app) openTogether(tr *netease.Track) {
	t := &a.together
	if a.profile == nil {
		a.toast = "登录后才能一起听"
		a.openLogin()
		return
	}
	if t.s == nil {
		return
	}
	t.open, t.song, t.pasting, t.link = true, tr, false, ""
	t.clip = ""
	if !t.in {
		if d, err := mygo.Clipboard.ReadFormat(transfer.Text); err == nil {
			if _, _, err := netease.ParseTogetherLink(string(d)); err == nil {
				t.clip = string(d)
			}
		}
	}
	a.loadTogetherFriends()
	a.redraw()
}

// loadTogetherFriends asks for those the listener has private messages
// with, to invite: NetEase has no list of friends to ask for.
func (a *app) loadTogetherFriends() {
	t := &a.together
	if t.asked || a.profile == nil {
		return
	}
	t.asked = true
	if len(a.dm.contacts) > 0 {
		t.friends = friendsOf(a.dm.contacts)
		return
	}
	gen, me := t.gen, a.profile.UserID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		page, err := newPrivateMessageBackend(me).Conversations(ctx, 0)
		if err != nil {
			return
		}
		a.post(func() {
			if gen == a.together.gen {
				a.together.friends = friendsOf(page.Items)
			}
		})
	}()
}

// friendsOf is the people of conversations, the latest first, up to four,
// without NetEase's own accounts.
func friendsOf(convs []netease.PrivateConversation) []netease.MessageUser {
	var out []netease.MessageUser
	for _, c := range convs {
		u := c.User
		if u.UserID <= 0 || u.Nickname == "" || officialAccount(u.UserID) {
			continue
		}
		out = append(out, u)
		if len(out) == 4 {
			break
		}
	}
	return out
}

// officialAccount reports whether id is one of NetEase's accounts that send
// notices, which cannot listen.
func officialAccount(id int64) bool {
	return id == 1 || id == 9003 || id < 10000
}
