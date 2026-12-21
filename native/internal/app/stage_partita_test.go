package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// On 云阶 a long line stacked in many rows keeps above the translation and
// the line coming next along the foot (#118).
func TestPartitaKeepsAboveTranslation(t *testing.T) {
	texts := []string{"And I know that you will never ever understand the things I did for you tonight", "我曾经跨过山和大海 也穿过人山人海 我曾经拥有着的一切 转眼都飘散如烟", "I've been reading books of old, the legends and the myths"}
	for _, size := range [][2]int{{1200, 800}, {1600, 900}, {960, 640}} {
		bad, n := 0, 0
		for seed := range 2 {
			for ti, text := range texts {
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.StageStyle = "partita"
				a.settings.NpCalm = false
				a.settings.LyricTrans = true
				a.motion = motionFull
				a.nowPlaying = true
				a.npPane = paneStage
				a.pl.Cue([]netease.Track{{ID: 1, Name: "曲", Duration: 180000}})
				at := time.Duration(10+seed) * time.Second
				l := lyrics.Line{Text: text, At: at, End: at + 4*time.Second, Translation: "翻译翻译翻译翻译翻译"}
				var words []string
				cur := ""
				for _, r := range text {
					cur += string(r)
					if r == ' ' || r > 0x2e80 {
						words = append(words, cur)
						cur = ""
					}
				}
				if cur != "" {
					words = append(words, cur)
				}
				step := 3 * time.Second / time.Duration(len(words))
				for i, w := range words {
					l.Words = append(l.Words, lyrics.Word{Text: w, Start: at + step*time.Duration(i), End: at + step*time.Duration(i+1)})
				}
				a.pl.SetLyrics([]lyrics.Line{l, {Text: "下一句歌词在这里", At: at + 10*time.Second, End: at + 12*time.Second}})
				a.pl.Hold(at + 3500*time.Millisecond)
				tt := ui.NewTester(a.view, size[0], size[1])
				for range 4 {
					tt.Frame()
					tt.Advance(700 * time.Millisecond)
				}
				tr, ok := tt.Find("翻译翻译翻译翻译翻译")
				lowest := float32(0)
				for i := len(words) - 1; i >= 0; i-- {
					if r, ok := tt.Find(words[i]); ok {
						lowest = max(lowest, r.Y+r.H)
						// Nor off the sides of the window.
						if r.X < 0 || r.X+r.W > float32(size[0]) {
							t.Errorf("%v: %q at x %v to %v", size, words[i], r.X, r.X+r.W)
						}
					}
				}
				n++
				if out := os.Getenv("PARTITA_SHOT"); out != "" && seed == 0 && ti == 1 {
					f, _ := os.Create(filepath.Join(out, fmt.Sprintf("118-%dx%d.png", size[0], size[1])))
					png.Encode(f, tt.Image())
					f.Close()
				}
				if ok && lowest > tr.Y {
					bad++
					if bad == 1 {
						f, _ := os.Create(filepath.Join(os.Getenv("ZZ_OUT"), fmt.Sprintf("i118-%d-%d.png", size[1], ti)))
						png.Encode(f, tt.Image())
						f.Close()
						t.Logf("lowest %v trans %v", lowest, tr)
					}
				}
			}
		}
		if bad > 0 {
			t.Errorf("%v: the rows ran over the translation %d times of %d", size, bad, n)
		}
	}
}
