package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// The desktop lyrics' options of #233, #255 and #173: kept on the desktop,
// no unlock button, where the lines line up, how opaque they are, and the
// line coming in as it changes.

// deskOpacityMin is the least DeskOpacity: fainter, the lyrics are hard to
// find on the screen at all.
const deskOpacityMin = 0.3

// deskOpacity is how opaque the lyrics are.
func (a *app) deskOpacity() float32 {
	if o := a.settings.DeskOpacity; o > 0 {
		return float32(max(deskOpacityMin, min(o, 1)))
	}
	return 1
}

// deskAlign is where lying lines line up.
func (a *app) deskAlign() ui.Align {
	switch a.settings.DeskAlign {
	case "left":
		return ui.Start
	case "right":
		return ui.End
	}
	return ui.Center
}

// deskAligns are DeskAlign's choices, as the panel offers them.
var deskAligns = []struct{ id, label string }{{"left", "靠左"}, {"", "居中"}, {"right", "靠右"}}

// sinkDesk puts the lyrics back under the other windows, kept on the
// desktop, their unlock button just over them: both under the others.
func (a *app) sinkDesk() {
	if !a.settings.DeskDown || a.deskWin == nil || a.deskFly.win != nil {
		return
	}
	if u := a.desk.unlockWin; u != nil && u.IsVisible() {
		sinkWindow(u.NativeHandle())
	}
	sinkWindow(a.deskWin.NativeHandle())
}

// deskSwap is the line of the lying lyrics changing: the new one rising in
// as the one before goes up and out (#173), from at; zero, none is.
type deskSwap struct {
	key      string // the line showing: when it is sung, and its words
	at       time.Time
	old      deskMain // the line before, going, and what showed under it
	oldNext  string
	lastMain deskMain // the line showing, and under it, for the next swap
	lastNext string
}

// How the line changes: the new one in over deskSwapIn, rising deskSwapRise
// DIPs, the old out over deskSwapOut, rising as far; in Lite, both fade
// only, quicker.
const (
	deskSwapIn     = 320 * time.Millisecond
	deskSwapOut    = 150 * time.Millisecond
	deskSwapLiteIn = 180 * time.Millisecond
	deskSwapRise   = 8
)

// deskSwapping notes the line m, with next under it, showing at now, and
// returns how far in the new line is and how far out the old one, 1 for
// none changing. The line changes at once with motion off, the switch off,
// or while it flies out of its button or back.
func (a *app) deskSwapping(c *ui.Context, m deskMain, next string, flying bool) (in, out float32) {
	s := &a.desk.swap
	now := c.Now()
	key := fmt.Sprintf("%d\x00%s", m.at, m.text)
	if key != s.key {
		if s.key != "" && !a.settings.DeskStill && a.motion != motionOff && !flying && s.lastMain.text != "" {
			s.old, s.oldNext, s.at = s.lastMain, s.lastNext, now
		} else {
			s.at = time.Time{}
		}
		s.key = key
	}
	s.lastMain, s.lastNext = m, next
	if s.at.IsZero() {
		return 1, 1
	}
	dur, outDur := deskSwapIn, deskSwapOut
	if a.motion != motionFull {
		dur, outDur = deskSwapLiteIn, deskSwapLiteIn
	}
	gone := now.Sub(s.at)
	if gone >= max(dur, outDur) {
		s.at = time.Time{}
		return 1, 1
	}
	c.AnimationFrame()
	return clamp01(float32(gone) / float32(dur)), clamp01(float32(gone) / float32(outDur))
}

// deskSwapPose is where the new line is, in, and the old one, out: faded
// and risen in Full, faded only else.
func (a *app) deskSwapPose(in, out float32) (inAlpha, inY, outAlpha, outY float32) {
	inAlpha, outAlpha = easeOutCubic(in), 1-easeOutCubic(out)
	if a.motion == motionFull {
		// Critically damped: in place without passing it.
		inY = deskSwapRise * (1 - easeOutCubic(in))
		outY = -deskSwapRise * easeOutCubic(out)
	}
	return
}

// deskSwapOld is the line before, going: over where the new one comes, at
// alpha, risen y, lit whole as it was by its end.
func (a *app) deskSwapOld(c *ui.Context, look deskLook, scale float32, align ui.Align, pill bool, alpha, y float32) {
	s := &a.desk.swap
	m := s.old
	sung := m.end + time.Minute
	// As wide as it was, not the new line: it reaches past it, toward the
	// side the lines grow to.
	was := ui.Column(c.Key("was")).Absolute().Top(0).Gap(3).AlignItems(align).
		Opacity(alpha).Translate(0, y).PassThrough()
	switch align {
	case ui.Start:
		was.Left(0).Right(-deskW)
	case ui.End:
		was.Left(-deskW).Right(0)
	default:
		was.Left(-deskW).Right(-deskW)
	}
	if pill {
		was.Padding(10, 28)
	}
	was.Children(func() {
		if m.reading != "" {
			a.deskLine(c, "reading", m.reading, nil, sung, a.deskNextSize(m.reading, deskReadingSize*scale), look, false, false)
		}
		a.deskLine(c, "main", m.text, m.words, sung, m.size, look, true, false)
		if s.oldNext != "" {
			a.deskLine(c, "next", s.oldNext, nil, sung, a.deskNextSize(s.oldNext, 19*scale), look, false, false)
		}
	})
}

// deskPill is the capsule behind lying lyrics, fill, as wide and tall as
// they are, going from the line before's size to the new one's as the line
// changes, rather than jumping (#173): anchored to the side the lines line
// up by, grown downward.
func (a *app) deskPill(body ui.Element, fill ui.Color, align ui.Align) {
	const radius = 26
	b := body.LayoutBounds()
	if b.W <= 0 {
		body.Radius(radius).Background(fill)
		return
	}
	var anim ui.Animation
	switch {
	case a.motion == motionFull && !a.settings.DeskStill:
		anim = ui.Animation{Spring: ui.SpringOptions{Duration: deskSwapIn}}
	case a.motion == motionLite && !a.settings.DeskStill:
		anim = ui.Animation{Duration: deskSwapLiteIn}
	}
	w := body.AnimateTo("pill-w", b.W, anim)
	h := body.AnimateTo("pill-h", b.H, anim)
	body.Draw(func(p *ui.Painter, r ui.Rect) {
		x := r.X + (r.W-w)/2
		switch align {
		case ui.Start:
			x = r.X
		case ui.End:
			x = r.X + r.W - w
		}
		p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: h}, fill, min(radius, h/2))
	})
}
