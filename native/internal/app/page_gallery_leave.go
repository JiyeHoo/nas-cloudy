package app

import (
	"math"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// Deleting a picture of the gallery: the card burns from the 删除 pressed
// (page_gallery_burn.go), and from 0.9 s the cards after it slide up a
// place, with a light spring, to close the gap. For a while after,
// 撤销删除 in the gallery's head puts it back, coming in again as the
// others make room.

// pageLeave is a picture of the gallery burning, or, back, coming in
// again, since at. dotW is how wide its 删除 was when pressed, where the
// fire starts.
type pageLeave struct {
	item pageImageItem
	at   time.Time
	back bool
	dotW float32
	// wasChosen is set if it was the background as it started to go.
	wasChosen bool
	// burn is set if it burns: on the GPU, in the full motion.
	burn bool
	// read brings the picture's copy, read as it starts to go, to write it
	// back if 撤销删除 asks; nil for a picture of the listener's own, which
	// is not deleted. Its file is deleted once read: on Windows a file open
	// cannot be.
	read chan []byte
}

// pageUndo is a picture just deleted, which 撤销删除 can put back where it
// was, chosen again if it was, until pageUndoFor has passed.
type pageUndo struct {
	item   pageImageItem
	index  int
	chosen bool
	data   []byte
	at     time.Time
}

// pageUndoFor is how long 撤销删除 is offered.
const pageUndoFor = 8 * time.Second

// The times of coming back, and of Lite; burnSlide and so on those of
// burning.
const (
	pageBackCard = 80 * time.Millisecond // it comes in, until pageBackDone
	pageBackRoom = 340 * time.Millisecond
	pageBackDone = 440 * time.Millisecond
	// Lite: a fade, a little smaller, the others sliding without a spring.
	pageLiteFade      = 180 * time.Millisecond
	pageLiteSlideFrom = 90 * time.Millisecond
	pageLiteDone      = 270 * time.Millisecond
)

// pageLeaveLook is how far a picture is on its way at a moment: card gone
// (0 all there, 1 gone), as it fades in Lite or comes back, name under
// it, slide of the cards after it (0 where they were, 1 a place up, a
// little past it on the spring), burn how long it has burnt, if it burns,
// and done.
type pageLeaveLook struct {
	card, name, slide float32
	burn              time.Duration
	burning, done     bool
}

// look is how far l is at now, in motion m.
func (l *pageLeave) look(m int, now time.Time) pageLeaveLook {
	t := now.Sub(l.at)
	span := func(from, to time.Duration) float32 {
		if to <= from {
			return b2f(t >= to)
		}
		return clamp01(float32(t-from) / float32(to-from))
	}
	if m == motionFull && !l.back && !l.burn {
		m = motionLite // no GPU to burn on
	}
	switch {
	case m == motionOff:
		k := float32(1)
		if l.back {
			k = 0
		}
		return pageLeaveLook{card: k, name: k, slide: k, done: true}
	case m == motionLite:
		fade := easeOutCubic(span(0, pageLiteFade))
		if l.back {
			return pageLeaveLook{card: 1 - fade, name: 1 - fade, slide: 1 - easeOutCubic(span(0, pageLiteFade)), done: t >= pageLiteFade}
		}
		return pageLeaveLook{card: fade, name: fade, slide: easeOutCubic(span(pageLiteSlideFrom, pageLiteDone)), done: t >= pageLiteDone}
	case l.back:
		return pageLeaveLook{
			card:  1 - easeOutCubic(span(pageBackCard, pageBackDone)),
			name:  1 - easeOutCubic(span(pageBackCard+120*time.Millisecond, pageBackDone)),
			slide: 1 - easeOutCubic(span(0, pageBackRoom)),
			done:  t >= pageBackDone,
		}
	}
	return pageLeaveLook{
		card:    b2f(t >= burnFront),
		name:    easeOutCubic(span(0, 400*time.Millisecond)),
		slide:   springOut(span(burnSlide, burnSlide+burnClose)),
		burn:    t,
		burning: true,
		done:    t >= burnDone,
	}
}

// springOut runs from 0 to 1 as a light spring settles, a little past 1 on
// the way, and exactly 1 at its end.
func springOut(t float32) float32 {
	if t >= 1 {
		return 1
	}
	f := func(t float64) float64 { return 1 - math.Exp(-7*t)*math.Cos(6*t) }
	return float32(f(float64(t)) / f(1))
}

// startPageDelete starts the picture it on its way out of the gallery: the
// background it was is none at once, and it goes from the list as the
// motion ends (settlePageLeave). Another on its way goes at once.
func (a *app) startPageDelete(it pageImageItem, dotW float32, now time.Time) {
	g := &a.pageGallery
	a.settlePageLeave(now, true)
	l := &pageLeave{item: it, at: now, dotW: dotW, burn: now.Sub(g.gpuAt) < 2*time.Second || burnAlways}
	g.leave = l
	if a.settings.PageImage == it.Path {
		a.choosePageImage("")
		l.wasChosen = true
	}
	if isKeptPageImage(it.Path) {
		l.read = make(chan []byte, 1)
		go func() {
			b, _ := os.ReadFile(it.Path)
			l.read <- b
		}()
	}
	a.redraw()
}

// settlePageLeave ends the picture on its way, if its motion is over at
// now, or at once if asked: one going leaves the list, deleted, and may be put back for a
// while; one coming back is simply there.
func (a *app) settlePageLeave(now time.Time, atOnce bool) {
	g := &a.pageGallery
	l := g.leave
	if l == nil || !atOnce && !l.look(a.motion, now).done {
		return
	}
	g.leave = nil
	if l.back {
		return
	}
	index := slices.IndexFunc(a.pageImages(), func(it pageImageItem) bool { return it.Path == l.item.Path })
	if index < 0 {
		return
	}
	// Its copy, to write back if asked, read by now as a rule.
	var data []byte
	if l.read != nil {
		data = <-l.read
	}
	a.settlePageUndo()
	g.undo = &pageUndo{item: l.item, index: index, chosen: l.wasChosen, data: data, at: now}
	a.deletePageImage(l.item.Path)
}

// settlePageUndo stops offering to put back the picture last deleted.
func (a *app) settlePageUndo() {
	g := &a.pageGallery
	if u := g.undo; u != nil {
		g.undo = nil
		if g.thumbs != nil {
			delete(g.thumbs, u.item.Path)
		}
	}
}

// undoPageDelete puts the picture last deleted back where it was, its copy
// written again, chosen again if it was, coming out of its dot.
func (a *app) undoPageDelete(now time.Time) {
	g := &a.pageGallery
	u := g.undo
	if u == nil {
		return
	}
	g.undo = nil
	if isKeptPageImage(u.item.Path) {
		if u.data == nil || os.WriteFile(u.item.Path, u.data, 0o644) != nil {
			a.toast = "没能恢复这张图片"
			return
		}
	}
	a.settlePageLeave(now, true)
	s := &a.settings
	list := slices.Clone(a.pageImages())
	s.PageImages = slices.Insert(list, min(u.index, len(list)), u.item)
	if u.chosen {
		a.choosePageImage(u.item.Path)
	} else {
		a.changed()
	}
	g.leave = &pageLeave{item: u.item, at: now, back: true, dotW: 24}
	a.redraw()
}

// pageSlotShift is how far the card at place j of the grid, cols across,
// stands from its place, slide of the way to the one before it: a card
// after one going moves up into its place, and after one coming back,
// it moves from there to make room.
func (a *app) pageSlotShift(j, cols int, slide float32) (dx, dy float32) {
	if j <= 0 || cols <= 0 {
		return 0, 0
	}
	col, row := j%cols, j/cols
	pc, pr := (j-1)%cols, (j-1)/cols
	return float32(pc-col) * (pageCardW + 14) * slide, float32(pr-row) * a.pageGallery.cellH * slide
}

// pageLeaving is the look of the card of it, if it is on its way.
func (a *app) pageLeaving(it pageImageItem, now time.Time) (pageLeaveLook, bool) {
	l := a.pageGallery.leave
	if l == nil || it.Path == "" || l.item.Path != it.Path {
		return pageLeaveLook{}, false
	}
	return l.look(a.motion, now), true
}

// pageBurnFrom is where a card's fire starts: the middle of its 删除, as
// wide as it was when pressed, in DIPs from the card's corner.
func pageBurnFrom(dotW float32) ui.Point {
	return ui.Point{X: 8 + max(dotW, 24)/2, Y: 20}
}

// pageLeaveCard poses the card of a picture on its way, look: burning,
// coming back in as a material arriving, a little small and soft first,
// or, in Lite, a little smaller as it fades.
func (a *app) pageLeaveCard(card ui.Element, look pageLeaveLook) {
	l := a.pageGallery.leave
	switch {
	case a.motion == motionLite || a.motion == motionFull && l != nil && !l.back && !l.burn:
		k := 1 - 0.04*look.card
		card.Scale(k, k).Opacity(1 - look.card)
	case look.burning && l != nil:
		if look.card >= 1 {
			card.Opacity(0) // burnt
			return
		}
		card.Effect(burnEffect(look.burn, pageBurnFrom(l.dotW), pageCardW, pageCardH, 14, a.pal.dark))
	case look.card > 0.001:
		k := 1 - 0.06*look.card
		card.Scale(k, k).Opacity(1 - look.card).Blur(6 * look.card)
	}
}

// pageBurnSparks draws the sparks and flakes off a card burning, over it,
// and over the cards about it.
func (a *app) pageBurnSparks(c *ui.Context, look pageLeaveLook) {
	l := a.pageGallery.leave
	if l == nil || !look.burning {
		return
	}
	from, t, dark := pageBurnFrom(l.dotW), look.burn, a.pal.dark
	ui.Box(c.Key("burn-sparks")).Absolute().Left(0).Top(0).Size(pageCardW, pageCardH).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.AnimationFrame()
			drawBurnParticles(p, r, t, from, dark)
		})
}

// pageBurnLight is how the fire of a card burning lights the card at place
// j of the grid, cols across, and where it is, from that card's corner.
func (a *app) pageBurnLight(j, cols int, now time.Time) (float32, ui.Point) {
	g := &a.pageGallery
	l := g.leave
	if l == nil || l.back || !l.burn || a.motion != motionFull || cols <= 0 {
		return 0, ui.Point{}
	}
	i := slices.IndexFunc(a.pageImages(), func(it pageImageItem) bool { return it.Path == l.item.Path }) + 1 // 不使用 is first
	if i <= 0 || j == i {
		return 0, ui.Point{}
	}
	k, at := burnLight(j-i, now.Sub(l.at), pageBurnFrom(l.dotW), pageCardW, pageCardH)
	// From the burning card's corner to this one's.
	ox := float32(j%cols-i%cols) * (pageCardW + 14)
	oy := float32(j/cols-i/cols) * g.cellH
	return k, ui.Point{X: at.X - ox, Y: at.Y - oy}
}
