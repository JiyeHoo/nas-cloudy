package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The rows of a list with rows leaving are its items and those, each
// before the item that was after it.
func TestLeaveRowOrder(t *testing.T) {
	// Items 0..3 left; one leaving before item 1, two before item 3.
	ls := []*rowLeave{{at: 1, key: "a"}, {at: 3, key: "b"}, {at: 3, key: "c"}}
	want := []any{0, "a", 1, 2, "b", "c", 3}
	for r, w := range want {
		item, l := leaveRow(ls, r)
		got := any(item)
		if l != nil {
			got = l.key
		}
		if got != w {
			t.Errorf("row %d shows %v, want %v", r, got, w)
		}
	}
	// Noted as taken out together, by where they were.
	a := newTestApp()
	a.motion = motionFull
	a.rowsLeave("x", time.Now(), rowGone{index: 4, key: "e"}, rowGone{index: 1, key: "b"}, rowGone{index: 2, key: "c"})
	var at []int
	for _, l := range a.leaves["x"] {
		at = append(at, l.at)
	}
	if fmt.Sprint(at) != "[1 1 2]" {
		t.Errorf("before items %v, want [1 1 2]", at)
	}
}

// queueApp is an app playing the first of n songs, its queue shown.
func queueApp(n int) (*app, *ui.Tester) {
	a := playerBarLayoutApp()
	var songs []netease.Track
	for i := range n {
		songs = append(songs, netease.Track{ID: int64(100 + i), Name: fmt.Sprintf("第 %d 首", i+1), Artists: []netease.Artist{{Name: "某人"}},
			Album: netease.Album{PicURL: "bar-cover"}, Duration: 200000})
	}
	a.pl.Cue(songs)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Size(420, 640).Background(ui.RGBA(28, 28, 32, 1)).Children(func() { a.queuePane(c) })
	}, 420, 640)
	tt.Frame()
	tt.Frame()
	return a, tt
}

// Taken out of the queue, a song is gone at once, its row fading where it
// was as the rows after it close up, and gone too once they have.
func TestQueueRowLeaves(t *testing.T) {
	a, tt := queueApp(6)
	a.motion = motionFull
	r, ok := tt.Find("第 3 首")
	if !ok {
		t.Fatal("no row of 第 3 首")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if err := tt.Click("从待播清单移除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := len(a.pl.Queue()); n != 5 {
		t.Fatalf("%d songs left, want 5", n)
	}
	if len(a.leaves["queue"]) != 1 {
		t.Fatal("its row does not leave")
	}
	next, _ := tt.Find("第 4 首")
	if next.Y <= r.Y+1 {
		t.Errorf("the next row is at %v at once, where it was %v", next.Y, r.Y)
	}
	for range 10 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
	if len(a.leaves["queue"]) != 0 {
		t.Error("its row never left")
	}
	if next, _ := tt.Find("第 4 首"); next.Y > r.Y+1 || next.Y < r.Y-1 {
		t.Errorf("the next row ends at %v, not in its place %v", next.Y, r.Y)
	}
	// With motion off, nothing is left behind.
	a.motion = motionOff
	r, _ = tt.Find("第 5 首")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Click("从待播清单移除")
	tt.Frame()
	if len(a.leaves["queue"]) != 0 {
		t.Error("a row leaves with motion off")
	}
}

// With NM_FRAMES set, saves the queue as a song is taken out of it, every
// 30 ms.
func TestQueueRowLeaveFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	a, tt := queueApp(7)
	a.motion = motionFull
	r, _ := tt.Find("第 3 首")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Click("从待播清单移除")
	for i := range 12 {
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("queue-%02d.png", i)))
		png.Encode(f, tt.Image())
		f.Close()
		tt.Advance(30 * time.Millisecond)
	}
}

// A song taken out of the listener's playlist leaves its row where it
// was, the songs after it closing up; the list sorted again simply shows.
func TestPlaylistSongLeaves(t *testing.T) {
	removeFromPlaylist = func(int64, ...int64) error { return nil }
	defer func() { removeFromPlaylist = netease.RemoveFromPlaylist }()
	a := editTestApp()
	pl := a.playlists[10]
	for i := range 5 {
		pl.Tracks = append(pl.Tracks, netease.Track{ID: int64(30 + i), Name: fmt.Sprintf("歌 %d", i+1), Duration: 200000})
	}
	a.motion = motionFull
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	was, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no row of 宝船")
	}
	next, _ := tt.Find("歌 1")
	a.removeFrom(10, &pl.Tracks[1])
	tt.Frame()
	if ls := a.leaves["tracks"]; len(ls) != 1 || ls[0].item.(trackGhost).track.ID != 2 {
		t.Fatalf("leaving %v", ls)
	}
	if now, _ := tt.Find("歌 1"); now.Y <= was.Y+1 {
		t.Errorf("the next song is at %v at once; it was at %v, the one gone at %v", now.Y, next.Y, was.Y)
	}
	for range 10 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
	if now, _ := tt.Find("歌 1"); len(a.leaves["tracks"]) != 0 || now.Y < was.Y-1 || now.Y > was.Y+1 {
		t.Errorf("after: leaving %d, the next song at %v, want %v", len(a.leaves["tracks"]), now.Y, was.Y)
	}
	// Sorted again, nothing leaves.
	a.plView.sort = 1
	tt.Frame()
	tt.Frame()
	if len(a.leaves["tracks"]) != 0 {
		t.Error("sorting the list sent rows away")
	}
}

// With NM_FRAMES set, saves the listener's playlist as a song is taken out
// of it under the pointer, every 30 ms, light and dark.
func TestPlaylistSongLeaveFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	removeFromPlaylist = func(int64, ...int64) error { return nil }
	defer func() { removeFromPlaylist = netease.RemoveFromPlaylist }()
	for _, dark := range []bool{false, true} {
		a := editTestApp()
		pl := a.playlists[10]
		for i := range 6 {
			pl.Tracks = append(pl.Tracks, netease.Track{ID: int64(30 + i), Name: fmt.Sprintf("歌 %d", i+1), Artists: []netease.Artist{{Name: "某人"}}, Duration: 200000})
		}
		a.motion = motionFull
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			a.view(c)
		}, 1100, 760)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		tt.Frame()
		r, _ := tt.Find("宝船")
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		a.removeFrom(10, &pl.Tracks[1])
		theme := map[bool]string{false: "light", true: "dark"}[dark]
		for i := range 12 {
			tt.Frame()
			f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("%s-list-%02d.png", theme, i)))
			png.Encode(f, tt.Image())
			f.Close()
			tt.Advance(30 * time.Millisecond)
		}
	}
}

// The listener's comment deleted leaves where it was, the next closing up.
func TestDeletedCommentLeaves(t *testing.T) {
	asked := make(chan int64, 2)
	deleteComment = func(thread string, id int64) error { asked <- id; return nil }
	defer func() { deleteComment = netease.DeleteComment }()
	a, tt, _ := coverApp(t)
	tt.SetPreferences(ui.Preferences{})
	a.profile = &netease.Profile{UserID: 1}
	other := netease.Comment{ID: 8, Content: "好听"}
	other.User.ID, other.User.Nickname = 2, "别人"
	own := netease.Comment{ID: 9, Content: "我的"}
	own.User.ID, own.User.Nickname = 1, "我"
	a.comments = commentState{track: 2, thread: "R_SO_4_2", loaded: true, total: 2,
		latest: []netease.Comment{own, other}}
	a.comments.newest = true
	a.npComments = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	was, _ := tt.Find("我的")
	tt.Click("删除评论")
	tt.Frame()
	if err := tt.Click("确认删除评论"); err != nil {
		t.Fatal(err)
	}
	wait(t, asked, "the delete")
	tt.Frame()
	if ls := a.leaves["comments:R_SO_4_2"]; len(ls) != 1 || ls[0].key != int64(9) {
		t.Fatalf("leaving %v", ls)
	}
	for range 10 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
	if now, _ := tt.Find("好听"); len(a.leaves["comments:R_SO_4_2"]) != 0 || now.Y > was.Y+30 {
		t.Errorf("after: leaving %d, the next comment's text at %v, the one gone's was at %v", len(a.leaves["comments:R_SO_4_2"]), now.Y, was.Y)
	}
}
