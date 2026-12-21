package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// In the order mode a press chooses a song and plays nothing, those chosen
// are dragged together, and 完成 leaves it with the order kept.
func TestOrderMode(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.plView = plView{route: a.route, sort: 1, query: "歌"}
	tt := ui.NewTester(a.view, 1200, 900)
	tick := func(n int) {
		for range n {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	tick(60)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tick(40)
	if err := chooseItem(tt, "调整顺序"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tick(90)
	if !a.ordering(10) || a.plView.sort != 0 || a.plView.query != "" {
		t.Fatalf("ordering %v, list %+v", a.ordering(10), a.plView)
	}
	for _, s := range []string{"歌曲 1", "歌曲 2"} {
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
	}
	tick(30)
	if a.pl.Current() != nil || len(a.batch.selected) != 2 || !tt.HasText("已选 2 首") {
		t.Fatalf("playing %v, chosen %v", a.pl.Current(), a.batch.selected)
	}
	answers <- nil
	dragSong(t, tt, "歌曲 2", "歌曲 4")
	if got := listed(a); !slices.Equal(got, []int64{3, 4, 1, 2, 5}) {
		t.Fatalf("listed %v", got)
	}
	wantCall(t, calls, []int64{1, 2}, 5)
	tick(60)
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	tick(30)
	if a.batch.on || !slices.Equal(listed(a), []int64{3, 4, 1, 2, 5}) {
		t.Fatalf("on %v, listed %v", a.batch.on, listed(a))
	}
}

func TestOrderModeEscapes(t *testing.T) {
	a, _, _ := orderTestApp(t)
	a.startOrder(a.playlists[10])
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.batch.on {
		t.Error("Escape does not leave")
	}
}

// Every row of a menu has an icon, or none has: a row without one among
// those with started its words where the others' icons are.
func TestMenusHaveIconsOrNone(t *testing.T) {
	a, _, _ := orderTestApp(t)
	a.myAlbums = []netease.AlbumProfile{{ID: 1}}
	pl := a.playlists[10]
	saved := &netease.Playlist{ID: 20, Name: "飙升榜"}
	song := &netease.Track{ID: 1, Name: "歌", Album: netease.Album{ID: 2, Name: "专辑", PicURL: "https://x/a.jpg"}, Artists: []netease.Artist{{ID: 3, Name: "人"}}}
	var check func(name string, groups [][]menuAction)
	check = func(name string, groups [][]menuAction) {
		with, without := 0, ""
		for _, g := range groups {
			for _, act := range g {
				if act.icon != nil {
					with++
				} else {
					without = act.label
				}
				if act.sub != nil {
					check(name+" "+act.label, act.sub)
				}
			}
		}
		if with > 0 && without != "" {
			t.Errorf("%s: %q has no icon", name, without)
		}
	}
	check("own playlist", a.playlistDetailsMenu(pl))
	check("own playlist in the sidebar", a.playlistMenu(pl))
	check("saved playlist", a.playlistDetailsMenu(saved))
	check("albums", a.albumSortMenu())
	check("song", a.songActions(song, 10))
	check("episode", a.songActions(&netease.Track{ID: 1, ProgramID: 2, Name: "集"}, 0))
	check("file", a.downloadedSongActions(&netease.Track{Name: "歌", LocalPath: "x.mp3"}))
	for _, it := range sideItems {
		check("sidebar "+it.label, a.sideMenu(it.label))
	}
}
