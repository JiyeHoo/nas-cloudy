package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The settings' switches take the cover's color while the pane shows, its
// exit included: closing it flashed them in the listener's own color as
// the pane went (#97).
func TestSettingsKeepCoverAccentAsTheyClose(t *testing.T) {
	for _, follow := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.AccentCover = follow
		a.settings.Accent = "#e5484d"
		a.motion = motionFull
		url := "https://fixture.invalid/c"
		a.art.add(netease.Sized(url, 600)+"#backdrop", &artwork{tint: ui.RGB(20, 160, 40)})
		a.pl.Cue([]netease.Track{{ID: 1, Name: "曲", Duration: 180000, Album: netease.Album{PicURL: url}}})
		a.pl.SetLyrics(nil)
		var accent ui.Color
		tt := ui.NewTester(func(c *ui.Context) { a.view(c); accent = c.Theme().Accent }, 1200, 800)
		settle(tt)
		closed := accent
		a.settingsView.open = true
		settle(tt)
		settle(tt)
		open := accent
		if open == closed && !follow {
			t.Fatalf("follow=%v: the open settings did not take the cover's color (%v)", follow, open)
		}
		a.settingsView.open = false
		for _, step := range []time.Duration{0, 30 * time.Millisecond, 60 * time.Millisecond, 120 * time.Millisecond} {
			tt.Advance(step)
			tt.Frame()
			if _, shown := tt.Find("外观"); shown && accent != open {
				t.Errorf("follow=%v: %v into closing the pane shows %v, open it was %v", follow, step, accent, open)
			}
		}
		for i := 0; i < 60; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		if _, shown := tt.Find("外观"); shown {
			t.Fatalf("follow=%v: the pane never went", follow)
		}
		tt.Frame()
		if accent != closed {
			t.Errorf("follow=%v: closed, the accent is %v, was %v before", follow, accent, closed)
		}
	}
}
