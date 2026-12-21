package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// galleryWith is a gallery open over nothing, its pictures kept copies of
// a red picture, named after names, the first chosen and on as the
// background.
func galleryWith(t *testing.T, names ...string) (*app, *ui.Tester, []pageImageItem) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	red := redPicture(t, 8, 8)
	var items []pageImageItem
	for _, name := range names {
		path := filepath.Join(dir, pageImageName+"-"+name+".png")
		b, _ := os.ReadFile(red)
		os.WriteFile(path, b, 0o644)
		items = append(items, pageImageItem{Path: path, Label: name + ".png"})
	}
	a.addPageImages(items, false)
	withPageImage(t, a, items[0].Path, false)
	a.pageGallery.open = true
	tt := ui.NewTester(func(c *ui.Context) { a.pageGalleryPane(c, ui.Rect{}) }, 900, 700)
	tt.Frame()
	tt.Frame()
	return a, tt, items
}

// confirmDelete presses 删除 on the card of it, then 删除 again.
func confirmDelete(t *testing.T, tt *ui.Tester, it pageImageItem) {
	t.Helper()
	r, ok := tt.Find("背景：" + it.Label)
	if !ok {
		t.Fatal("no card of " + it.Label)
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if err := tt.Click("删除 " + it.Label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认删除 " + it.Label); err != nil {
		t.Fatal(err)
	}
}

// Deleted, a picture burns before it leaves the list, the cards
// after it sliding into its place on the way; the background it was goes
// at once, fading. 撤销删除 then puts it back where it was, its copy and
// its choice with it, until it is no longer offered.
func TestPageGalleryDeleteMotion(t *testing.T) {
	a, tt, items := galleryWith(t, "one", "two", "three")
	a.motion = motionFull
	confirmDelete(t, tt, items[0])
	tt.Frame()
	if a.settings.PageImage != "" {
		t.Error("the picture deleted is still the background")
	}
	step := func(d time.Duration) {
		for end := d; end > 0; end -= 40 * time.Millisecond {
			tt.Advance(40 * time.Millisecond)
			tt.Frame()
		}
	}
	if l := a.pageGallery.leave; l == nil || l.burn {
		t.Fatal("drawn on the CPU, it burns rather than fade")
	}
	step(120 * time.Millisecond)
	if len(a.pageImages()) != 3 {
		t.Fatal("it left the list before it faded")
	}
	if dx, _ := a.pageSlotShift(2, 3, 0.5); dx >= 0 {
		t.Errorf("a card after it moves %v, not toward its place", dx)
	}
	step(pageLiteDone)
	if len(a.pageImages()) != 2 || a.pageGallery.leave != nil {
		t.Fatalf("after its motion, %d kept", len(a.pageImages()))
	}
	if _, err := os.Stat(items[0].Path); !os.IsNotExist(err) {
		t.Error("its copy is still there")
	}
	if !tt.HasText("撤销删除") {
		t.Fatal("撤销删除 is not offered")
	}
	if err := tt.Click("撤销删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pageImages(); len(got) != 3 || got[0].Path != items[0].Path {
		t.Fatalf("put back: %v", got)
	}
	if a.settings.PageImage != items[0].Path {
		t.Error("put back, it is not chosen again")
	}
	if _, err := os.Stat(items[0].Path); err != nil {
		t.Error("its copy was not written back")
	}
	if l := a.pageGallery.leave; l == nil || !l.back {
		t.Error("it did not come back in")
	}
	step(500 * time.Millisecond)
	if a.pageGallery.leave != nil {
		t.Error("coming back never ended")
	}
	// Deleted again, 撤销删除 goes after a while.
	confirmDelete(t, tt, items[1])
	step(pageLiteDone + 40*time.Millisecond)
	if a.pageGallery.undo == nil {
		t.Fatal("no undo")
	}
	tt.Advance(pageUndoFor)
	tt.Frame()
	step(300 * time.Millisecond)
	if a.pageGallery.undo != nil || tt.HasText("撤销删除") {
		t.Error("撤销删除 is offered for good")
	}
}

// Shut, the gallery ends a picture on its way and stops offering it back.
func TestPageGalleryShutSettles(t *testing.T) {
	a, tt, items := galleryWith(t, "one", "two")
	a.motion = motionFull
	confirmDelete(t, tt, items[1])
	tt.Frame()
	a.pageGallery.open = false
	tt.Frame()
	if len(a.pageImages()) != 1 || a.pageGallery.leave != nil || a.pageGallery.undo != nil {
		t.Errorf("shut: %d kept, leave %v, undo %v", len(a.pageImages()), a.pageGallery.leave, a.pageGallery.undo)
	}
}

// The cards slide in on a light spring: a little past their place, then
// exactly there at its end.
func TestPageLeaveCurves(t *testing.T) {
	peak := float32(0)
	for i := range 101 {
		peak = max(peak, springOut(float32(i)/100))
	}
	if peak <= 1 || peak > 1.06 || springOut(1) != 1 || springOut(0) != 0 {
		t.Errorf("spring: peak %v, end %v", peak, springOut(1))
	}
	// Burning, the card stays a while, the cards after it closing the gap
	// from 0.9 s.
	start := time.Now()
	l := &pageLeave{at: start, burn: true}
	if look := l.look(motionFull, start.Add(280*time.Millisecond)); look.done || !look.burning || look.slide != 0 {
		t.Errorf("burning at 280 ms: %+v", look)
	}
	if look := l.look(motionFull, start.Add(burnSlide+burnClose)); look.done || look.slide != 1 || look.card != 1 {
		t.Errorf("burnt, the gap closed: %+v", look)
	}
	if look := l.look(motionFull, start.Add(burnDone)); !look.done {
		t.Errorf("burning at its end: %+v", look)
	}
	for _, m := range []int{motionOff, motionLite, motionFull} {
		l := &pageLeave{at: time.Now().Add(-burnDone), burn: true}
		if look := l.look(m, time.Now()); !look.done || look.card != 1 || look.slide != 1 {
			t.Errorf("motion %d, done: %+v", m, look)
		}
		l.back = true
		if look := l.look(m, time.Now()); !look.done || look.card != 0 || look.slide != 0 {
			t.Errorf("motion %d, back done: %+v", m, look)
		}
	}
}

// With NM_FRAMES set, saves the gallery as its middle picture is deleted,
// every 40 ms, and as 撤销删除 puts it back, light and dark.
func TestPageGalleryDeleteFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	burnAlways = true
	defer func() { burnAlways = false }()
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := newTestApp()
		a.settings = defaultSettings()
		a.motion = motionFull
		tmp := t.TempDir()
		var items []pageImageItem
		for _, name := range []string{"backdrops.jpg", "cover-colors.jpg", "settings.jpg", "backdrops.jpg"} {
			src, _ := filepath.Abs(filepath.Join("..", "..", "docs", "media", name))
			b, _ := os.ReadFile(src)
			p := filepath.Join(tmp, fmt.Sprintf("%s-%d.jpg", pageImageName, len(items)))
			os.WriteFile(p, b, 0o644)
			items = append(items, pageImageItem{Path: p, Label: name})
		}
		a.settings.PageImages = items
		a.settings.PageImage, a.settings.PageImageLabel = items[1].Path, items[1].Label
		a.pageGallery.thumbs = map[string]*pageThumb{}
		for _, it := range items {
			a.pageGallery.thumbs[it.Path] = readPageThumb(it.Path)
		}
		a.pageGallery.open = true
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			a.pageGalleryPane(c, ui.Rect{})
		}, 760, 560)
		tt.SetDark(dark)
		for range 5 {
			tt.Frame()
			tt.Advance(120 * time.Millisecond)
		}
		save := func(name string) {
			f, _ := os.Create(filepath.Join(dir, theme+"-"+name+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
		r, _ := tt.Find("背景：" + items[1].Label)
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
		tt.Click("删除 " + items[1].Label)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		save("ask")
		tt.Click("确认删除 " + items[1].Label)
		for i := range 18 {
			tt.Frame()
			save(fmt.Sprintf("leave-%02d", i))
			tt.Advance(120 * time.Millisecond)
		}
		tt.Click("撤销删除")
		for i := range 14 {
			tt.Frame()
			save(fmt.Sprintf("back-%02d", i))
			tt.Advance(40 * time.Millisecond)
		}
	}
}

// None chosen, the picture that was the background fades out, rather than
// go at once.
func TestPageImageFadesOut(t *testing.T) {
	a := playerBarLayoutApp()
	a.motion = motionFull
	a.settings.SidebarGlass, a.settings.MainGlass = false, false
	withPageImage(t, a, redPicture(t, 64, 48), false)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	tt.Frame()
	redness := func() int {
		r, g, _, _ := tt.Image().At(900, 400).RGBA()
		return int(r>>8) - int(g>>8)
	}
	full := redness()
	a.choosePageImage("")
	tt.Advance(backdropFade / 3)
	tt.Frame()
	if mid := redness(); mid <= 10 || mid >= full {
		t.Errorf("a third of the way the page is %d red, from %d", mid, full)
	}
	for range 10 {
		tt.Advance(backdropFade / 4)
		tt.Frame()
	}
	if a.pageImageOn() || redness() > 10 {
		t.Errorf("it never went: on %v, %d red", a.pageImageOn(), redness())
	}
}

// The burn's shaders compile, and the fire starts at the 删除 pressed,
// reaching the far corner of the card as the front ends.
func TestBurnShaders(t *testing.T) {
	burnShader()
	burnLightShader()
	from := pageBurnFrom(24)
	if from.X != 20 || from.Y != 20 {
		t.Errorf("from %v", from)
	}
	if l := burnLevel(burnFront); l < 1.29 || l > 1.31 {
		t.Errorf("level at the front's end %v", l)
	}
	if k := burnK(pageCardW, pageCardH); k != 0.6 {
		t.Errorf("k %v", k)
	}
	if k, _ := burnLight(1, 500*time.Millisecond, from, pageCardW, pageCardH); k <= 0.2 {
		t.Errorf("next card lit %v", k)
	}
	if k, _ := burnLight(3, 500*time.Millisecond, from, pageCardW, pageCardH); k != 0 {
		t.Errorf("far card lit %v", k)
	}
}

// A picture leaving takes its row with it: the gallery eases to its new
// height rather than jump there, as it did once the picture left the
// list, long after the cards had closed the gap.
func TestPageGalleryHeightEases(t *testing.T) {
	a, tt, items := galleryWith(t, "one", "two")
	a.motion = motionFull
	g := a.growKeep("page-gallery")
	before := g.h
	confirmDelete(t, tt, items[1])
	for range 20 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
		if g.h < before {
			break
		}
	}
	tt.Frame()
	if g.h >= before {
		t.Fatalf("still %v tall, a row gone", g.h)
	}
	if g.easeTo != g.h || g.easeFrom <= g.h+1 {
		t.Fatalf("from %v to %v, %v tall: it jumped", g.easeFrom, g.easeTo, g.h)
	}
	a.motion = motionOff
	tt.Frame()
	if g.easeFrom != g.h {
		t.Error("with motion off it eases")
	}
}
