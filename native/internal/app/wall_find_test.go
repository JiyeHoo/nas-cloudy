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

// stillWall is the wall of 300 songs with motion off: its tests are of what
// it shows, and building each frame of a glide takes long.
func stillWall(t *testing.T) (*app, *ui.Tester) {
	a, tt := wallApp(t, 300, 0)
	a.settings.Motion = "off"
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	return a, tt
}

// findOnWall opens the search of the wall and types query.
func findOnWall(t *testing.T, tt *ui.Tester, query string) {
	t.Helper()
	if err := tt.Click("搜索队列"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Type(query)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
}

// Searched, the wall brings the first song that matches to its middle,
// keeping every cover and the queue; the arrows go on to the others, around.
func TestWallFindGoesToWhatMatches(t *testing.T) {
	a, tt := stillWall(t)
	findOnWall(t, tt, "歌2")
	if !tt.HasText("1 / 100") {
		t.Fatalf("found %v", tt.Texts())
	}
	in := func(s string) {
		t.Helper()
		r := find(t, tt, s)
		if r.X < 0 || r.X+r.W > 1200 || r.Y < 300 || r.Y+r.H > 800 {
			t.Errorf("%s at %v, out of view", s, r)
		}
	}
	in("歌200")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.HasText("2 / 100") || a.wallState.find.current() != 201 {
		t.Errorf("the arrow went to %d", a.wallState.find.current())
	}
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if a.wallState.find.current() != 299 {
		t.Errorf("around to %d", a.wallState.find.current())
	}
	in("歌299")
	if len(a.pl.Queue()) != 300 || a.pl.Current().Name != "歌000" {
		t.Error("the search changed the queue, or what plays")
	}
}

// A song the wall is at stays so as the query narrows to it, and the wall
// dragged away stays where it was dragged to.
func TestWallFindKeepsItsPlace(t *testing.T) {
	a, tt := stillWall(t)
	findOnWall(t, tt, "歌2")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Type("01")
	tt.Frame()
	if f := &a.wallState.find; f.current() != 201 || len(f.found) != 1 {
		t.Errorf("narrowed to %d of %d", f.current(), len(f.found))
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	r := find(t, tt, "歌201")
	drag(tt, r, 200, 200*time.Millisecond)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if moved := find(t, tt, "歌201"); moved.X < r.X+100 {
		t.Errorf("dragged from %v, it went back to %v", r.X, moved.X)
	}
}

// Enter plays the song the wall is at, in the queue as it is, and ends the
// search; nothing found, it does nothing.
func TestWallFindPlays(t *testing.T) {
	a, tt := stillWall(t)
	findOnWall(t, tt, "没有这首")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("没有找到") || a.pl.Current().Name != "歌000" {
		t.Fatalf("playing %s", a.pl.Current().Name)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	findOnWall(t, tt, "歌123")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.pl.Current().Name != "歌123" || len(a.pl.Queue()) != 300 || a.wallState.find.open {
		t.Errorf("playing %s of %d, searching %v", a.pl.Current().Name, len(a.pl.Queue()), a.wallState.find.open)
	}
}

// Ctrl+F opens the search rather than leaving Now Playing, Space types in
// it rather than pausing, and Escape ends it before it closes Now Playing.
// Another tab ends it too.
func TestWallFindKeys(t *testing.T) {
	a, tt := wallApp(t, 30, 0)
	a.pl.Hold(0)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !a.wallState.find.open || !a.nowPlaying {
		t.Fatal("Ctrl+F did not open the search")
	}
	tt.Type("歌")
	tt.TypeKey(0, ui.KeySpace, " ")
	tt.Frame()
	if a.wallState.find.query != "歌 " || !a.pl.Playing() {
		t.Errorf("typed %q, playing %v", a.wallState.find.query, a.pl.Playing())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.wallState.find.open || !a.nowPlaying {
		t.Fatalf("Escape: searching %v, Now Playing %v", a.wallState.find.open, a.nowPlaying)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	a.npPane = paneLyrics
	tt.Frame()
	if a.wallState.find.open {
		t.Error("the search outlived the wall")
	}
	a.npPane = paneWall
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlaying {
		t.Error("Escape kept Now Playing open")
	}
}

// With NM_FRAMES set, saves the wall searched, as it opens and as it dims.
func TestWallFindFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, width := range []int{1100, 1600} {
		a, tt := wallApp(t, 300, 40)
		tt.SetSize(width, 800)
		colors := []ui.Color{ui.RGB(220, 120, 160), ui.RGB(90, 140, 220), ui.RGB(240, 200, 110), ui.RGB(120, 200, 170), ui.RGB(170, 120, 230)}
		q := a.pl.Queue()
		for i := range q {
			url := fmt.Sprintf("art%d", i)
			q[i].Album.PicURL = url
			q[i].Artists = []netease.Artist{{Name: "某位歌手"}}
			a.art.art[netease.Sized(url, 240)] = &artwork{bmp: solidBitmap(colors[i%len(colors)]), tint: colors[i%len(colors)]}
		}
		tt.Move(600, 600)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		n := 0
		save := func() {
			f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("find-%d-%02d.png", width, n)))
			png.Encode(f, tt.Image())
			f.Close()
			n++
		}
		save()
		tt.Click("搜索队列")
		for range 4 {
			tt.Advance(60 * time.Millisecond)
			save()
		}
		tt.Advance(time.Second)
		save()
		tt.Type("歌1")
		for range 4 {
			tt.Advance(100 * time.Millisecond)
			save()
		}
		tt.Advance(2 * time.Second)
		tt.Frame()
		save()
		tt.Type("x")
		tt.Advance(2 * time.Second)
		tt.Frame()
		save()
		tt.Key(0, ui.KeyEscape)
		for range 4 {
			tt.Advance(60 * time.Millisecond)
			save()
		}
	}
}
