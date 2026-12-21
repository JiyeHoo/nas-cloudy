package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Deleting a picture of the gallery burns its card (the user, 2026-12-03,
// after vibedesign.tips 014's Burn): from the 删除 pressed, a front of fire
// runs across it, the paper going gold, brown, then a clean char edged by a
// line of pale ash, flames standing up off the front in tongues, sparks and
// flakes rising as it passes, and the cards near it lit by it. From 0.9 s
// the cards after it close the gap on a light spring; at 2 s it is gone.
// The card renders into a bitmap (ui.Element.Effect), which burnShader
// draws.

// The times of the burn, from the second press on 删除.
const (
	burnFront = 1150 * time.Millisecond // the front crosses the card
	burnSlide = 900 * time.Millisecond  // the cards after it start up
	burnClose = 520 * time.Millisecond  // and close the gap
	burnDone  = 2000 * time.Millisecond // the last sparks are out
)

// burnK is the scale of the burn for a card w by h: the effect's distances
// were made for a card 432 by 130.
func burnK(w, h float32) float32 {
	return min(max(float32(math.Sqrt(float64(w*h)/(432*130))), 0.6), 1.4)
}

// burnLevel is how far the front has come at t: the field (burnField) has
// burnt where it is less.
func burnLevel(t time.Duration) float32 {
	return float32(t.Seconds())/float32(burnFront.Seconds())*1.4 - 0.1
}

// burnAlways burns a card on the CPU too, for the tests that draw it.
var burnAlways bool

// burnMargin is how far beyond the card the burn draws: flames above it,
// the light around it.
var burnMargin = ui.Point{X: 40, Y: 64}

// burnFar is the field's distance from click to the farthest corner of a
// card w by h, which the front reaches at a level of 1.
func burnFar(click ui.Point, w, h float32) float32 {
	far := float32(0)
	for _, c := range [4]ui.Point{{}, {X: w}, {Y: h}, {X: w, Y: h}} {
		dx, dy := c.X-click.X, (c.Y-click.Y)*1.15
		far = max(far, float32(math.Hypot(float64(dx), float64(dy))))
	}
	return far
}

// burnEffect is the card burning, t into it, from click, in DIPs from its
// corner, its corners radius round.
func burnEffect(t time.Duration, click ui.Point, w, h, radius float32, dark bool) ui.Effect {
	return burnShader().Effect(shader.Options{
		Uniforms: map[string]any{
			"Time":   float32(t.Seconds()),
			"Level":  burnLevel(t),
			"Click":  [2]float32{click.X, click.Y},
			"Far":    burnFar(click, w, h),
			"K":      burnK(w, h),
			"Corner": radius,
			"Dark":   b2f(dark),
		},
		MaxSampleOffset: burnMargin,
	})
}

// burnShader burns the content: what it reads is the card, its box the
// card's. The field f is where the front has reached as the level rises,
// noisy so the edge wanders and leaves pockets; d = f - Level is positive
// where it has not yet.
var burnShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(burnSource) })

const burnSource = `package main

var Time float
var Level float
var Click vec2
var Far float
var K float
var Corner float
var Dark float

func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

// noise is smooth value noise, 0 to 1.
func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * (3.0 - 2.0*f)
	a := hash(i)
	b := hash(i + vec2(1, 0))
	c := hash(i + vec2(0, 1))
	d := hash(i + vec2(1, 1))
	return mix(mix(a, b, u.x), mix(c, d, u.x), u.y)
}

// fbm is noise of five octaves, each 2.03 times as fine and half as
// strong, 0 to 1.
func fbm(p vec2) float {
	v := 0.0
	amp := 0.5
	for i := 0; i < 5; i++ {
		v += amp * noise(p)
		p = p*2.03 + 17.1
		amp *= 0.5
	}
	return v / 0.96875
}

// coarse is the field without its fine grain and pockets, which the
// flames follow; q is p in the effect's own scale.
func coarse(p vec2) float {
	q := p / K
	return length((p-Click)*vec2(1, 1.15))/Far + (fbm(q*0.018)-0.5)*0.42
}

// boxSDF is how far p is outside the card, negative inside.
func boxSDF(p vec2, size vec2, r float) float {
	q := abs(p-size*0.5) - size*0.5 + r
	return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - r
}

// band is a glow about the front, w ahead of it, where d is positive, and
// behind of it.
func band(d float, ahead float, behind float) float {
	w := behind
	if d > 0 {
		w = ahead
	}
	x := d / w
	return exp(-x * x)
}

func LayerEffect(pos vec2) vec4 {
	size := rectSize()
	q := pos / K
	sdf := boxSDF(pos, size, Corner)
	// On the card, its ring of the chosen included.
	on := 1.0 - smoothstep(3.5, 4.5, sdf)

	f := coarse(pos) + (fbm(q*0.085)-0.5)*0.05 - smoothstep(0.6, 0.78, fbm(q*0.03+40.0))*0.12
	d := f - Level

	// The paper curls back from the fire, away from where it started,
	// and up.
	lift := clamp(1.0-d/0.1, 0.0, 1.0)
	lift *= lift
	away := normalize(pos - Click + vec2(0.001, 0.001))
	src := pos - away*6.0*K*lift + vec2(0, 7.0*K*lift*lift)
	paper := layerSample(src)
	a := paper.a
	rgb := paper.rgb / max(a, 0.0001)

	// Scorched ahead of the front: gold, brown, then black.
	rgb = mix(rgb, vec3(209, 194, 173)/255.0, 0.25*lift*on)
	rgb = mix(rgb, vec3(247, 194, 102)/255.0, 0.55*(1.0-smoothstep(0.05, 0.17, d))*on)
	rgb = mix(rgb, vec3(107, 51, 18)/255.0, (1.0-smoothstep(0.008, 0.06, d))*on)
	rgb = mix(rgb, vec3(13, 9, 8)/255.0, (1.0-smoothstep(-0.006, 0.012, d))*on)

	// The char: one clean band, warm black to brown, its edge wandering
	// only slowly, ending on a fine line of pale ash, past which the paper
	// is gone.
	charD := d + (noise(q*0.05)-0.5)*0.014
	black := mix(vec3(13, 9, 8), vec3(58, 50, 46), Dark) / 255.0
	char := mix(black, mix(vec3(43, 31, 26), vec3(74, 64, 58), Dark)/255.0, clamp(-charD/0.05, 0.0, 1.0))
	rgb = mix(rgb, char, (1.0-smoothstep(-0.004, 0.0, charD))*on)
	ash := 1.0 - smoothstep(0.0025, 0.0045, abs(charD+0.05))
	rgb = mix(rgb, vec3(189, 179, 168)/255.0, 0.85*ash*on)
	a *= smoothstep(-0.0545, -0.0525, charD)

	// Heat on the side not yet burnt, flickering as it goes.
	flick := 0.72 + 0.28*noise(q*0.02+vec2(0, Time*1.5))
	rgb = mix(rgb, vec3(255, 112, 13)/255.0, band(d, 0.05, 0.012)*0.92*flick*on)
	rgb = mix(rgb, vec3(255, 204, 66)/255.0, band(d, 0.024, 0.006)*0.95*flick*on)
	rgb = mix(rgb, vec3(255, 250, 214)/255.0, band(d, 0.008, 0.008)*flick*on)
	// Stray points catching ahead of it.
	// Round, one in some cells of a grid, each where its cell puts it.
	g := q * 0.12
	cell := floor(g)
	at := vec2(0.25, 0.25) + 0.5*vec2(hash(cell+3.1), hash(cell+7.7))
	dot := step(0.8, hash(cell)) * (1.0 - smoothstep(0.1, 0.2, length(fract(g)-at)))
	spark := dot * smoothstep(0.02, 0.04, d) * (1.0 - smoothstep(0.12, 0.15, d))
	spark *= 0.6 + 0.4*sin(18.0*Time+noise(q*0.05)*30.0)
	rgb = mix(rgb, vec3(255, 184, 64)/255.0, clamp(spark, 0.0, 1.0)*on)
	out := vec4(rgb*a, a)

	// The light the fire throws on the page about it, behind the paper.
	// Gone well inside the margin the burn draws in, which would cut it
	// straight.
	near := exp(-max(sdf, 0.0)/(26.0*K)) * (1.0 - smoothstep(12.0, 30.0, sdf))
	glow := exp(-abs(d)/0.07) * near * 0.3 * (1.0 - smoothstep(1.1, 1.3, Level))
	out += vec4(vec3(255, 158, 56)/255.0*glow, glow) * (1.0 - out.a)

	// Flames standing up off the front in separate tongues: the front
	// below each point, as far as a flame there is tall, on the card.
	n1 := noise(vec2(q.x*0.045+0.6*Time, q.y*0.02+6.0*Time))
	n2 := noise(vec2(q.x*0.11+5.0, q.y*0.05+9.0*Time))
	tall := (16.0 + 72.0*smoothstep(0.32, 0.8, n1)) * K
	flame := 0.0
	for i := 0; i < 5; i++ {
		s := tall * float(i) / 4.0
		sp := pos + vec2(0, s)
		at := 1.0 - smoothstep(-6.0, 2.0, boxSDF(sp, size, Corner))
		fr := (coarse(sp) - Level) / 0.042
		flame += exp(-fr*fr) * (1.0 - smoothstep(0.0, tall, s)) * 0.5 * at
	}
	flame = min(flame, 1.0) * smoothstep(0.2, 0.62, n1*0.7+n2*0.3)
	fc := mix(vec3(255, 107, 18)/255.0, vec3(255, 194, 51)/255.0, smoothstep(0.2, 0.55, flame))
	fc = mix(fc, vec3(255, 250, 214)/255.0, smoothstep(0.55, 0.9, flame))
	fa := smoothstep(0.03, 0.62, flame) * 0.95
	return vec4(fc*fa, fa) + out*(1.0-fa)
}
`

// burnHash is a number from 0 to 1 for i and salt, the same each frame.
func burnHash(i, salt int) float32 {
	x := math.Sin(float64(i)*127.1+float64(salt)*311.7) * 43758.5453
	return float32(x - math.Floor(x))
}

// burnParticles is how many sparks and flakes a card gives off.
const burnParticles = 64

// drawBurnParticles draws the sparks and flakes off a card w by h at r's
// corner, burning t from click: each leaves as the front reaches its place
// on the card, rising and drifting, and fades.
func drawBurnParticles(p *ui.Painter, r ui.Rect, t time.Duration, click ui.Point, dark bool) {
	k := burnK(r.W, r.H)
	far := burnFar(click, r.W, r.H)
	now := float32(t.Seconds())
	n := int(burnParticles * k)
	for i := range n {
		x, y := burnHash(i, 1)*r.W, burnHash(i, 2)*r.H
		// When the front reaches it, near enough: the field without its
		// noise.
		f := float32(math.Hypot(float64(x-click.X), float64((y-click.Y)*1.15))) / far
		leave := (f + 0.1) / 1.4 * float32(burnFront.Seconds())
		life := 0.5 + 0.7*burnHash(i, 3)
		life = min(life, float32(burnDone.Seconds())-leave)
		age := now - leave
		if age <= 0 || age >= life || life <= 0 {
			continue
		}
		u := age / life
		spark := burnHash(i, 4) < 0.8
		rise := (60 + 180*burnHash(i, 5)) * k
		if spark {
			rise *= 1.2
		} else {
			rise *= 0.8
		}
		drift := (burnHash(i, 6)*2 - 1) * 20 * k
		px := r.X + x + float32(math.Sin(float64(6*age)))*12*k*age + drift*u
		py := r.Y + y - rise*easeOutCubic(u)
		fade := 1 - easeRange(u, 0.45, 1)
		if spark {
			// A point of light, pale at its heart, cooling to orange, in a
			// faint glow.
			size := (2.5 + 2*burnHash(i, 7)) * max(k, 0.8) * (1 - 0.4*u)
			g := size * 1.3
			p.Fill(ui.Rect{X: px - g, Y: py - g, W: 2 * g, H: 2 * g}, ui.RGBA(255, 140, 30, 0.16*fade), g)
			core := ui.RGBA(255, uint8(158+90*(1-u)), uint8(41+170*(1-u)*(1-u)), fade)
			h := size / 2
			p.Fill(ui.Rect{X: px - h, Y: py - h, W: size, H: size}, core, h)
			continue
		}
		// A flake: a small ragged shape, turning as it rises.
		size := (3 + 5*burnHash(i, 7)) * max(k, 0.8)
		turn := float64(burnHash(i, 8)*6 + 3*age)
		var path ui.Path
		for v := range 5 {
			ang := turn + float64(v)*2*math.Pi/5
			rad := size / 2 * (0.6 + 0.4*burnHash(i*5+v, 9))
			vx, vy := px+rad*float32(math.Cos(ang)), py+rad*float32(math.Sin(ang))
			if v == 0 {
				path.MoveTo(vx, vy)
			} else {
				path.LineTo(vx, vy)
			}
		}
		path.Close()
		gray := ui.RGBA(196, 188, 178, 0.6*fade)
		if dark {
			gray = ui.RGBA(150, 142, 134, 0.6*fade)
		}
		p.FillPath(&path, gray)
	}
}

// burnLight is how strongly the fire lights a card dist places from the
// one burning, t into it, and where the front is, from click toward the
// far corner of a card w by h, in DIPs from that card's corner.
func burnLight(dist int, t time.Duration, click ui.Point, w, h float32) (float32, ui.Point) {
	if dist < 0 {
		dist = -dist
	}
	var k float32
	switch dist {
	case 1:
		k = 0.42
	case 2:
		k = 0.10
	default:
		return 0, ui.Point{}
	}
	// In over 150 ms, out over the last 350 ms of 1.4 s.
	s := float32(t.Seconds())
	k *= clamp01(s/0.15) * (1 - clamp01((s-1.05)/0.35))
	k *= 0.8 + 0.2*float32(math.Sin(31*float64(s))*math.Sin(13*float64(s)))
	// The front, from click toward the corner farthest from it.
	farX, farY := w, h
	if click.X > w/2 {
		farX = 0
	}
	if click.Y > h/2 {
		farY = 0
	}
	at := clamp01(burnLevel(t))
	return k, ui.Point{X: lerp(click.X, farX, at), Y: lerp(click.Y, farY, at)}
}

// burnLightShader is the firelight on a card near one burning: warm at
// Center, gone 72% of the way to Reach.
var burnLightShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Center vec2
var Reach float
var Color vec4

func Fragment(dst vec4, pos vec2) vec4 {
	k := 1.0 - smoothstep(0.0, 0.72, length(pos-Center)/Reach)
	return vec4(Color.rgb*Color.a, Color.a) * k
}
`)
})

// drawBurnLight lights a card r, k strong, from the fire at, in DIPs from
// its corner: the light on the edge facing it.
func drawBurnLight(p *ui.Painter, r ui.Rect, k float32, at ui.Point, dark bool) {
	if k <= 0.005 {
		return
	}
	// The point of r nearest the fire.
	c := ui.Point{X: min(max(at.X, 0), r.W), Y: min(max(at.Y, 0), r.H)}
	col := ui.RGBA(255, 176, 96, k)
	if dark {
		col = ui.RGBA(255, 176, 96, k/2)
	}
	burnLightShader().Draw(p, r, shader.Options{
		Uniforms: map[string]any{"Center": [2]float32{c.X, c.Y}, "Reach": 115 * burnK(r.W, r.H), "Color": col},
		Radius:   14,
	})
}
