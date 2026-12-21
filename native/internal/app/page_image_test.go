package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// redPicture is a picture w×h, red, to tell it from the window's colors.
func redPicture(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 230, 30, 40, 255
	}
	path := filepath.Join(t.TempDir(), "red.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
	return path
}

// withPageImage has a show the picture at path as its background, loaded
// as loadPageImage would, which posts it to the window there is none of.
func withPageImage(t *testing.T, a *app, path string, blur bool) {
	t.Helper()
	img, err := readPageImage(path, blur)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.PageImage, a.settings.PageImageBlur = path, blur
	b := img.Bounds()
	a.pageImg = pageImageState{path: path, blur: blur, bmp: ui.NewBitmap(img), w: b.Dx(), h: b.Dy()}
}

// The listener's picture shows behind the pages (#222): the page is the
// picture's color under the window's, where it was the window's alone; not
// while saving power.
func TestPageImageShowsBehindPages(t *testing.T) {
	pageAt := func(a *app) color.Color {
		tt := ui.NewTester(a.view, 1200, 780)
		tt.Frame()
		tt.Frame()
		return tt.Image().At(900, 400)
	}
	a := playerBarLayoutApp()
	a.settings.SidebarGlass, a.settings.MainGlass = false, false
	r0, g0, _, _ := pageAt(a).RGBA()

	a = playerBarLayoutApp()
	a.settings.SidebarGlass, a.settings.MainGlass = false, false
	withPageImage(t, a, redPicture(t, 64, 48), false)
	if !a.pageImageOn() {
		t.Fatal("the picture is not on")
	}
	r1, g1, _, _ := pageAt(a).RGBA()
	if int(r1>>8)-int(g1>>8) < 60 || int(r0>>8)-int(g0>>8) > 20 {
		t.Errorf("the page is r %d g %d with the picture, r %d g %d without", r1>>8, g1>>8, r0>>8, g0>>8)
	}

	a.settings.PowerSaver = true
	if a.pageImageOn() {
		t.Error("the picture shows while saving power")
	}
}

// A blurred picture keeps its shape, small; a sharp one is no larger than
// pageImageLong across.
func TestPageImageSizes(t *testing.T) {
	wide := image.NewRGBA(image.Rect(0, 0, 4000, 2000))
	if b := blurPageImage(wide).Bounds(); b.Dx() != 160 || b.Dy() != 80 {
		t.Errorf("blurred: %v", b)
	}
	if b := fitImage(wide, pageImageLong).Bounds(); b.Dx() != pageImageLong || b.Dy() != pageImageLong/2 {
		t.Errorf("sharp: %v", b)
	}
	small := image.NewRGBA(image.Rect(0, 0, 300, 200))
	if fitImage(small, pageImageLong) != image.Image(small) {
		t.Error("a small picture was scaled")
	}
}

// 自定义背景 says the picture chosen and opens the gallery of those kept:
// chosen, the settings offer how much of it shows and whether it is soft
// (#222).
func TestPageImageSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.tab = settingsAppearance
	tt := ui.NewTester(a.settingsBody, 640, 4000)
	tt.Frame()
	if !tt.HasText("自定义背景") || !tt.HasText("未使用") {
		t.Fatal("no row for the background")
	}
	if tt.HasText("图片显示程度") {
		t.Error("offers how much shows of no picture")
	}
	withPageImage(t, a, redPicture(t, 8, 8), false)
	a.settings.PageImageLabel = "夕阳.jpg"
	tt.Frame()
	for _, s := range []string{"夕阳.jpg", "图片显示程度", "模糊图片"} {
		if !tt.HasText(s) {
			t.Errorf("chosen, no %s", s)
		}
	}
	if err := tt.Click("自定义背景"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if !a.pageGallery.open || !tt.HasText("添加图片") || !tt.HasText("不使用") {
		t.Fatal("the gallery did not open")
	}
	a.setPageImage("")
	if a.settings.PageImage != "" || a.settings.PageImageLabel != "" || a.pageImg.bmp != nil {
		t.Errorf("removed, still %+v", a.settings.PageImage)
	}
}

// The gallery keeps the pictures added, chooses the one clicked, and
// deletes one on a second click of its delete button, its copy with it; the
// one chosen deleted, none is (#222).
func TestPageGallery(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionOff
	dir := t.TempDir()
	keep := func(name string) pageImageItem {
		path := filepath.Join(dir, pageImageName+"-"+name+".png")
		b, _ := os.ReadFile(redPicture(t, 8, 8))
		os.WriteFile(path, b, 0o644)
		return pageImageItem{Path: path, Label: name + ".png"}
	}
	one, two := keep("one"), keep("two")
	a.addPageImages([]pageImageItem{one, two}, false)
	if a.settings.PageImage != one.Path || len(a.pageImages()) != 2 {
		t.Fatalf("added two: chose %q of %d", a.settings.PageImage, len(a.pageImages()))
	}
	a.pageGallery.open = true
	tt := ui.NewTester(func(c *ui.Context) { a.pageGalleryPane(c, ui.Rect{}) }, 900, 700)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("背景：two.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.PageImage != two.Path || a.settings.PageImageLabel != "two.png" {
		t.Errorf("clicked two: chose %q", a.settings.PageImage)
	}
	// Delete asks first; the second click deletes it, and its copy.
	r, ok := tt.Find("背景：two.png")
	if !ok {
		t.Fatal("no card")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if err := tt.Click("删除 two.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.pageImages()) != 2 {
		t.Fatal("deleted at the first click")
	}
	if err := tt.Click("确认删除 two.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.pageImages()) != 1 || a.settings.PageImage != "" {
		t.Errorf("deleted: %d kept, %q chosen", len(a.pageImages()), a.settings.PageImage)
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(two.Path); !os.IsNotExist(err) {
		t.Error("its copy is still there")
	}
	// 不使用 chooses none.
	a.choosePageImage(one.Path)
	tt.Frame()
	if err := tt.Click("背景：不使用"); err != nil {
		t.Fatal(err)
	}
	if a.settings.PageImage != "" {
		t.Error("不使用 kept a picture")
	}
	// A picture chosen before the gallery is kept in it.
	b := newTestApp()
	b.settings = defaultSettings()
	b.settings.PageImage, b.settings.PageImageLabel = one.Path, "old.png"
	if got := b.pageImages(); len(got) != 1 || got[0].Path != one.Path {
		t.Errorf("an older picture is not in the gallery: %v", got)
	}
}

// With NM_FRAMES set, saves the main window with a picture behind it, sharp
// and blurred, light and dark, and without, for looking at them.
func TestPageImageFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	pic, _ := filepath.Abs(filepath.Join("..", "..", "docs", "media", "backdrops.jpg"))
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, c := range []struct {
			name      string
			pic, blur bool
			show      float64
			sideGlass bool
		}{{"none", false, false, 0, true}, {"sharp", true, false, 0, true}, {"sharp-70", true, false, 0.7, true}, {"blur", true, true, 0, true}} {
			a := playerBarLayoutApp()
			a.route = route{page: pageHome}
			if c.pic {
				withPageImage(t, a, pic, c.blur)
				a.settings.PageImageShow = c.show
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetDark(dark)
			for range 3 {
				tt.Frame()
			}
			f, err := os.Create(filepath.Join(dir, theme+"-"+c.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}

// With NM_FRAMES set, saves the settings' rows of the picture, chosen.
func TestPageImageSettingsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.tab = settingsAppearance
		withPageImage(t, a, redPicture(t, 8, 8), false)
		a.settings.PageImageLabel = "夕阳.jpg"
		tt := ui.NewTester(a.settingsBody, 640, 1500)
		tt.SetDark(dark)
		tt.Frame()
		tt.Frame()
		name := "settings-light.png"
		if dark {
			name = "settings-dark.png"
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
}

// Before the window is there, the picture does not begin to load: what it
// posted then was dropped, and it stayed loading for good (test.23).
func TestPageImageWaitsForTheWindow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.PageImage = redPicture(t, 8, 8)
	a.loadPageImage()
	if !a.pageImg.loading.IsZero() {
		t.Error("began to load with no window to hand the picture to")
	}
}

// With NM_FRAMES set, saves the gallery open over the settings, light and
// dark, with pictures of the repository's own, the second chosen.
func TestPageGalleryFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	var items []pageImageItem
	for _, name := range []string{"backdrops.jpg", "cover-colors.jpg", "settings.jpg"} {
		p, _ := filepath.Abs(filepath.Join("..", "..", "docs", "media", name))
		items = append(items, pageImageItem{Path: p, Label: name})
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.tab = settingsAppearance
		a.settings.PageImages = items
		a.settings.PageImage, a.settings.PageImageLabel = items[1].Path, items[1].Label
		a.pageGallery.thumbs = map[string]*pageThumb{}
		for _, it := range items {
			a.pageGallery.thumbs[it.Path] = readPageThumb(it.Path)
		}
		a.pageGallery.open = true
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			a.settingsBody(c)
		}, 900, 760)
		tt.SetDark(dark)
		for range 5 {
			tt.Frame()
			tt.Advance(120 * time.Millisecond)
		}
		name := "gallery-light.png"
		if dark {
			name = "gallery-dark.png"
		}
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, tt.Image())
		f.Close()
	}
}

// 自定义背景 opens the gallery, and a second click on it closes it: the
// press closed it, outside it, and the click it ended in opened it again.
func TestPageGalleryRowToggles(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.tab = settingsAppearance
	tt := ui.NewTester(a.settingsBody, 900, 1400)
	tt.Frame()
	r, ok := tt.Find("自定义背景")
	if !ok {
		t.Fatal("no row")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	click := func() {
		tt.Press(x, y)
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
		tt.Release(x, y)
		for range 4 {
			tt.Frame()
			tt.Advance(100 * time.Millisecond)
		}
	}
	click()
	if !a.pageGallery.open {
		t.Fatal("did not open")
	}
	// The pane is over the middle of the window, the row by its side.
	click()
	if a.pageGallery.open {
		t.Fatal("clicked again: opened again")
	}
	tt.Advance(time.Second)
	click()
	if !a.pageGallery.open {
		t.Error("a later click did not open it")
	}
}
