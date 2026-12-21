package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The times under the wall and the stage go on each second by themselves,
// with nothing else to build the view for (#203).
func TestFootTimesTick(t *testing.T) {
	for name, pane := range map[string]int{"wall": paneWall, "stage": paneStage} {
		t.Run(name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.Motion = "off"
			a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
			a.pl.SetLyrics(nil)
			out := audio.NewPlayer(&silence{})
			out.SetVolume(0)
			a.pl.Attach(out)
			defer out.Close()
			a.nowPlaying, a.npPane = true, pane
			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			tt.Advance(10 * time.Second)
			tt.Frame()
			at := func() string {
				for _, s := range tt.Texts() {
					if len(s) >= 4 && s[0] == '0' && s[1] == ':' {
						return s[:4]
					}
				}
				return ""
			}
			if at() != "0:00" {
				t.Fatalf("starts at %q", at())
			}
			out.Seek(5 * time.Second)
			tt.Advance(1100 * time.Millisecond)
			if at() != "0:05" {
				t.Errorf("a second on at %q, want 0:05", at())
			}
		})
	}
}
