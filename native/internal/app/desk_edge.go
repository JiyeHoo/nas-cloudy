package app

import (
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The lyrics on the desktop go right up to any edge of the screen (#109):
// their tools go on the side of them toward the middle of the screen, so
// that they never keep the lyrics off an edge. Lying in the screen's top
// half, the tools are under the lyrics, in its bottom half over them;
// standing in its left half, they are on the lyrics' right, in its right
// half on their left. Only the lyrics and that side of them are kept on the
// screen; along it, the tools slide back onto the screen as far as they would
// leave it (deskPlace.nudge).
//
// The lyrics stay where they are in their window whichever side their tools
// are on: the window has room for the tools all around them, and the tools
// alone move, deskToolsGap from the lyrics however large they are. Lying,
// the lyrics hang deskToolsRoom under the window's top; standing,
// deskBodyPad. Where they are left (settings DeskX, DeskY) is where a window
// would be with them deskToolsRoom under its top, as lying lyrics always
// were: standing ones' window is deskShift(true) lower than DeskY.

// A deskSide is the side of the lyrics their tools are on.
type deskSide uint8

const (
	deskToolsOver deskSide = iota
	deskToolsUnder
	deskToolsLeft
	deskToolsRight
)

// deskPlace is where the tools are: their side, and how far they slide along
// it to stay on the screen.
type deskPlace struct {
	side  deskSide
	nudge float32
}

const (
	deskBodyPad    = 6  // standing lyrics under their window's top
	deskToolsGap   = 8  // between the lyrics and their tools, any side
	deskToolsThick = 30 // how thick the tools' capsule is
	// deskSideSlack is how far past the screen's middle the lyrics go before
	// their tools go over to its other side: dragged about the middle, they
	// would flip back and forth.
	deskSideSlack = 24
)

// deskBodyTop is how far under their window's top lyrics hang, standing or
// lying.
func deskBodyTop(vertical bool) float32 {
	if vertical {
		return deskBodyPad
	}
	return deskToolsRoom
}

// deskShift is how much lower than where the lyrics are left (DeskY) their
// window is.
func deskShift(vertical bool) int {
	return int(deskToolsRoom - deskBodyTop(vertical))
}

// deskShiftNow is deskShift for the lyrics' window as it is.
func (a *app) deskShiftNow() int { return deskShift(a.desk.vertical) }

// deskBodyTop is how far under the window's top the lyrics hang now.
func (a *app) deskBodyTop() float32 { return deskBodyTop(a.desk.vertical) }

// deskLieH is how tall the lying lyrics' window is: room for the lyrics at
// their largest, the reading over them (deskExtraH), and their tools over or
// under them.
func (a *app) deskLieH() int { return deskH + a.deskExtraH() + deskToolsRoom }

// setDeskPlace puts the tools where p says, and draws the window again for it.
func (a *app) setDeskPlace(p deskPlace) {
	if a.desk.place == p {
		return
	}
	a.desk.place = p
	if a.deskWin != nil {
		a.deskWin.Invalidate()
	}
}

// deskToolsRect is where the tools' capsule, tw×th, is beside lyrics at body,
// on side, before it slides along (deskPlace.nudge).
func deskToolsRect(body ui.Rect, side deskSide, tw, th float32) ui.Rect {
	cx := body.X + body.W/2 - tw/2
	switch side {
	case deskToolsUnder:
		return ui.Rect{X: cx, Y: body.Y + body.H + deskToolsGap, W: tw, H: th}
	case deskToolsLeft:
		return ui.Rect{X: body.X - deskToolsGap - tw, Y: body.Y, W: tw, H: th}
	case deskToolsRight:
		return ui.Rect{X: body.X + body.W + deskToolsGap, Y: body.Y, W: tw, H: th}
	}
	return ui.Rect{X: cx, Y: body.Y - deskToolsGap - th, W: tw, H: th}
}

// deskSides are the sides the tools may be on, lying or standing.
func deskSides(vertical bool) [2]deskSide {
	if vertical {
		return [2]deskSide{deskToolsLeft, deskToolsRight}
	}
	return [2]deskSide{deskToolsOver, deskToolsUnder}
}

// deskSideFor is the side for lyrics lying or standing at body, a rectangle on
// the screen, in area: toward the screen's middle. From cur, the side they
// are on, they go over only once the lyrics are deskSideSlack past it.
func deskSideFor(area mygo.Rectangle, body ui.Rect, vertical bool, cur deskSide) deskSide {
	at, mid := body.Y+body.H/2, float32(area.Y)+float32(area.Height)/2
	near, far := deskToolsUnder, deskToolsOver // the side in the first half, the other
	if vertical {
		at, mid = body.X+body.W/2, float32(area.X)+float32(area.Width)/2
		near, far = deskToolsRight, deskToolsLeft
	}
	switch {
	case cur == near && at < mid+deskSideSlack:
		return near
	case cur == far && at > mid-deskSideSlack:
		return far
	case at < mid:
		return near
	}
	return far
}

// areaOf is the area r is in: the one its middle is in, or the one it has
// the most of; -1 if none.
func areaOf(areas []mygo.Rectangle, r ui.Rect) int {
	cx, cy := int(r.X+r.W/2), int(r.Y+r.H/2)
	best, most := -1, 0
	for i, a := range areas {
		if cx >= a.X && cy >= a.Y && cx < a.X+a.Width && cy < a.Y+a.Height {
			return i
		}
		ow := min(int(r.X+r.W), a.X+a.Width) - max(int(r.X), a.X)
		oh := min(int(r.Y+r.H), a.Y+a.Height) - max(int(r.Y), a.Y)
		if ow > 0 && oh > 0 && ow*oh > most {
			best, most = i, ow*oh
		}
	}
	return best
}

func clampF(v, lo, hi float32) float32 { return max(lo, min(v, hi)) }

// deskNudge is how far tools at r, on the screen, slide along their side to
// stay in area: across for lying lyrics, up or down for standing ones.
func deskNudge(area mygo.Rectangle, r ui.Rect, vertical bool) float32 {
	if vertical {
		return clampF(r.Y, float32(area.Y), float32(area.Y+area.Height)-r.H) - r.Y
	}
	return clampF(r.X, float32(area.X), float32(area.X+area.Width)-r.W) - r.X
}

// deskFit places lyrics left at x, y (DeskX, DeskY), lying or standing: body
// is where they are in their window across (its X and W) and how tall, tw×th
// how large their tools are, and cur the side the tools are on. The tools go
// toward the middle of the screen the lyrics are on, and the lyrics with that
// side of them are brought onto it as little as it takes; the tools slide
// along to stay on it. It returns where the lyrics go, again as DeskX, DeskY,
// and where their tools are; ok is false if no area has them.
func deskFit(areas []mygo.Rectangle, x, y int, body ui.Rect, tw, th float32, vertical bool, cur deskSide) (nx, ny int, p deskPlace, ok bool) {
	b := body
	b.Y = deskBodyTop(vertical)
	wx, wy := float32(x), float32(y+deskShift(vertical))
	on := ui.Rect{X: wx + b.X, Y: wy + b.Y, W: b.W, H: b.H}
	i := areaOf(areas, on)
	if i < 0 {
		return x, y, deskPlace{side: cur}, false
	}
	area := areas[i]
	p.side = deskSideFor(area, on, vertical, cur)
	tools := deskToolsRect(b, p.side, tw, th)
	// What is kept on the screen: the lyrics, and their tools across from
	// them, not along.
	keep := b
	if vertical {
		x0, x1 := min(b.X, tools.X), max(b.X+b.W, tools.X+tools.W)
		keep.X, keep.W = x0, x1-x0
	} else {
		y0, y1 := min(b.Y, tools.Y), max(b.Y+b.H, tools.Y+tools.H)
		keep.Y, keep.H = y0, y1-y0
	}
	kx := clampF(wx+keep.X, float32(area.X), float32(area.X+area.Width)-float32(math.Ceil(float64(keep.W))))
	ky := clampF(wy+keep.Y, float32(area.Y), float32(area.Y+area.Height)-float32(math.Ceil(float64(keep.H))))
	wx, wy = kx-keep.X, ky-keep.Y
	tools.X, tools.Y = tools.X+wx, tools.Y+wy
	p.nudge = deskNudge(area, tools, vertical)
	nx = int(math.Round(float64(wx)))
	ny = int(math.Round(float64(wy))) - deskShift(vertical)
	return nx, ny, p, true
}

// deskPlaceAt is where the tools of the lyrics' window at win go, as it is:
// for the tools to go over to the other side as the lyrics are dragged across
// the screen's middle, and slide along as they are dragged past its edge,
// without the lyrics moving.
func (a *app) deskPlaceAt(areas []mygo.Rectangle, win mygo.Rectangle) (deskPlace, bool) {
	v := a.desk.vertical
	w := deskW
	if v {
		w = deskVW
	}
	b := a.deskBodyRect(v, w)
	b.Y = deskBodyTop(v)
	on := ui.Rect{X: float32(win.X) + b.X, Y: float32(win.Y) + b.Y, W: b.W, H: b.H}
	i := areaOf(areas, on)
	if i < 0 {
		return a.desk.place, false
	}
	p := deskPlace{side: deskSideFor(areas[i], on, v, a.desk.place.side)}
	tw, th := a.deskToolsSize(v)
	tools := deskToolsRect(b, p.side, tw, th)
	tools.X, tools.Y = tools.X+float32(win.X), tools.Y+float32(win.Y)
	p.nudge = deskNudge(areas[i], tools, v)
	return p, true
}

// deskToolsSize is how large the tools' capsule is, lying or standing: as
// laid out last, or as it first is.
func (a *app) deskToolsSize(vertical bool) (float32, float32) {
	if t := a.desk.toolsAt; t.W > 0 && a.desk.vertical == vertical {
		return t.W, t.H
	}
	if vertical {
		return deskToolsThick, 230
	}
	return 300, deskToolsThick
}

// deskToolsNow is where the tools' capsule is in the lyrics' window now,
// slid as far as it slides.
func (a *app) deskToolsNow() ui.Rect {
	w := deskW
	if a.desk.vertical {
		w = deskVW
	}
	body := a.deskBodyRect(a.desk.vertical, w)
	body.Y = a.deskBodyTop()
	tw, th := a.deskToolsSize(a.desk.vertical)
	r := deskToolsRect(body, a.deskSideNow(), tw, th)
	if a.desk.vertical {
		r.Y += a.desk.place.nudge
	} else {
		r.X += a.desk.place.nudge
	}
	return r
}

// deskSideNow is the side the tools are on, one of the lyrics' window as it
// is made, lying or standing.
func (a *app) deskSideNow() deskSide {
	s := deskSides(a.desk.vertical)
	if p := a.desk.place.side; p == s[0] || p == s[1] {
		return p
	}
	return s[0]
}

// deskBodyRect is where the lyrics are in their window, w wide, lying or
// standing: as laid out last, or as they show at first.
func (a *app) deskBodyRect(vertical bool, w int) ui.Rect {
	if b := a.desk.bodyAt; b.W > 0 && a.desk.vertical == vertical {
		return b
	}
	if vertical {
		return ui.Rect{X: float32(w)/2 - 40, Y: deskBodyPad, W: 80, H: 300}
	}
	return ui.Rect{X: float32(w)/2 - 160, Y: deskToolsRoom, W: 320, H: 70}
}

// deskDrag is the lyrics being dragged: where the pointer and their window
// were as it went down.
type deskDrag struct {
	on   bool
	from mygo.Point
	win  mygo.Point
}

// deskDraggable makes e a handle the lyrics are dragged by. They move their
// window themselves, following the pointer on the screen, rather than handing
// it to the system to move as a title bar: the system keeps a window's top on
// the screen as it moves it, which kept lying lyrics deskToolsRoom off the
// screen's top, the room over them in their window (#109).
//
// The element whose input is handled takes the presses of all inside it, the
// tools' buttons too, which then could not be pressed: a press on the tools
// is left to them.
func (a *app) deskDraggable(e ui.Element) ui.Element {
	at := e.LayoutBounds()
	return e.HandleInput(func(ev ui.InputEvent) bool {
		d := &a.desk.drag
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 || a.settings.DeskLock || a.deskOnTools(at.X+ev.X, at.Y+ev.Y) {
				return false
			}
			// Taken, the window there to move or not, as it is: none in
			// tests.
			d.on = a.deskWin != nil && mygo.App.IsReady()
			if d.on {
				b := a.deskWin.Bounds()
				d.from, d.win = mygo.Screen.CursorScreenPoint(), mygo.Point{X: b.X, Y: b.Y}
			}
			return true
		case ui.InputPointerMove:
			if !d.on || a.deskWin == nil {
				return false
			}
			p := mygo.Screen.CursorScreenPoint()
			a.deskWin.SetPosition(d.win.X+p.X-d.from.X, d.win.Y+p.Y-d.from.Y)
			return true
		case ui.InputPointerUp:
			if !d.on {
				return false
			}
			d.on = false
			// Kept on the desktop, back under the others once let go.
			a.sinkDesk()
			return true
		}
		return false
	})
}

// deskOnTools reports whether x, y in the lyrics' window is on their tools,
// a little around them too, as they show.
func (a *app) deskOnTools(x, y float32) bool {
	t := a.desk.toolsAt
	if t.W <= 0 || !a.desk.over {
		return false
	}
	const pad = 2
	return x >= t.X-pad && y >= t.Y-pad && x < t.X+t.W+pad && y < t.Y+t.H+pad
}
