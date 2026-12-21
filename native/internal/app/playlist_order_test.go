package app

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// orderTestApp shows the listener's playlist 10, of five songs, and hands
// the moves it sends to calls, each answered from answers.
func orderTestApp(t *testing.T) (a *app, calls chan orderMove, answers chan error) {
	t.Helper()
	calls, answers = make(chan orderMove, 4), make(chan error, 4)
	fetched, mine := fetchPlaylist, movePlaylistSongs
	t.Cleanup(func() { fetchPlaylist, movePlaylistSongs = fetched, mine })
	a = editTestApp()
	var tracks []netease.Track
	var ids []int64
	for i := int64(1); i <= 5; i++ {
		tracks = append(tracks, netease.Track{ID: i, Name: fmt.Sprintf("歌曲 %d", i), Artists: []netease.Artist{{Name: "歌手"}}, Duration: 200000})
		ids = append(ids, i)
	}
	a.playlists[10].Tracks = tracks
	a.motion = motionOff
	movePlaylistSongs = func(_ int64, songs []int64, before int64) ([]int64, error) {
		calls <- orderMove{songs, before}
		if err := <-answers; err != nil {
			return nil, err
		}
		ids, _ = netease.MoveIDs(ids, songs, before)
		return ids, nil
	}
	fetchPlaylist = func(int64) (*netease.Playlist, error) {
		return &netease.Playlist{ID: 10, Name: "通勤", Tracks: tracks}, nil
	}
	return a, calls, answers
}

func listed(a *app) (ids []int64) {
	for _, tr := range a.playlists[10].Tracks {
		ids = append(ids, tr.ID)
	}
	return ids
}

func wantCall(t *testing.T, calls chan orderMove, songs []int64, before int64) {
	t.Helper()
	select {
	case m := <-calls:
		if !slices.Equal(m.songs, songs) || m.before != before {
			t.Fatalf("sent %+v, want %v before %d", m, songs, before)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing sent")
	}
}

// dragSong drags the row of song from to to a little under the row of song to.
func dragSong(t *testing.T, tt *ui.Tester, from, to string) {
	t.Helper()
	f, ok := tt.Find(from)
	g, ok2 := tt.Find(to)
	if !ok || !ok2 {
		t.Fatalf("no rows %q, %q in %q", from, to, tt.Texts())
	}
	y := g.Y + g.H/2 + 8
	tt.Press(f.X, f.Y+f.H/2)
	for k := 1; k <= 4; k++ {
		tt.Move(f.X, f.Y+f.H/2+(y-f.Y-f.H/2)*float32(k)/4)
	}
	tt.Frame()
	tt.Frame()
	tt.Release(f.X, y)
	tt.Frame()
}

// A song dragged in the listener's own playlist goes there at once, and
// NetEase is told; the press plays nothing.
func TestDragSongInPlaylist(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	dragSong(t, tt, "歌曲 1", "歌曲 3")
	if got := listed(a); !slices.Equal(got, []int64{2, 3, 1, 4, 5}) {
		t.Fatalf("listed %v %+v", got, a.songDrag)
	}
	answers <- nil
	wantCall(t, calls, []int64{1}, 4)
	if a.pl.Current() != nil {
		t.Error("the drag played a song")
	}
}

// Of songs chosen, dragging one moves them all, in their order.
func TestDragChosenSongs(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.startBatch(a.playlists[10])
	a.batch.selected = map[int64]bool{1: true, 3: true}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	dragSong(t, tt, "歌曲 3", "歌曲 4")
	if got := listed(a); !slices.Equal(got, []int64{2, 4, 1, 3, 5}) {
		t.Fatalf("listed %v", got)
	}
	answers <- nil
	wantCall(t, calls, []int64{1, 3}, 5)
	if len(a.batch.selected) != 2 {
		t.Errorf("chosen %v", a.batch.selected)
	}
}

// The liked songs are ordered too, but not while a heart is on its way; a
// move refused keeps the songs liked meanwhile.
func TestOrderLikedSongs(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	pl := a.playlists[10]
	pl.SpecialType = 5
	a.mine = []netease.Playlist{{ID: 10, Name: "小明喜欢的音乐", SpecialType: 5}}
	found := false
	for _, g := range a.playlistDetailsMenu(pl) {
		for _, act := range g {
			found = found || act.label == "调整顺序"
			if act.label == "重命名…" || act.label == "删除歌单…" {
				t.Errorf("offers %s", act.label)
			}
		}
	}
	if !found {
		t.Error("no 调整顺序")
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	dragSong(t, tt, "歌曲 1", "歌曲 3")
	wantCall(t, calls, []int64{1}, 4)
	answers <- errors.New("refused")
	pl.Tracks = slices.Insert(slices.Clone(pl.Tracks), 0, netease.Track{ID: 9, Name: "新的"})
	a.moveAnswered(10, a.orderEdits[10], nil, errors.New("refused"))
	if got := listed(a); !slices.Equal(got, []int64{9, 1, 2, 3, 4, 5}) {
		t.Fatalf("listed %v", got)
	}
	a.likeEdits = map[int64]*likeEdit{9: {}}
	if a.orderable(pl.Tracks) != nil {
		t.Error("ordered with a heart on its way")
	}
}

// Sorted, searched, or not their own, a playlist's songs stay.
func TestNotOrderable(t *testing.T) {
	a, _, _ := orderTestApp(t)
	tracks := a.playlists[10].Tracks
	a.plView.route = a.route
	if a.orderable(tracks) == nil {
		t.Fatal("their own cannot be ordered")
	}
	a.plView.sort = 1
	if a.orderable(tracks) != nil {
		t.Error("sorted by name")
	}
	a.plView.sort, a.plView.query = 0, "歌"
	if a.orderable(tracks) != nil {
		t.Error("searched")
	}
	a.plView.query = ""
	a.mine = a.mine[:1]
	if a.orderable(tracks) != nil {
		t.Error("not theirs")
	}
}

// Let go where it was, or given up with Escape, nothing is sent.
func TestDragGivenUp(t *testing.T) {
	a, calls, _ := orderTestApp(t)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	f, _ := tt.Find("歌曲 1")
	tt.Press(f.X, f.Y+8)
	tt.Move(f.X, f.Y+20)
	tt.Move(f.X, f.Y+10)
	tt.Release(f.X, f.Y+10)
	tt.Frame()
	tt.Press(f.X, f.Y+8)
	tt.Move(f.X, f.Y+30)
	tt.Move(f.X, f.Y+130)
	tt.Frame()
	tt.Frame()
	if !a.songDrag.moving() || a.songDrag.slot != 2 {
		t.Fatalf("dragging %+v", a.songDrag)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Release(f.X, f.Y+130)
	for range 90 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if got := listed(a); !slices.Equal(got, []int64{1, 2, 3, 4, 5}) || len(calls) != 0 || a.songDrag.on {
		t.Fatalf("listed %v, sent %d, %+v", got, len(calls), a.songDrag)
	}
}

// The songs the one dragged passes make room for it where it goes, and it
// settles there.
func TestDragMakesRoom(t *testing.T) {
	a, _, answers := orderTestApp(t)
	a.motion = motionFull
	answers <- nil
	tt := ui.NewTester(a.view, 1200, 900)
	tick := func(n int) {
		for range n {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	tick(60)
	f, _ := tt.Find("歌曲 2")
	tt.Press(f.X, f.Y+8)
	tt.Move(f.X, f.Y+20)
	tt.Move(f.X, f.Y+8+2*songRowH)
	tick(60)
	for i, want := range []int{0, 0, -1, -1, 0} {
		if got := a.songDrag.part(i); got != want {
			t.Errorf("song %d stands %d aside, want %d", i+1, got, want)
		}
	}
	tt.Release(f.X, f.Y+8+2*songRowH)
	tick(2)
	if !a.songDrag.settling {
		t.Fatal("does not settle")
	}
	tick(90)
	if a.songDrag.on {
		t.Fatalf("settles on: %+v", a.songDrag)
	}
	g, ok := tt.Find("歌曲 2")
	if d := g.Y - f.Y; !ok || d < 2*songRowH-1 || d > 2*songRowH+1 {
		t.Errorf("settled %v lower, %v", d, ok)
	}
}

// Moves go one at a time, the next once the one before is kept.
func TestMovesGoOneByOne(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.moveSongs(10, []int64{5}, netease.AtTop)
	a.moveSongs(10, []int64{1}, netease.AtEnd)
	wantCall(t, calls, []int64{5}, netease.AtTop)
	select {
	case m := <-calls:
		t.Fatalf("%+v went before the one before it was kept", m)
	case <-time.After(50 * time.Millisecond):
	}
	answers <- nil
	e := a.orderEdits[10]
	a.moveAnswered(10, e, []int64{5, 1, 2, 3, 4}, nil)
	wantCall(t, calls, []int64{1}, netease.AtEnd)
	answers <- nil
	a.profile = nil // the sidebar is not asked for
	a.moveAnswered(10, e, []int64{5, 2, 3, 4, 1}, nil)
	if a.orderEdits[10] != nil || a.loadingPl[10] {
		t.Error("not done, or asked for again though it is in order")
	}
	if got := listed(a); !slices.Equal(got, []int64{5, 2, 3, 4, 1}) {
		t.Fatalf("listed %v", got)
	}
}

// Refused, the songs go back, what was still to be moved is dropped, and the
// playlist is asked for again.
func TestMoveRefused(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.moveSongs(10, []int64{5}, netease.AtTop)
	a.moveSongs(10, []int64{1}, netease.AtEnd)
	wantCall(t, calls, []int64{5}, netease.AtTop)
	answers <- errors.New("refused")
	a.moveAnswered(10, a.orderEdits[10], nil, errors.New("refused"))
	if got := listed(a); !slices.Equal(got, []int64{1, 2, 3, 4, 5}) {
		t.Fatalf("listed %v", got)
	}
	if a.toast == "" || !a.loadingPl[10] || a.orderEdits[10] != nil {
		t.Errorf("toast %q, asked again %v", a.toast, a.loadingPl[10])
	}
	select {
	case m := <-calls:
		t.Errorf("the move after it went: %+v", m)
	case <-time.After(50 * time.Millisecond):
	}
}

// Changed elsewhere meanwhile, the playlist is asked for again.
func TestMoveInAChangedPlaylist(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.moveSongs(10, []int64{5}, netease.AtTop)
	wantCall(t, calls, []int64{5}, netease.AtTop)
	answers <- nil
	a.profile = nil
	a.moveAnswered(10, a.orderEdits[10], []int64{5, 2, 1, 3, 4}, nil)
	if !a.loadingPl[10] {
		t.Error("not asked for again")
	}
}

func TestListedIn(t *testing.T) {
	tracks := []netease.Track{{ID: 1}, {ID: 3}}
	if !listedIn(tracks, []int64{1, 2, 3}) {
		t.Error("a song not listed is in the way")
	}
	if listedIn(tracks, []int64{3, 2, 1}) || listedIn(tracks, []int64{1, 2}) {
		t.Error("in another order")
	}
}
