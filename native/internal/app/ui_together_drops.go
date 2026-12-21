package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// In a 一起听 room, Now Playing's progress bar has two drops: where the
// song is here, and where the other member is. Within a second or so of
// each other they make one drop, the knob as ever; when the other jumps,
// theirs glides there first, a neck stretching between the two until it
// breaks, and the listener's follows once the song has loaded there,
// flowing back into theirs. While the room does not answer, theirs is a
// ring: where they are now is not known.

// togetherDrops is where the two drops are, in points from the bar's start,
// and how fast they move.
type togetherDrops struct {
	me, them   float32
	meV, themV float32
	seen       bool // whether theirs shows
	at         time.Time
	set        bool
}

// dropRadius is a drop's radius at rest.
const dropRadius = 5

// The drops' springs: theirs as what follows the pointer (motionFast,
// 200 ms), the listener's as a lens sliding (lensSlide, 340 ms).
const (
	dropThemStiffness = 987 // (2π / 0.2 s)²
	dropMeStiffness   = 341 // (2π / 0.34 s)²
)

// stepTogetherDrops moves the drops of st toward where the two are, the
// listener at head, and returns where the listener's drop is, for the
// played part to end there; on is false outside a room.
func (a *app) stepTogetherDrops(p *ui.Painter, st *scrubState, r ui.Rect, head float32, dur float64) (float32, bool) {
	t := &a.together
	d := &st.drops
	if !t.in || r.W <= 0 {
		d.set = false
		return head, false
	}
	now := p.Now()
	meX := head - r.X
	themX, seen := float32(0), false
	if cur := a.pl.Current(); cur != nil && t.room.Connected && t.them.song == cur.ID && dur > 0 {
		themX = r.W * clamp01(float32(t.them.posAt(now).Seconds()/dur))
		seen = true
	}
	if !d.set || a.motion != motionFull {
		d.me, d.meV, d.them, d.themV, d.set = meX, 0, themX, 0, true
	} else {
		dt := float32(min(max(now.Sub(d.at).Seconds(), 0), 0.05))
		d.me, d.meV = dropFollow(d.me, d.meV, meX, dropMeStiffness, dt)
		if !d.seen {
			// Theirs comes in where the listener's is, and goes from there.
			d.them, d.themV = d.me, 0
		}
		d.them, d.themV = dropFollow(d.them, d.themV, themX, dropThemStiffness, dt)
	}
	d.seen, d.at = seen, now
	if abs32(d.me-meX) > 0.3 || seen && abs32(d.them-themX) > 0.3 {
		p.AnimationFrame()
	}
	return r.X + d.me, true
}

// dropFollow moves x, at speed v, dt toward target on a spring of
// stiffness k, critically damped, so that it arrives without overshoot. A
// target a few points away, as playing moves it, is taken at once.
func dropFollow(x, v, target, k, dt float32) (float32, float32) {
	if abs32(target-x) < 3 && abs32(v) < 20 {
		return target, 0
	}
	c := 2 * float32(math.Sqrt(float64(k)))
	const h = 1.0 / 240
	for dt > 0 {
		step := min(dt, h)
		acc := k*(target-x) - c*v
		v += acc * step
		x += v * step
		dt -= step
	}
	return x, v
}

// drawTogetherDrops draws the drops of st over the bar r, at cy; swell is
// how much the knob grows under the pointer.
func (a *app) drawTogetherDrops(p *ui.Painter, st *scrubState, r ui.Rect, cy float32, fill ui.Color, swell float32) {
	d := &st.drops
	col := solid(fill)
	rad := dropRadius + swell
	me := r.X + d.me
	if d.seen {
		them := r.X + d.them
		if a.together.unstable {
			p.Stroke(ui.Rect{X: them - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, col.Alpha(0.85), rad, 1.5)
		} else {
			drawDropNeck(p, me, them, cy, rad, col)
			p.Fill(ui.Rect{X: them - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, col, rad)
		}
	}
	p.Shadow(ui.Rect{X: me - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, rad, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.25))
	p.Fill(ui.Rect{X: me - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, col, rad)
}

// drawDropNeck draws the neck between two drops of radius rad at x1 and x2,
// as liquid draws one: thick while they touch, thinning as they part, gone
// by five radii apart.
func drawDropNeck(p *ui.Painter, x1, x2, cy, rad float32, col ui.Color) {
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	gap := x2 - x1
	reach := 5 * rad
	if gap < 0.5 || gap >= reach {
		return
	}
	k := clamp01(1 - (gap-2*rad)/(reach-2*rad))
	neck := rad * 0.9 * float32(math.Pow(float64(k), 0.6)) // half its thickness, at its middle
	if neck < 0.6 {
		return
	}
	attach := rad * 0.85
	mid := (x1 + x2) / 2
	// A quadratic's middle is a quarter of each end and half its control:
	// the control that puts the middle neck from cy.
	top := cy - 2*neck + attach
	var path ui.Path
	path.MoveTo(x1, cy-attach).QuadTo(mid, top, x2, cy-attach).LineTo(x2, cy+attach).
		QuadTo(mid, 2*cy-top, x1, cy+attach).Close()
	p.FillPath(&path, col)
}
