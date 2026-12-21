package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// ← and → on Now Playing move 5 s, not before the song's start nor onto
// its very end (#118).
func TestSeekByKeepsWithinSong(t *testing.T) {
	a := newTestApp()
	a.seekBy(seekStep) // nothing plays: nothing happens
	a.pl.Cue([]netease.Track{{ID: 1, Name: "歌", Duration: 20000}})
	a.pl.Seek(10 * time.Second)
	for _, step := range []struct {
		by, want time.Duration
	}{
		{seekStep, 15 * time.Second},
		{seekStep, 19 * time.Second},
		{-seekStep, 14 * time.Second},
		{-seekStep, 9 * time.Second},
		{-seekStep, 4 * time.Second},
		{-seekStep, 0},
	} {
		a.seekBy(step.by)
		if got := a.pl.Position(); got != step.want {
			t.Fatalf("by %v: at %v, want %v", step.by, got, step.want)
		}
	}
}

// ← and → go back and on anywhere in the window, again and again, the
// focus anywhere or nowhere, as after a click on nothing on Now Playing,
// where they stopped (the owner, 2026-12-01); a menu or the settings keep
// them.
func TestSeekKeysEverywhere(t *testing.T) {
	a := playerBarLayoutApp()
	tt := playerBarTester(a, 1280)
	at := func() time.Duration { return a.pl.Position() }
	press := func(k ui.Key, times int) {
		for range times {
			tt.Key(0, k)
			tt.Frame()
		}
	}
	start := at()
	press(ui.KeyRight, 3)
	if got := at() - start; got != 3*seekStep {
		t.Fatalf("on the page, → three times moved %v", got)
	}
	// Now Playing, the focus on a button, then on nothing.
	a.nowPlaying = true
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("播放/暂停"); err != nil {
		t.Fatal(err)
	}
	start = at()
	press(ui.KeyLeft, 2)
	if got := start - at(); got != 2*seekStep {
		t.Fatalf("on Now Playing, a button focused, ← twice moved %v back", got)
	}
	tt.ClickAt(640, 200)
	tt.Frame()
	start = at()
	press(ui.KeyRight, 1)
	if got := at() - start; got != seekStep {
		t.Fatalf("on Now Playing, after a click on nothing, → moved %v", got)
	}
	a.nowPlaying = false
	a.settingsView.open = true
	tt.Advance(time.Second)
	tt.Frame()
	start = at()
	press(ui.KeyRight, 1)
	if at() != start {
		t.Error("with the settings open, → moved playback")
	}
}
