package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The lyrics' tools are those the lyrics showing have use for: none for a
// song without words, the size for lyrics without times, all for timed ones.
func TestLyricToolsFollowTheLyrics(t *testing.T) {
	timed := []lyrics.Line{{At: time.Second, End: 3 * time.Second, Text: "一", Timed: true}, {At: 3 * time.Second, End: 5 * time.Second, Text: "二", Timed: true}}
	for _, tc := range []struct {
		name  string
		lines []lyrics.Line
		want  lyricToolSet
	}{
		{"none", nil, lyricToolsNone},
		{"pure music", lyrics.FromText("[00:01.00]纯音乐，请欣赏"), lyricToolsNone},
		{"plain", lyrics.FromText("一\n二"), lyricToolsPlain},
		{"timed", timed, lyricToolsAll},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
			a.pl.Cue([]netease.Track{tr})
			a.pl.SetLyrics(tc.lines)
			var got lyricToolSet
			tt := ui.NewTester(func(c *ui.Context) { got = a.lyricsPane(c, &tr, 600) }, 600, 600)
			settle(tt)
			if got != tc.want {
				t.Fatalf("tools %v, want %v", got, tc.want)
			}
		})
	}
}

// Lyrics without times have no use for times or what shows under a line.
func TestLyricToolsOfPlainLyrics(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.npPointer = true
	for _, tc := range []struct {
		set  lyricToolSet
		time bool
	}{{lyricToolsPlain, false}, {lyricToolsAll, true}} {
		tt := ui.NewTester(func(c *ui.Context) {
			a.lyricTools(c, 1, ui.Rect{X: 20, Y: 60, W: 430, H: 32}, tc.set)
		}, 470, 160)
		tt.Frame()
		if _, ok := tt.Find("歌词字号增大"); !ok {
			t.Errorf("set %v: no size", tc.set)
		}
		if _, ok := tt.Find("歌词提前 0.1 秒"); ok != tc.time {
			t.Errorf("set %v: times shown %v", tc.set, ok)
		}
		if _, ok := tt.Find("原文下方显示意译"); ok != tc.time {
			t.Errorf("set %v: under shown %v", tc.set, ok)
		}
		if _, ok := tt.Find("更多歌词设置"); ok {
			t.Errorf("set %v: the settings are at the top right now, not with the lyrics", tc.set)
		}
	}
}

// Now Playing keeps its settings at the top right corner, right of full
// screen, whatever plays: a song without words had no way there (#111).
// They open on the tab's page.
func TestNowPlayingSettingsAtTheCorner(t *testing.T) {
	for _, tc := range []struct {
		pane int
		want settingsCategory
	}{{paneLyrics, settingsLyrics}, {paneStage, settingsLyrics}, {paneQueue, settingsNowPlaying}} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.NpCalm = false
		a.pl.Cue([]netease.Track{{ID: 1, Name: "纯音乐", Duration: 180000}})
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
		a.npPane = tc.pane
		tt := ui.NewTester(a.view, 1200, 800)
		for i := 0; i < 4; i++ {
			settle(tt)
		}
		a.npPointer = true
		tt.Move(600, 400)
		settle(tt)
		gear, ok := tt.Find("设置")
		full, fullOK := tt.Find("全屏 (F11)")
		if !ok || !fullOK {
			t.Fatalf("pane %d: settings %v, full screen %v", tc.pane, ok, fullOK)
		}
		if gear.X <= full.X || gear.Y != full.Y {
			t.Errorf("pane %d: settings at %+v, full screen at %+v; want settings right of it", tc.pane, gear, full)
		}
		if err := tt.Click("设置"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !a.settingsView.open || a.settingsView.tab != tc.want {
			t.Errorf("pane %d: settings open %v on %v, want %v", tc.pane, a.settingsView.open, a.settingsView.tab, tc.want)
		}
	}
}
