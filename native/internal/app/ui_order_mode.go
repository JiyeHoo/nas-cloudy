package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The order mode of the listener's own playlist, from its three dots: its
// rows are there to be dragged, a press on one chooses it rather than plays
// it, and those chosen are dragged together. Each move is kept as it is made;
// 完成 or Escape only leaves.

// startOrder enters the order mode of pl, its songs in view.
func (a *app) startOrder(pl *netease.Playlist) {
	a.batch = batchSelection{on: true, order: true, playlist: pl.ID, selected: map[int64]bool{}}
	// In the playlist's own order, all of it.
	v := &a.plView
	v.sort, v.query, v.album = 0, "", ""
	a.orderGlide = 4
	a.redraw()
}

// ordering reports whether the order of playlist id is being changed.
func (a *app) ordering(id int64) bool { return a.batch.order && a.batchActive(id) }

// orderGlides brings the songs up under the window's top as the order mode
// begins at the head of the page, which leaves room for few of them. The
// list takes a scroll state a frame after it is given one, and says then
// where it is (listFloats).
func (a *app) orderGlides(c *ui.Context, top float32) {
	if a.orderGlide <= 0 {
		return
	}
	c.AnimationFrame()
	a.orderGlide--
	switch a.orderGlide {
	case 2:
		if first, _ := a.trackList.Visible(); first > 0 || a.songDrag.base <= top {
			a.orderGlide = 0
			return
		}
		a.listLocate, a.listAim = -1, 0
		a.listScroll = ui.ScrollState{}
		a.listScroll.ScrollTo(0, 0, ui.Animation{Delay: time.Hour, Duration: time.Millisecond})
	case 0:
		// The line over the songs stays in view with them.
		y := a.listScroll.Y + a.songDrag.base - top - 60
		a.listScroll.ScrollTo(0, max(0, min(y, a.listScroll.MaxY)), listGlide)
	}
}

// songGrip is what a row is dragged by, as it shows: two columns of dots.
func songGrip(c *ui.Context, p palette, held bool) {
	ink := p.faint
	if held {
		ink = p.muted
	}
	grip := ui.Box(c.Key("grip")).Size(16, 20).Shrink(0)
	ink = grip.AnimateColor("ink", ink, motionHover)
	grip.Draw(func(pt *ui.Painter, b ui.Rect) {
		for x := range 2 {
			for y := range 3 {
				pt.Fill(ui.Rect{X: b.X + 4 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, ink, 1.25)
			}
		}
	})
}

// orderBar is the row over the player bar in the order mode: what to do, or
// how many are chosen, and 完成.
func (a *app) orderBar(c *ui.Context, pl *netease.Playlist, foreground float32) {
	pal := a.pal
	n := a.batchCount(pl)
	bar := a.floatBar(c.Key("order-bar")).Opacity(foreground)
	bar.Children(func() {
		ui.Icon(c, iconReorder).Size(16, 16).Shrink(0).TextColor(pal.accent)
		words := "拖动歌曲调整顺序，松手即保存"
		if n > 0 {
			words = "拖动其中一首，选中的会一起移动"
		}
		if n > 0 {
			ui.Textf(c, "已选 %d 首", n).FontSize(12.5).FontWeight(600).TextColor(pal.text).SingleLine().Shrink(0)
		}
		ui.Text(c, words).FontSize(12.5).TextColor(pal.muted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		if n > 0 && pillButton(c.Key("order-none"), nil, "取消选择", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.batch.selected = map[int64]bool{}
		}
		if pillButton(c.Key("order-done"), iconCheck, "完成", pal.accent, pal.onAccent).Clicked() {
			a.cancelBatch()
		}
	})
}
