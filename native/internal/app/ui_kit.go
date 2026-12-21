package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// scrollEdgeFade changes the alpha of the scrolled content itself. Narrow
// bands blend the layer on the GPU and CPU without drawing a colored veil.
type scrollEdgeFade struct {
	depth, top, bottom float32
}

func (scrollEdgeFade) EffectMargin() ui.Point { return ui.Point{} }

func (f scrollEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X, Y: inset.Y + from*scale, W: box.W * scale, H: (to - from) * scale}
		dst := ui.Rect{X: box.X, Y: box.Y + from, W: box.W, H: to - from}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	edge := min(f.depth, box.H/4)
	top, bottom := float32(0), box.H
	if f.top > 0 {
		top = edge
	}
	if f.bottom > 0 {
		bottom -= edge
	}
	draw(top, bottom, 1)
	const bands = 24
	for i := range bands {
		from, to := edge*float32(i)/bands, edge*float32(i+1)/bands
		alpha := easeRange((from+to)/2, 0, edge)
		if f.top > 0 {
			draw(from, to, lerp(1, alpha, f.top))
		}
		if f.bottom > 0 {
			draw(box.H-to, box.H-from, lerp(1, alpha, f.bottom))
		}
	}
}

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        ui.Color // the content's background
	sidebar   ui.Color // under the sidebar where no material shows
	text      ui.Color
	muted     ui.Color
	faint     ui.Color
	hairline  ui.Color
	hover     ui.Color
	press     ui.Color
	accent    ui.Color
	onAccent  ui.Color
	cardShade ui.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        ui.Hex("#141416"),
			sidebar:   ui.Hex("#1c1c1f"),
			text:      ui.Hex("#f5f5f7"),
			muted:     ui.RGBA(235, 235, 245, 0.56),
			faint:     ui.RGBA(235, 235, 245, 0.3),
			hairline:  ui.RGBA(255, 255, 255, 0.07),
			hover:     ui.RGBA(255, 255, 255, 0.06),
			press:     ui.RGBA(255, 255, 255, 0.1),
			accent:    ui.Oklch(0.66, 0.2, 22),
			onAccent:  ui.Hex("#ffffff"),
			cardShade: ui.RGBA(0, 0, 0, 0.45),
		}
	}
	return palette{
		bg:        ui.Hex("#ffffff"),
		sidebar:   ui.Hex("#f4f4f6"),
		text:      ui.Hex("#1d1d1f"),
		muted:     ui.RGBA(60, 60, 67, 0.62),
		faint:     ui.RGBA(60, 60, 67, 0.32),
		hairline:  ui.RGBA(0, 0, 0, 0.07),
		hover:     ui.RGBA(0, 0, 0, 0.04),
		press:     ui.RGBA(0, 0, 0, 0.08),
		accent:    ui.Oklch(0.6, 0.21, 24),
		onAccent:  ui.Hex("#ffffff"),
		cardShade: ui.RGBA(0, 0, 0, 0.16),
	}
}

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(c *ui.Context, icon *ui.SVG, size float32, color ui.Color, label string) ui.Element {
	b := roundButton(c, size, color, label)
	b.Children(func() { ui.Icon(c, icon).Size(size, size) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton(c *ui.Context, playing bool, size float32, color ui.Color) ui.Element {
	b := roundButton(c, size, color, "播放/暂停")
	b.Children(func() { playPause(c, b, playing, size) })
	return b
}

// playPause draws the icon of b, a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(c *ui.Context, b ui.Element, playing bool, size float32) {
	to := float32(0)
	if playing {
		to = 1
	}
	v := b.AnimateTo("playing", to, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box(c).Size(size, size).Children(func() {
		for _, icon := range []struct {
			svg   *ui.SVG
			shown float32
		}{{iconPlay, 1 - v}, {iconPause, v}} {
			if icon.shown <= 0.01 {
				continue
			}
			s := 0.4 + 0.6*icon.shown
			ui.Icon(c, icon.svg).Absolute().Top(0).Left(0).Size(size, size).Scale(s, s).Opacity(min(icon.shown, 1))
		}
	})
}

// roundButton is the button of iconButton, without its icon.
func roundButton(c *ui.Context, size float32, color ui.Color, label string) ui.Element {
	b := ui.ButtonBase(c).Size(size+16, size+16).Center().Radius(999).Label(label).TextColor(color)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	return b
}

// pillButton is a rounded button with an icon and a label.
func pillButton(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color) ui.Element {
	b := pillBase(c, bg, fg)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14)
		}
		ui.Text(c, label).FontSize(14).FontWeight(600).SingleLine()
	})
	return b
}

// pillIcon is a pillButton with no words, round, label its tooltip.
func pillIcon(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color) ui.Element {
	b := pillBase(c, bg, fg).PaddingX(0).Width(36).Justify(ui.Center).Shrink(0).Label(label).Tooltip(label)
	b.Children(func() { ui.Icon(c, icon).Size(14, 14) })
	return b
}

// pillBase is the capsule of a pillButton, with nothing on it yet.
func pillBase(c *ui.Context, bg, fg ui.Color) ui.Element {
	b := ui.ButtonBase(c).Height(36).PaddingX(18).Gap(8).Radius(999).AlignItems(ui.Center).TextColor(fg)
	fill := bg
	if b.Hovered() {
		fill = bg.Mix(ui.RGB(255, 255, 255), 0.12)
	}
	b.Background(b.AnimateColor("bg", fill, motionHover))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	return b
}

type trackCoverKey struct {
	account int
	id      int64
	local   string
}

func (a *app) trackCoverIdentity(tr *netease.Track) any {
	if tr.ID != 0 {
		return trackCoverKey{account: a.accountGen, id: tr.ID}
	}
	if tr.LocalPath != "" {
		return trackCoverKey{account: a.accountGen, local: tr.LocalPath}
	}
	return nil
}

// coverBitmap fetches url at px and, when hold is true, keeps the element's
// last displayed artwork while a replacement URL loads. If fallbackPx > 0 and
// nothing is held yet, an already-cached copy at fallbackPx fills in while px
// loads.
func (a *app) coverBitmap(box ui.Element, hold bool, url string, px, fallbackPx int) *ui.Bitmap {
	art := a.art.get(netease.Sized(url, px), false)
	bmp := bitmap(art)
	if !hold {
		if bmp == nil && fallbackPx > 0 {
			bmp = bitmap(a.art.peek(netease.Sized(url, fallbackPx)))
		}
		return bmp
	}
	held := ui.Local(box, "artwork", func() *artwork { return nil })
	switch {
	case url == "":
		*held = nil
	case bmp != nil:
		*held = art
	case bitmap(*held) != nil:
		bmp = bitmap(*held)
	case fallbackPx > 0:
		if small := a.art.peek(netease.Sized(url, fallbackPx)); bitmap(small) != nil {
			*held = small
			bmp = small.bmp
		}
	}
	return bmp
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(c *ui.Context, url string, px int, size, radius float32) ui.Element {
	return a.coverBox(c, nil, url, px, size, radius)
}

// trackCover shows a song's cover and keeps its last displayed image while a
// replacement URL for the same song loads.
func (a *app) trackCover(c *ui.Context, tr *netease.Track, px int, size, radius float32) ui.Element {
	return a.coverBox(c, a.trackCoverIdentity(tr), tr.Album.PicURL, px, size, radius)
}

func (a *app) coverBox(c *ui.Context, key any, url string, px int, size, radius float32) ui.Element {
	p := a.pal
	if key != nil {
		c = c.Key(key)
	}
	box := ui.Box(c).Size(size, size).Radius(radius).Center()
	bmp := a.coverBitmap(box, key != nil, url, px, 0)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(p.hover)
	}
	box.Children(func() {
		if in < 1 {
			ui.Icon(c, iconNote).Size(size*0.3, size*0.3).TextColor(p.faint).Opacity(1 - in)
		}
		artImage(c, bmp, radius, in)
	})
	return box
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artIn returns how far bmp has faded in on el, the element that shows it
// or its placeholder: over a moment once it loads while el shows, and at
// once if it was ready as el first showed.
func artIn(el ui.Element, bmp *ui.Bitmap) float32 {
	if bmp == nil {
		return el.Jump("art", 0)
	}
	return el.AnimateTo("art", 1, artFade)
}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(c *ui.Context, bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius)
	if in < 1 {
		img.Opacity(in)
	}
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plays formats a play count as people in China read it.
func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color ui.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// segmented is a segmented control: segments of one width in a quiet
// track, with nothing between them, the one chosen raised on a capsule
// that slides to the next as it changes, its name in the text's own
// color and weight where the others' are muted. It reports whether
// the user chose another. It is the app's one segmented control: the
// settings, the pages' tabs, the effects and the support page all use
// it (the albums' list/grid switch draws the same with its own glide).
func (a *app) segmented(c *ui.Context, selected *int, labels ...string) bool {
	return a.segmentedControl(c, selected, labels, true, nil)
}

// segment is one segment of a segmented control: its words, or an icon
// with the words as its name and tooltip.
type segment struct {
	label string
	icon  *ui.SVG
	tip   string
}

// The segmented control's measures: a track 30 tall, the capsule inset by
// 3, both round at the ends (999); an icon's segment is 38 wide.
const (
	segHeight = 30
	segInset  = 3
	segIconW  = 38
)

// segmentColors are a segmented control's track, its capsule and a held
// segment's shade, on dark or on light: the albums' switch has them too.
func segmentColors(dark bool) (track, capsule, press ui.Color) {
	if dark {
		return white.Alpha(0.07), white.Alpha(0.17), white.Alpha(0.07)
	}
	return ui.RGBA(0, 0, 0, 0.055), white, ui.RGBA(0, 0, 0, 0.06)
}

// segmentedControl can hide its selection while another mode plays, and
// handles a click on the already selected segment as well as a new one.
func (a *app) segmentedControl(c *ui.Context, selected *int, labels []string, active bool, pick func(int)) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l}
	}
	return a.segmentedOf(c, "", selected, segs, active, pick)
}

// segmentedIcons is a segmented control of icons, named by labels.
func (a *app) segmentedIcons(c *ui.Context, selected *int, icons []*ui.SVG, labels []string, pick func(int)) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l, icon: icons[i]}
	}
	return a.segmentedOf(c, "", selected, segs, true, pick)
}

// segmentedTips is a segmented control of words, each explained by its tip
// as the pointer rests on it.
func (a *app) segmentedTips(c *ui.Context, selected *int, labels, tips []string) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l, tip: tips[i]}
	}
	return a.segmentedOf(c, "", selected, segs, true, nil)
}

// segmentedNamed is a segmented control of words named as a whole, as
// assistive technology reads it: 歌词文件格式 for LRC / SRT.
func (a *app) segmentedNamed(c *ui.Context, name string, selected *int, labels ...string) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l}
	}
	return a.segmentedOf(c, name, selected, segs, true, nil)
}

func (a *app) segmentedOf(c *ui.Context, name string, selected *int, segs []segment, active bool, pick func(int)) bool {
	t := c.Theme()
	const height, inset = segHeight, segInset
	width := float32(0)
	labelPadding := float32(30)
	if len(segs) >= 4 && phoneBrowser(c) {
		labelPadding = 12
	}
	for _, s := range segs {
		if s.icon != nil {
			width = max(width, segIconW)
			continue
		}
		w, _ := c.MeasureText(0, ui.Span{Text: s.label, Size: 13})
		width = max(width, w+labelPadding)
	}
	track, capsule, press := segmentColors(t.Dark)
	before := *selected
	parts := ui.SegmentedBase(c, selected, len(segs))
	if name != "" {
		parts.Track.Label(name)
	}
	if pick != nil {
		parts.Track.OnChange(func() { pick(*selected) })
	}
	// Full motion, or full as it was chosen in this very control: the
	// slide away from it still lifts.
	liquid := !a.settings.PowerSaver && !a.settings.opaque && (a.motion == motionFull || time.Since(a.mk.fullAt) < 800*time.Millisecond)
	if a.motion == motionFull {
		a.mk.fullAt = time.Now()
	}
	slide := ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}}
	if liquid {
		slide = lensSlide
	}
	at := parts.Track.AnimateTo("at", float32(*selected), slide)
	n := len(segs)
	hasSelection := active && *selected >= 0 && *selected < n
	dark := t.Dark
	// lift is how far the capsule has risen into a lens of liquid glass,
	// as it is held or slides to another segment: it falls back as it
	// lands.
	var lift float32
	held := false
	parts.Track.Height(height).Padding(inset).Radius(999).Background(track).Draw(func(p *ui.Painter, r ui.Rect) {
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !hasSelection || lift >= 0.999 {
			return
		}
		stay, round := 1-lift, pill.H/2
		if dark {
			p.Shadow(pill, round, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.28*stay))
		} else {
			p.Shadow(pill, round, 0, 0.5, 1, 0, ui.RGBA(0, 0, 0, 0.16*stay))
			p.Shadow(pill, round, 0, 2, 6, 0, ui.RGBA(0, 0, 0, 0.08*stay))
		}
		p.Fill(pill, capsule.Alpha(stay), round)
	}).Children(func() {
		for i, s := range segs {
			seg := parts.Segment(i).Width(width).Height(height - 2*inset).Center().Radius(999).Label(s.label)
			if s.icon != nil {
				seg.Tooltip(s.label)
			} else if s.tip != "" {
				seg.Tooltip(s.tip)
			}
			if pick != nil {
				seg.OnClick(func() { pick(i) })
			}
			on := hasSelection && i == *selected
			if i == *selected && *selected != before {
				a.mk.segAt = seg.Bounds()
			}
			bg := ui.Transparent
			if seg.Pressed() && !on {
				bg = press
			}
			seg.Background(seg.AnimateColor("bg", bg, motionHover))
			color, weight := t.Text.Alpha(0.62), 400
			if on {
				color, weight = t.Text, 600
			} else if seg.Hovered() {
				color = t.Text
			}
			color = seg.AnimateColor("ink", color, motionHover)
			seg.Children(func() {
				if s.icon != nil {
					ui.Icon(c, s.icon).Size(15, 15).TextColor(color)
					return
				}
				ui.Text(c, s.label).FontSize(13).FontWeight(weight).TextColor(color).SingleLine()
			})
			if on && seg.Pressed() {
				held = true
			}
		}
		if !liquid {
			return
		}
		lift = lensLift(parts.Track, at, float32(*selected), held)
		if !hasSelection || lift <= 0.01 {
			return
		}
		// The lens: larger than the capsule, the names under it bent
		// through it.
		a.liquidLens(c, "lens", ui.Rect{X: inset + at*width, Y: inset, W: width, H: height - 2*inset}, lift, 0.1, 0.2)
	})
	return *selected != before
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(c *ui.Context, pg *paged, next func()) {
	foot := ui.Row(c.Key("foot")).Height(56).Gap(12).Center()
	foot.Children(func() {
		switch {
		case pg.loading:
			ui.Text(c, "正在加载…").FontSize(12.5).TextColor(a.pal.muted)
		case pg.err != "":
			ui.Text(c, pg.err).FontSize(12.5).TextColor(a.pal.muted)
			if ui.Button(c.Key("retry"), "重试").Clicked() {
				next()
			}
		}
	})
	_, h := c.Size()
	if b := foot.Bounds(); pg.more && !pg.loading && pg.err == "" && b.W > 0 && b.Y < 2*h {
		next()
	}
}
