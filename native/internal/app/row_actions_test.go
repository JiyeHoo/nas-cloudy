package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A song's row, under the pointer, offers its comments, which come out over
// the page, beside the songs, without playing it; the song again, or the
// page's own button, takes them away or puts the page's in their place
// (#245).
func TestRowCommentsWithoutPlaying(t *testing.T) {
	asked := make(chan string, 4)
	threadComments = func(thread string, offset, limit int) (*netease.Comments, error) {
		asked <- thread
		return &netease.Comments{Total: 3}, nil
	}
	defer func() { threadComments = netease.ThreadComments }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[42] = &netease.Playlist{ID: 42, Name: "测试歌单", Tracks: []netease.Track{
		{ID: 7, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000},
		{ID: 8, Name: "别回头", Duration: 190000},
	}}
	a.pl.Cue([]netease.Track{{ID: 9999, Name: "一张相片"}})
	tt := ui.NewTester(a.view, 1200, 800)
	a.open(route{page: pagePlaylist, id: 42})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no row of 宝船")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("查看评论"); err != nil {
		t.Fatalf("%v; shows %q", err, tt.Texts())
	}
	for thread := wait(t, asked, "the comments"); thread != "R_SO_4_7"; thread = wait(t, asked, "the comments") {
		if thread != "R_SO_4_9999" {
			t.Fatalf("asked for the comments of %s", thread)
		}
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.songCommentsOut(7) || a.ownCommentsOut() {
		t.Fatalf("song's out %v, page's out %v", a.songCommentsOut(7), a.ownCommentsOut())
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != 9999 {
		t.Error("reading its comments played the song")
	}
	if !tt.HasText("宝船 · DOUDOU") {
		t.Error("the drawer does not say whose comments they are")
	}
	// The page's own button puts the page's in their place.
	a.togglePageComments()
	if thread := wait(t, asked, "the playlist's comments"); thread != "A_PL_0_42" {
		t.Errorf("asked for the comments of %s", thread)
	}
	if !a.ownCommentsOut() || a.songCommentsOut(7) {
		t.Error("the page's comments did not take the song's place")
	}
}

// Signed out, the drawer of a song is out over a page with none of its own,
// as search results: a song's thread is enough.
func TestRowCommentsOverSearch(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageSearch, query: "宝船"}
	threadComments = func(string, int, int) (*netease.Comments, error) { return &netease.Comments{}, nil }
	defer func() { threadComments = netease.ThreadComments }()
	a.toggleSongComments(netease.Track{ID: 7, Name: "宝船"})
	if !a.pageCommentsOut() || a.drawerThread() != "R_SO_4_7" {
		t.Errorf("out %v, of %q", a.pageCommentsOut(), a.drawerThread())
	}
	a.toggleSongComments(netease.Track{ID: 7, Name: "宝船"})
	if a.pageCommentsOut() {
		t.Error("the song's button again left them out")
	}
}

// The song's menu has 查看评论 on a page, but not for the song playing, whose
// comments have a button of their own, nor on Now Playing.
func TestSongMenuHasComments(t *testing.T) {
	a := newTestApp()
	tr := netease.Track{ID: 7, Name: "宝船"}
	has := func() bool {
		for _, g := range a.songActions(&tr, 0) {
			for _, act := range g {
				if act.label == "查看评论" {
					return true
				}
			}
		}
		return false
	}
	if !has() {
		t.Error("a page's song has no 查看评论")
	}
	a.pl.Cue([]netease.Track{tr})
	if has() {
		t.Error("the song playing has 查看评论 besides its button")
	}
	a.pl.Cue([]netease.Track{{ID: 8, Name: "别回头"}})
	a.nowPlaying = true
	if has() {
		t.Error("on Now Playing, another song's menu opens comments behind it")
	}
}

// With NM_FRAMES set, saves a playlist's rows with one under the pointer,
// and a song's comments out over the page, in both themes.
func TestRowActsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	threadComments = func(string, int, int) (*netease.Comments, error) {
		cm := netease.Comment{ID: 1, Content: "副歌一出来就起鸡皮疙瘩", LikedCount: 2310, Time: time.Now().Add(-time.Hour).UnixMilli()}
		cm.User.Nickname = "云村村民"
		late := netease.Comment{ID: 2, Content: "今天第三遍了", Time: time.Now().Add(-time.Minute).UnixMilli()}
		late.User.Nickname = "路过"
		return &netease.Comments{Hot: []netease.Comment{cm}, Latest: []netease.Comment{late}, Total: 4210}, nil
	}
	defer func() { threadComments = netease.ThreadComments }()
	save := func(name string, tt *ui.Tester) {
		for range 20 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := newTestApp()
		a.settings = defaultSettings()
		var tracks []netease.Track
		for i, name := range []string{"不得不爱", "烟花落", "懒羊羊当大厨", "SPRING BREAK IN MEXICO", "2 days into college", "かたわれ時"} {
			tracks = append(tracks, netease.Track{ID: int64(10 + i), Name: name, Artists: []netease.Artist{{Name: "歌手"}},
				Album: netease.Album{ID: int64(90 + i), Name: name}, Duration: 200000})
		}
		a.playlists[42] = &netease.Playlist{ID: 42, Name: "喜欢的音乐", Tracks: tracks}
		a.pl.Cue([]netease.Track{{ID: 9999, Name: "一张相片"}})
		tt := ui.NewTester(a.view, 1280, 820)
		tt.SetDark(dark)
		a.open(route{page: pagePlaylist, id: 42})
		save("rowacts-none-"+theme, tt)
		r, _ := tt.Find("烟花落")
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		save("rowacts-hover-"+theme, tt)
		a.toggleSongComments(tracks[1])
		page, _ := threadComments("", 0, 30)
		cs := &a.more.social.cs
		cs.loading, cs.loaded, cs.hot, cs.latest, cs.total = false, true, page.Hot, page.Latest, page.Total
		save("rowacts-comments-"+theme, tt)
	}
}
