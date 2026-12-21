package app

import (
	"image"
	"math"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
)

// The main window's own background picture (#222, #162): one the listener
// chose, behind the sidebar and the pages, under a veil of the window's
// color as thick as they want, sharp or blurred. Copied into the app's
// data, for the original to be moved or deleted.

// pageImageName is the copy's name in the app's data, its extension kept.
const pageImageName = "page-background"

// pageImageLong is the most pixels across the picture keeps, sharp: a
// window as large as a 4K screen at 150 %, no more held on the GPU.
const pageImageLong = 2560

// pageImageShow is how much of the picture shows through its veil by
// default, and the least and most the listener can choose.
const (
	pageImageShowDefault = 0.3
	pageImageShowMin     = 0.1
	pageImageShowMax     = 0.9
)

// pageImageRetry is how long a load of the picture may take before it is
// tried again, as lost.
const pageImageRetry = 10 * time.Second

// pageImageState is the picture as loaded: for which file, blurred or not.
type pageImageState struct {
	path    string
	blur    bool
	loading time.Time // when the load on its way began, zero for none
	failed  bool
	bmp     *ui.Bitmap
	w, h    int
}

// pageImageShowOf is how much of the picture shows through its veil.
func (s settings) pageImageShowOf() float32 {
	v := s.PageImageShow
	if v == 0 {
		v = pageImageShowDefault
	}
	return float32(max(pageImageShowMin, min(v, pageImageShowMax)))
}

// pageImageOn says the main window shows the picture now: one chosen, and
// loaded. Saving power, the window is plain.
func (a *app) pageImageOn() bool {
	s := &a.settings
	if s.PowerSaver {
		return false
	}
	if s.PageImage == "" {
		// The one there was, fading out.
		return a.pageImgOut.bmp != nil
	}
	a.loadPageImage()
	g := &a.pageImg
	return g.bmp != nil && g.path == s.PageImage
}

// loadPageImage loads the picture chosen, off the main thread, once per
// file and blur: a picture that fails says so once. Not before the window
// is there to hand it to: the first frames are built before it is, and what
// is posted then is dropped, which left the picture loading for good, never
// shown (test.23). A load that never came back is tried again after
// pageImageRetry.
func (a *app) loadPageImage() {
	s, g := &a.settings, &a.pageImg
	if s.PageImage == "" || a.win == nil || (g.path == s.PageImage && g.blur == s.PageImageBlur && (g.bmp != nil || g.failed)) {
		return
	}
	if !g.loading.IsZero() && time.Since(g.loading) < pageImageRetry {
		return
	}
	path, blur := s.PageImage, s.PageImageBlur
	g.loading = time.Now()
	go func() {
		img, err := readPageImage(path, blur)
		a.post(func() {
			g.loading = time.Time{}
			g.path, g.blur, g.failed = path, blur, err != nil
			if err != nil {
				g.bmp = nil
				a.toast = "背景图片读取失败，请换一张"
				return
			}
			b := img.Bounds()
			g.bmp, g.w, g.h = ui.NewBitmap(img), b.Dx(), b.Dy()
		})
	}()
}

// readPageImage decodes the picture at path, no larger than pageImageLong
// across, or blurred: shrunk, softened and drawn large, as the cover's
// backdrops are.
func readPageImage(path string, blur bool) (image.Image, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := decodeImage(b)
	if err != nil {
		return nil, err
	}
	if blur {
		return blurPageImage(img), nil
	}
	return fitImage(img, pageImageLong), nil
}

// fitImage returns img no more than long pixels across or down, its shape
// kept.
func fitImage(img image.Image, long int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= long && h <= long {
		return img
	}
	k := float64(long) / float64(max(w, h))
	out := image.NewRGBA(image.Rect(0, 0, max(1, int(math.Round(float64(w)*k))), max(1, int(math.Round(float64(h)*k)))))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, b, xdraw.Src, nil)
	return out
}

// blurPageImage is img shrunk to 160 across its longer side and blurred,
// its shape kept: drawn large, it is a soft field of its colors.
func blurPageImage(img image.Image) *image.RGBA {
	small := fitImage(img, 160)
	b := small.Bounds()
	w, h := b.Dx(), b.Dy()
	px := make([][3]float64, w*h)
	for y := range h {
		for x := range w {
			r, g, bl, _ := small.At(b.Min.X+x, b.Min.Y+y).RGBA()
			px[y*w+x] = [3]float64{float64(r >> 8), float64(g >> 8), float64(bl >> 8)}
		}
	}
	tmp := make([][3]float64, w*h)
	for range 3 {
		boxBlurRect(px, tmp, w, h, 4)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, p := range px {
		for c := range 3 {
			out.Pix[4*i+c] = uint8(math.Max(0, math.Min(255, p[c])))
		}
		out.Pix[4*i+3] = 255
	}
	return out
}

// boxBlurRect blurs px of w×h pixels by a box of radius r, across then
// down, clamping at the edges.
func boxBlurRect(px, tmp [][3]float64, w, h, r int) {
	d := float64(2*r + 1)
	for y := range h {
		for x := range w {
			var s [3]float64
			for k := -r; k <= r; k++ {
				p := px[y*w+max(0, min(w-1, x+k))]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			tmp[y*w+x] = [3]float64{s[0] / d, s[1] / d, s[2] / d}
		}
	}
	for y := range h {
		for x := range w {
			var s [3]float64
			for k := -r; k <= r; k++ {
				p := tmp[max(0, min(h-1, y+k))*w+x]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			px[y*w+x] = [3]float64{s[0] / d, s[1] / d, s[2] / d}
		}
	}
}

// imagePageBackdrop paints the picture behind the sidebar and the pages:
// the window's color, the picture over it filling the window, cut to its
// shape, at the share the listener chose, and over the top and the foot a
// little more of the window's color, where the bars are.
func (a *app) imagePageBackdrop(page ui.Element) {
	g, bg := &a.pageImg, a.pal.bg
	show := a.settings.pageImageShowOf()
	if a.settings.PageImage == "" {
		// None chosen: the one there was goes out.
		g, show = &a.pageImgOut, 0
	}
	// It comes in as it loads, and goes out as another comes.
	show = page.AnimateTo("page-image", show, ui.Animation{Duration: backdropFade})
	if g == &a.pageImgOut && (show < 0.005 || a.motion == motionOff) {
		a.pageImgOut = pageImageState{}
	}
	bmp, w, h := g.bmp, float32(g.w), float32(g.h)
	page.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, bg, 0)
		if bmp == nil || w <= 0 || h <= 0 {
			return
		}
		p.Clip(r, 0, func() {
			p.ImageRegion(bmp, ui.Rect{}, coverRect(r, w, h), ui.ImageOptions{Tint: white.Alpha(show)})
		})
		// The bars over the top and the foot read on it as on the page.
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: min(120, r.H/3)}, ui.LinearGradient{Angle: 180, From: bg.Alpha(0.35), To: bg.Alpha(0)}, 0)
		foot := min(140, r.H/3)
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - foot, W: r.W, H: foot}, ui.LinearGradient{Angle: 180, From: bg.Alpha(0), To: bg.Alpha(0.4)}, 0)
	})
}
