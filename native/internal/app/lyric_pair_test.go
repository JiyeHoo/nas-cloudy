package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Under the line sung, the analysis and the mini window show what 原文下方
// asks for, as the lyrics do: nothing but the next line for 原文, the
// translation for 意译, how it reads for 音译; a line without the one asked
// for shows the next line (#296).
func TestLyricPairFollowsUnder(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 7, Name: "宝船", Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.SetLyrics([]lyrics.Line{
		{At: 0, Text: "風が吹いた", Translation: "风吹过", Roman: "kaze ga fuita"},
		{At: 5 * time.Second, Text: ""},
		{At: 6 * time.Second, Text: "空を見た"},
	})
	views := map[string]func(c *ui.Context){
		"analysis": func(c *ui.Context) { a.anLyrics(c, 1) },
		"mini":     func(c *ui.Context) { a.miniLyric(c, &tr, 15, true) },
	}
	for i, want := range []string{"空を見た", "风吹过", "kaze ga fuita"} {
		a.setLyricUnder(i)
		main, next, cur := a.lyricPair(lyricsOf(a))
		if main != "風が吹いた" || next != want || cur != 0 {
			t.Errorf("%s: %q, %q, %d; want the line and %q", lyricUnderLabels[i], main, next, cur, want)
		}
		for name, view := range views {
			tt := ui.NewTester(view, 900, 200)
			tt.Frame()
			if !tt.HasText("風が吹いた") || !tt.HasText(want) {
				t.Errorf("%s, %s: shows %q, want the line and %q", name, lyricUnderLabels[i], tt.Texts(), want)
			}
			for _, other := range []string{"空を見た", "风吹过", "kaze ga fuita"} {
				if other != want && tt.HasText(other) {
					t.Errorf("%s, %s: shows %q too", name, lyricUnderLabels[i], other)
				}
			}
		}
	}
	// A line without a translation shows the next one under it.
	a.setLyricUnder(1)
	a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "風が吹いた"}, {At: 6 * time.Second, Text: "空を見た"}})
	if _, next, _ := a.lyricPair(lyricsOf(a)); next != "空を見た" {
		t.Errorf("no translation: %q under it, want the next line", next)
	}
}

// Before lyrics load the analysis shows nothing of them; for a piece with
// none, it says so.
func TestAnalysisLyricsPureMusic(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(func(c *ui.Context) { a.anLyrics(c, 1) }, 900, 200)
	tt.Frame()
	if !tt.HasText("纯音乐，请欣赏") {
		t.Errorf("no lyrics: shows %q", tt.Texts())
	}
}

func lyricsOf(a *app) []lyrics.Line {
	lines, _ := a.shownLyrics()
	return lines
}
