package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The chorus is asked of NetEase once a song, and none for programs or
// local songs (#94).
func TestChorusAskedOnce(t *testing.T) {
	asked := make(chan int64, 4)
	a := newTestApp()
	songChoruses = func(ids []int64) (map[int64]netease.Chorus, error) {
		asked <- ids[0]
		return map[int64]netease.Chorus{ids[0]: {Start: time.Minute, End: 90 * time.Second}}, nil
	}
	defer func() { songChoruses = func([]int64) (map[int64]netease.Chorus, error) { return nil, os.ErrNotExist } }()
	tr := &netease.Track{ID: 7}
	if _, ok := a.chorusOf(tr); ok {
		t.Fatal("known before asked")
	}
	a.chorusOf(tr)
	select {
	case id := <-asked:
		if id != 7 {
			t.Fatalf("asked of %d", id)
		}
	case <-time.After(time.Second):
		t.Fatal("not asked")
	}
	select {
	case <-asked:
		t.Error("asked twice")
	case <-time.After(50 * time.Millisecond):
	}
	for _, tr := range []*netease.Track{{ID: -3}, {ID: 9, ProgramID: 4}, nil} {
		a.chorusOf(tr)
	}
	select {
	case id := <-asked:
		t.Errorf("asked of %d, a program or local song", id)
	case <-time.After(50 * time.Millisecond):
	}
}

// Where the chorus lies along a bar.
func TestChorusSpan(t *testing.T) {
	span := netease.Chorus{Start: 60 * time.Second, End: 90 * time.Second}
	x0, x1, ok := chorusSpan(span, 100, 200, 120)
	if !ok || x0 != 200 || x1 != 250 {
		t.Errorf("at %v to %v, %v", x0, x1, ok)
	}
	if c, ok := chorusUnder([]netease.Chorus{span}, 220, 100, 200, 120); !ok || c != span {
		t.Error("the chorus under the pointer is not found")
	}
	if _, ok := chorusUnder([]netease.Chorus{span}, 150, 100, 200, 120); ok {
		t.Error("a chorus found where there is none")
	}
	if _, _, ok := chorusSpan(span, 0, 200, 0); ok {
		t.Error("a chorus shows before the song's length is known")
	}
}

// With NM_FRAMES set, saves the player bar with the chorus marked, the
// pointer away and over it, light and dark, and Now Playing's bar.
func TestChorusFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	save := func(name string, tt *ui.Tester) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, chorus := range []bool{false, true} {
			a := playerBarLayoutApp()
			a.settings.ChorusMarks = true
			if chorus {
				a.chorus = chorusState{spans: map[int64]netease.Chorus{7: {Start: 140 * time.Second, End: 190 * time.Second}}, asked: map[int64]bool{7: true}}
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(chorusFade)
			tt.Frame()
			name := theme + "-bar-none.png"
			if chorus {
				name = theme + "-bar-chorus.png"
			}
			save(name, tt)
			if !chorus {
				continue
			}
			r, ok := tt.Find("播放进度")
			if !ok {
				t.Fatal("no progress bar")
			}
			tt.Move(r.X+r.W*0.66, r.Y+r.H/2)
			for range 6 {
				tt.Advance(50 * time.Millisecond)
				tt.Frame()
			}
			save(theme+"-bar-chorus-hover.png", tt)
		}
	}
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.chorus = chorusState{spans: map[int64]netease.Chorus{7: {Start: 140 * time.Second, End: 190 * time.Second}}, asked: map[int64]bool{7: true}}
	a.nowPlaying = true
	a.settings.NpCalm = false
	tt := ui.NewTester(a.view, 1200, 780)
	for range 4 {
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	save("np-chorus.png", tt)
}

// chorusLyrics is a song's lyrics: verse, a chorus of three lines, verse,
// the chorus again, a bridge, and the chorus twice more, four seconds a
// line.
func chorusLyrics() []lyrics.Line {
	texts := []string{"作词 : 某人", "第一段主歌一", "第一段主歌二",
		"副歌第一句", "副歌第二句，", "副歌第三句!",
		"第二段主歌一", "第二段主歌二",
		"副歌第一句", "副歌第二句", "副歌第三句",
		"桥段", "",
		"副歌第一句", "副歌第二句", "副歌第三句", "副歌第一句", "副歌第二句", "副歌第三句"}
	lines := make([]lyrics.Line, len(texts))
	for i, s := range texts {
		lines[i] = lyrics.Line{At: time.Duration(i*4) * time.Second, End: time.Duration(i*4+4) * time.Second, Text: s}
	}
	return lines
}

// NetEase marks one chorus: those sung again are found in the lyrics, the
// two last as one; with none marked, the lines sung most often are (#94).
func TestChorusSegments(t *testing.T) {
	s := func(a, b int) netease.Chorus {
		return netease.Chorus{Start: time.Duration(a) * time.Second, End: time.Duration(b) * time.Second}
	}
	lines := chorusLyrics()
	official := s(12, 24)
	want := []netease.Chorus{s(12, 24), s(32, 44), s(52, 76)}
	if got := chorusSegments(&official, lines); !slices.Equal(got, want) {
		t.Errorf("marked: %v, want %v", got, want)
	}
	if got := chorusSegments(nil, lines); !slices.Equal(got, want) {
		t.Errorf("none marked: %v, want %v", got, want)
	}
	// No lyrics: NetEase's alone; neither, none.
	if got := chorusSegments(&official, nil); !slices.Equal(got, []netease.Chorus{official}) {
		t.Errorf("no lyrics: %v", got)
	}
	if got := chorusSegments(nil, lines[:8]); len(got) != 0 {
		t.Errorf("nothing sung twice: %v", got)
	}
}

// The choruses come in on the bars over a moment, at once with no motion;
// turned off, none show (#94).
func TestChorusesComeInAndTurnOff(t *testing.T) {
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.motion = motionFull
	a.pl.SetLyrics(chorusLyrics())
	now := time.Now()
	segs, since := a.choruses(now)
	if len(segs) != 3 || !since.Equal(now) {
		t.Fatalf("%d choruses since %v", len(segs), since)
	}
	if k := a.chorusAlpha(since, now); k != 0 {
		t.Errorf("in at once: %v", k)
	}
	if k := a.chorusAlpha(since, now.Add(chorusFade/2)); k <= 0 || k >= 1 {
		t.Errorf("half way: %v", k)
	}
	if k := a.chorusAlpha(since, now.Add(chorusFade)); k != 1 {
		t.Errorf("after: %v", k)
	}
	// Asked again, they came in when they did.
	if _, again := a.choruses(now.Add(time.Second)); !again.Equal(since) {
		t.Error("came in again")
	}
	a.motion = motionOff
	if k := a.chorusAlpha(now, now); k != 1 {
		t.Errorf("no motion: %v", k)
	}
	a.settings.ChorusMarks = false
	if segs, _ := a.choruses(now); len(segs) != 0 {
		t.Error("shown, turned off")
	}
}

// With NM_FRAMES set, saves the player bar as the choruses come in, every
// 90 ms, three of them from the lyrics.
func TestChorusFadeFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.motion = motionFull
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	lines := chorusLyrics()
	for i := range lines {
		lines[i].At, lines[i].End = lines[i].At*3, lines[i].End*3
	}
	a.pl.SetLyrics(lines)
	for i := range 6 {
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, "fade-"+string(rune('0'+i))+".png"))
		png.Encode(f, tt.Image())
		f.Close()
		tt.Advance(90 * time.Millisecond)
	}
}

// Opening Now Playing out of the player bar, and closing it, the choruses
// fly with the progress, stretching as it does, rather than leave with the
// bar and show up at once when the view is there (#94).
func TestChorusFliesWithNowPlaying(t *testing.T) {
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.motion = motionFull
	a.settings.NpCalm = false
	a.pl.SetLyrics(chorusLyrics())
	tt := ui.NewTester(a.view, 1200, 780)
	run := func(n int, step time.Duration) {
		for range n {
			tt.Advance(step)
			tt.Frame()
		}
	}
	run(10, 100*time.Millisecond)
	for _, open := range []bool{true, false} {
		a.nowPlaying = open
		flew := false
		for range 40 {
			run(1, 16*time.Millisecond)
			if a.npFlying() && a.npK > 0.1 && a.npK < 0.9 {
				if a.npScrub.flownChoruses == 0 {
					t.Fatalf("open=%v: at %.2f of the way the progress flies without its choruses", open, a.npK)
				}
				flew = true
			}
		}
		if !flew {
			t.Fatalf("open=%v: nothing flew", open)
		}
	}
}

// The choruses of the flight hand over to the scrubber at either end
// without both showing: together as faint as one.
func TestFlyChorusHandsOver(t *testing.T) {
	const a = 0.3
	for _, k := range []float32{0, flightTouch / 2, 1 - flightTouch/2, 1} {
		if got := flyChorusIn(k, a); got != 0 {
			t.Errorf("at %v the flight draws %v; the scrubber is all there", k, got)
		}
	}
	if got := flyChorusIn(0.5, a); got != 1 {
		t.Errorf("mid-way the flight draws %v", got)
	}
	k := float32(1 - (flightEnd+flightTouch)/2)
	land := easeRange(k, 1-flightEnd, 1-flightTouch)
	if sum := a*land + a*flyChorusIn(k, a)*(1-a*land); sum < a-0.001 || sum > a+0.001 {
		t.Errorf("handing over, the two make %v, want %v", sum, a)
	}
}

// With NM_FRAMES set, saves Now Playing opening out of the player bar and
// closing into it, every 40 ms, its choruses on the flying progress.
func TestChorusNowPlayingFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	a := playerBarLayoutApp()
	a.settings.ChorusMarks = true
	a.motion = motionFull
	a.settings.NpCalm = false
	lines := chorusLyrics()
	for i := range lines {
		lines[i].At, lines[i].End = lines[i].At*3, lines[i].End*3
	}
	a.pl.SetLyrics(lines)
	tt := ui.NewTester(a.view, 1200, 780)
	for range 6 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	for _, open := range []bool{true, false} {
		a.nowPlaying = open
		name := "np-close-"
		if open {
			name = "np-open-"
		}
		for i := range 16 {
			tt.Frame()
			f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("%s%02d.png", name, i)))
			png.Encode(f, tt.Image())
			f.Close()
			tt.Advance(40 * time.Millisecond)
		}
	}
}

// The choruses are off until turned on, also for those updating, whose
// settings say nothing of them (#94).
func TestChorusMarksOffByDefault(t *testing.T) {
	if defaultSettings().ChorusMarks {
		t.Error("on by default")
	}
	a := playerBarLayoutApp()
	a.pl.SetLyrics(chorusLyrics())
	if segs, _ := a.choruses(time.Now()); len(segs) != 0 {
		t.Errorf("%d shown, never turned on", len(segs))
	}
}
