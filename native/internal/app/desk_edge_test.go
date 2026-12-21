package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The lyrics go right up to any edge of the screen, their tools on the side of
// them toward its middle, deskToolsGap from them, kept on it whole (#109).
func TestDeskLyricsReachEveryEdge(t *testing.T) {
	areas := []mygo.Rectangle{{X: 0, Y: 0, Width: 1920, Height: 1040}}
	type want struct {
		x, y  int // where the lyrics' body goes on the screen
		side  deskSide
		nudge float32
	}
	check := func(name string, vertical bool, body ui.Rect, x, y int, w want) {
		t.Helper()
		tw, th, cur := float32(300), float32(deskToolsThick), deskToolsOver
		if vertical {
			tw, th, cur = deskToolsThick, 230, deskToolsLeft
		}
		nx, ny, p, ok := deskFit(areas, x, y, body, tw, th, vertical, cur)
		if !ok {
			t.Fatalf("%s: no area", name)
		}
		bx, by := nx+int(body.X), ny+deskToolsRoom
		if bx != w.x || by != w.y || p.side != w.side || p.nudge != w.nudge {
			t.Errorf("%s: lyrics at %d, %d, tools %v nudged %v; want %d, %d, %v nudged %v", name, bx, by, p.side, p.nudge, w.x, w.y, w.side, w.nudge)
		}
		// The window as it is laid out: the body where it was said, and the
		// tools deskToolsGap from it, whole on the screen.
		b := body
		b.Y = deskBodyTop(vertical)
		wy := ny + deskShift(vertical)
		if got := wy + int(b.Y); got != by {
			t.Errorf("%s: the body hangs at %d in its window, at %d on the screen", name, got, by)
		}
		tr := deskToolsRect(b, p.side, tw, th)
		tx, ty := float32(nx)+tr.X, float32(wy)+tr.Y
		if vertical {
			ty += p.nudge
		} else {
			tx += p.nudge
		}
		if tx < 0 || ty < 0 || tx+tr.W > 1920 || ty+tr.H > 1040 {
			t.Errorf("%s: tools at %v, %v off the screen", name, tx, ty)
		}
		gap := map[deskSide]float32{
			deskToolsOver:  b.Y - (tr.Y + tr.H),
			deskToolsUnder: tr.Y - (b.Y + b.H),
			deskToolsLeft:  b.X - (tr.X + tr.W),
			deskToolsRight: tr.X - (b.X + b.W),
		}[p.side]
		if gap != deskToolsGap {
			t.Errorf("%s: tools %v from the lyrics", name, gap)
		}
	}
	line := ui.Rect{X: 300, W: 320, H: 70}
	// Lying: the tools under the lyrics in the screen's top half, over them in
	// its bottom half; the lyrics up against the top and the foot.
	check("lying by the top", false, line, 400, 10-deskToolsRoom, want{700, 10, deskToolsUnder, 0})
	check("lying past the top", false, line, 400, -20-deskToolsRoom, want{700, 0, deskToolsUnder, 0})
	check("lying in the upper half", false, line, 400, 300-deskToolsRoom, want{700, 300, deskToolsUnder, 0})
	check("lying in the lower half", false, line, 400, 700-deskToolsRoom, want{700, 700, deskToolsOver, 0})
	check("lying past the foot", false, line, 400, 1000-deskToolsRoom, want{700, 1040 - 70, deskToolsOver, 0})
	// Against the left or right edge, a line narrower than the tools: they
	// slide along onto the screen.
	short := ui.Rect{X: 400, W: 120, H: 70}
	check("short line by the left", false, short, -400, 700-deskToolsRoom, want{0, 700, deskToolsOver, 90})
	check("short line by the right", false, short, 1920-520, 700-deskToolsRoom, want{1800, 700, deskToolsOver, -90})

	// Standing: the tools on their right in the screen's left half, on their
	// left in its right half; the lyrics up against either side, the top and
	// the foot.
	column := ui.Rect{X: 100, W: 80, H: 300}
	check("standing by the left", true, column, -100, 300-deskToolsRoom, want{0, 300, deskToolsRight, 0})
	check("standing past the left", true, column, -130, 300-deskToolsRoom, want{0, 300, deskToolsRight, 0})
	check("standing by the right", true, column, 1920-180, 300-deskToolsRoom, want{1840, 300, deskToolsLeft, 0})
	check("standing past the top", true, column, -100, -30-deskToolsRoom, want{0, 0, deskToolsRight, 0})
	// A short column at the foot: the tools, taller than it, slide up.
	low := ui.Rect{X: 100, W: 80, H: 100}
	check("short column by the foot", true, low, -100, 1000-deskToolsRoom, want{0, 940, deskToolsRight, -130})
}

// Dragged about the screen's middle, the tools stay on their side until the
// lyrics are deskSideSlack past it, and do not flip back and forth.
func TestDeskToolsKeepTheirSideAboutTheMiddle(t *testing.T) {
	area := mygo.Rectangle{Width: 1920, Height: 1040}
	at := func(mid float32) ui.Rect { return ui.Rect{X: 800, Y: mid - 35, W: 320, H: 70} }
	for _, c := range []struct {
		mid       float32
		cur, want deskSide
	}{
		{520 + 10, deskToolsUnder, deskToolsUnder},
		{520 + deskSideSlack + 1, deskToolsUnder, deskToolsOver},
		{520 - 10, deskToolsOver, deskToolsOver},
		{520 - deskSideSlack - 1, deskToolsOver, deskToolsUnder},
	} {
		if got := deskSideFor(area, at(c.mid), false, c.cur); got != c.want {
			t.Errorf("lyrics' middle at %v, tools %v: went %v, want %v", c.mid, c.cur, got, c.want)
		}
	}
}

// The tools are drawn on the side of the lyrics deskPlace says, deskToolsGap
// from them; going over to the other side, the capsule there grows in as the
// other leaves, and the lyrics stay where they are.
func TestDeskToolsOnEverySide(t *testing.T) {
	for _, c := range []struct {
		vertical bool
		side     deskSide
	}{{false, deskToolsOver}, {false, deskToolsUnder}, {true, deskToolsLeft}, {true, deskToolsRight}} {
		a := newTestApp()
		a.settings.DeskLyrics = true
		a.desk.vertical, a.desk.place = c.vertical, deskPlace{side: c.side}
		w, h := deskW, a.deskLieH()
		body := ui.Rect{X: float32(w)/2 - 160, W: 320, H: 70}
		if c.vertical {
			w, h = deskVW, deskVH
			body = ui.Rect{X: float32(w)/2 - 40, W: 80, H: 300}
		}
		body.Y = a.deskBodyTop()
		a.desk.bodyAt = body
		shown := false
		tt := ui.NewTester(func(ctx *ui.Context) {
			a.deskTools(ctx, a.deskLookOf(a.settings.DeskStyle), shown)
		}, w, h)
		tt.Frame()
		shown = true
		for range 30 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		got := a.desk.toolsAt
		if got.W == 0 {
			t.Fatalf("%v: no tools laid out", c.side)
		}
		gap := map[deskSide]float32{
			deskToolsOver:  body.Y - (got.Y + got.H),
			deskToolsUnder: got.Y - (body.Y + body.H),
			deskToolsLeft:  body.X - (got.X + got.W),
			deskToolsRight: got.X - (body.X + body.W),
		}[c.side]
		if gap < deskToolsGap-0.5 || gap > deskToolsGap+0.5 || got.X < 0 || got.Y < 0 || got.X+got.W > float32(w) || got.Y+got.H > float32(h) {
			t.Errorf("%v: tools at %v, %v from the lyrics at %v, in a window %dx%d", c.side, got, gap, body, w, h)
		}
	}
}

// A long standing line slides by whole pixels at any scale: its characters
// each stand on their own, and slid by a fraction of a pixel they came to the
// next pixel each at a moment of its own, jittering against one another.
func TestDeskSlideOnWholePixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
		for off := float32(0); off < 40; off += 0.137 {
			px := deskSnap(off, scale) * scale
			if d := px - float32(int(px+0.5)); d > 0.001 || d < -0.001 {
				t.Fatalf("slid %.3f at %vx: %.4f pixels", off, scale, px)
			}
			if d := deskSnap(off, scale) - off; d > 0.5/scale+0.001 || d < -0.5/scale-0.001 {
				t.Fatalf("slid %.3f at %vx went %.3f", off, scale, deskSnap(off, scale))
			}
		}
	}
}

// The tools' buttons take their clicks: the lyrics, dragged by the pointer,
// take the presses of all inside them, and took the tools' too, which then
// did nothing (test.16).
func TestDeskToolsTakeTheirClicks(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.DeskLyrics, a.settings.DeskVertical = true, vertical
		a.motion = motionOff
		a.desk.vertical = vertical
		a.desk.place = deskPlace{side: deskSides(vertical)[1]}
		a.pl.Cue([]netease.Track{{ID: 1, Name: "歌", Duration: 200000}})
		a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "点得到工具栏"}})
		w, h := deskW, a.deskLieH()
		if vertical {
			w, h = deskVW, deskVH
		}
		tt := ui.NewTester(a.deskView, w, h)
		tt.Frame()
		body := a.desk.bodyAt
		tt.Move(body.X+body.W/2, body.Y+body.H/2)
		for range 5 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		if err := tt.Click("锁定桌面歌词"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !a.settings.DeskLock {
			t.Errorf("vertical %v: the lock button did nothing", vertical)
		}
		// A press on the lyrics themselves is the drag's.
		a.settings.DeskLock = false
		tt.ClickAt(body.X+body.W/2, body.Y+body.H/2)
		tt.Frame()
		if a.settings.DeskLock {
			t.Errorf("vertical %v: a click on the lyrics locked them", vertical)
		}
	}
}
