package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// With NM_BURN set to a folder, saves one card burning at the times in
// NM_BURN_AT (ms, comma separated), on the CPU.
func TestBurnCardFrames(t *testing.T) {
	dir := os.Getenv("NM_BURN")
	if dir == "" {
		t.Skip("NM_BURN not set")
	}
	os.MkdirAll(dir, 0o755)
	src, _ := filepath.Abs(filepath.Join("..", "..", "docs", "media", "cover-colors.jpg"))
	thumb := readPageThumb(src)
	var ms []int
	for _, f := range strings.Split(os.Getenv("NM_BURN_AT"), ",") {
		var v int
		fmt.Sscan(f, &v)
		ms = append(ms, v)
	}
	dark := os.Getenv("NM_BURN_DARK") != ""
	for _, at := range ms {
		now := time.Duration(at) * time.Millisecond
		tt := ui.NewTester(func(c *ui.Context) {
			pal := paletteFor(c.Theme())
			ui.Box(c).Size(300, 260).Background(pal.bg).Children(func() {
				card := ui.Box(c.Key("card")).Absolute().Left(64).Top(110).Size(pageCardW, pageCardH).Radius(14)
				card.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Clip(r, 14, func() { drawPagePreview(p, r, thumb, 1, false, pal.dark, pal.bg, pal.text) })
					p.Stroke(r, pal.text.Alpha(0.08), 14, 1)
				})
				card.Effect(burnEffect(now, pageBurnFrom(24), pageCardW, pageCardH, 14, pal.dark))
				card.Children(func() {
					ui.Box(c).Absolute().Left(8).Top(8).Size(24, 24).Radius(999).Background(dangerColor)
				})
				ui.Box(c).Absolute().Left(64).Top(110).Size(pageCardW, pageCardH).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
					drawBurnParticles(p, r, now, pageBurnFrom(24), pal.dark)
				})
			})
		}, 300, 260)
		tt.SetDark(dark)
		start := time.Now()
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("burn-%04d.png", at)))
		png.Encode(f, tt.Image())
		f.Close()
		t.Logf("%d ms drawn in %v", at, time.Since(start))
	}
}
