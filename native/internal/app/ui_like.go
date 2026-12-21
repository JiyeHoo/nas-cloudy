package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// likes are the songs and episodes the listener likes, which hearts show
// filled.

// These like or unlike a song or an episode with NetEase, and ask which
// episodes the listener likes; tests replace them.
var (
	likeSong      = netease.Like
	likeProgram   = netease.LikeProgram
	programsLiked = netease.ProgramsLiked
)

// toggleLike likes a song or an episode, or unlikes it, at once in the app
// and then with NetEase, which may refuse: the heart goes back then. Signed
// out, it asks the listener to sign in.
func (a *app) toggleLike(tr *netease.Track) {
	if heartless(tr) {
		return
	}
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	if tr.ProgramID != 0 {
		a.toggleProgramLike(tr.ProgramID)
		return
	}
	if a.liked == nil {
		a.liked = map[int64]bool{}
	}
	a.editLike(tr)
}

func (a *app) toggleProgramLike(id int64) {
	like := !a.likedPrograms[id]
	gen := a.accountGen
	a.setProgramLiked(id, like)
	go func() {
		err := likeProgram(id, like)
		a.post(func() {
			a.programLikeAnswered(gen, id, like, err)
		})
	}()
}

// isLiked reports whether the listener likes tr, a song or an episode.
// heartless reports whether tr is a file NetEase knows no song of, which
// has no heart there: one put in a folder by hand. A song downloaded, or a
// file found on NetEase, is NetEase's song still, and can be liked, as in
// NetEase's own apps (1.3.9 gave no heart to any file).
func heartless(tr *netease.Track) bool {
	return tr.LocalPath != "" && tr.ID <= 0
}

func (a *app) isLiked(tr *netease.Track) bool {
	if tr.ProgramID != 0 {
		return a.likedPrograms[tr.ProgramID]
	}
	return a.liked[tr.ID]
}

// likeCurrent likes the song or episode playing, or unlikes it, from the
// keyboard (⌘D), which shows no heart: a toast says which it did.
func (a *app) likeCurrent() {
	tr := a.pl.Current()
	if tr == nil || heartless(tr) {
		return
	}
	a.toggleLike(tr)
	switch {
	case a.profile == nil:
		return // asked to sign in
	case !a.isLiked(tr):
		a.say("like", "已取消喜欢")
	case tr.ProgramID != 0:
		a.say("like", "已喜欢这期节目")
	default:
		a.say("like", "已添加到我喜欢的音乐")
	}
}

func (a *app) setLiked(id int64, like bool) {
	if like {
		if a.liked == nil {
			a.liked = map[int64]bool{}
		}
		a.liked[id] = true
	} else {
		delete(a.liked, id)
	}
}

// setProgramLiked says the listener likes an episode, or doesn't, over
// what NetEase may still answer of it.
func (a *app) setProgramLiked(id int64, like bool) {
	if a.likedPrograms == nil {
		a.likedPrograms = map[int64]bool{}
	}
	a.likedPrograms[id] = like
	delete(a.askedPrograms, id)
}

// askProgramLikes asks NetEase whether the listener likes the episodes
// ids, those not asked about yet: NetEase lists no episodes they like.
// An episode it doesn't answer of shows not liked, and isn't asked again.
func (a *app) askProgramLikes(ids []int64) {
	if a.profile == nil {
		return
	}
	var ask []int64
	for _, id := range ids {
		if _, known := a.likedPrograms[id]; !known && !a.askedPrograms[id] {
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return
	}
	if a.askedPrograms == nil {
		a.askedPrograms = map[int64]bool{}
	}
	for _, id := range ask {
		a.askedPrograms[id] = true
	}
	uid := a.profile.UserID
	gen := a.accountGen
	go func() {
		liked, _ := programsLiked(ask)
		a.post(func() {
			if gen == a.accountGen {
				a.programLikesAnswered(uid, ask, liked)
			}
		})
	}()
}

// programLikesAnswered takes NetEase's answer of whether uid likes the
// episodes asked about.
func (a *app) programLikesAnswered(uid int64, asked []int64, liked map[int64]bool) {
	if a.profile == nil || a.profile.UserID != uid {
		return
	}
	for _, id := range asked {
		// A heart clicked meanwhile knows better.
		if a.askedPrograms[id] {
			a.setProgramLiked(id, liked[id])
		}
	}
}

// likeButton is a heart that likes tr: filled in red once liked. Liking
// pops it in on a spring while a ring swells around it and confetti flies
// out; unliking lets it give a little.
func (a *app) likeButton(c *ui.Context, tr *netease.Track, size float32, color ui.Color) ui.Element {
	return a.heartButton(c, tr, size, color, a.pal.accent, iconHeart, iconHeartFill)
}

func (a *app) heartButton(c *ui.Context, tr *netease.Track, size float32, color, likedColor ui.Color, outline, filled *ui.SVG) ui.Element {
	// A file NetEase knows nothing of has no heart there.
	if heartless(tr) {
		return ui.Box(c).Size(size+16, size+16)
	}
	if tr.ProgramID != 0 {
		a.askProgramLikes([]int64{tr.ProgramID})
	}
	liked := a.isLiked(tr)
	icon, label := outline, "喜欢"
	if liked {
		icon, color, label = filled, likedColor, "取消喜欢"
	}
	// The burst goes on a wrapper, which the heart's pop does not scale.
	wrap := ui.Box(c).Center()
	var b ui.Element
	wrap.Children(func() { b = iconButton(c, icon, size, color, label) })
	scale := b.AnimateTo("pop", 1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	b.Scale(scale, scale)
	burst := ui.Local(wrap, "burst", func() time.Time { return time.Time{} })
	if b.Clicked() {
		switch {
		case a.profile == nil:
		case liked:
			b.Jump("pop", 0.8)
		default:
			b.Jump("pop", 0.2)
			*burst = c.Now()
		}
		a.toggleLike(tr)
	}
	if !burst.IsZero() {
		start, accent := *burst, likedColor
		wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if drawBurst(p, r, size, p.Now().Sub(start), accent) {
				p.AnimationFrame()
			}
		})
	}
	return wrap
}

// burstColors are the confetti's colors, around the heart's red.
var burstColors = []ui.Color{
	ui.Hex("#ff4d6d"), ui.Hex("#ff9f1c"), ui.Hex("#ffd166"),
	ui.Hex("#c77dff"), ui.Hex("#4cc9f0"), ui.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst draws the burst of a heart of size in r, at elapsed since the
// like, and reports whether it goes on.
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent ui.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // ease out

	// The ring swells from the heart and thins away, in the first half.
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// Two rings of confetti fly out, slowing, shrinking and fading; the
	// inner one a little behind and turned, as if thrown at once.
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}

// likeAnswered applies a reply only to the login that requested it.
func (a *app) likeAnswered(gen int, id int64, like bool, err error) {
	if gen != a.accountGen || a.profile == nil {
		return
	}
	e := a.likeEdits[id]
	if e == nil {
		if err != nil {
			a.setLiked(id, !like)
			a.toast = likeFailed(err, "操作失败，请稍后再试")
		}
		return
	}
	e.busy = false
	if err == nil {
		e.confirmed = like
		a.heartMade(id, like, time.Now())
		a.redCountChanged(id)
	} else if e.desired == like {
		e.desired = e.confirmed
		a.applyLike(e, e.confirmed)
		a.say("like", likeFailed(err, "操作失败，已恢复原状态，请稍后重试"))
	}
	if err != nil {
		a.likeNext = time.Now().Add(2 * time.Second)
	}
	a.sendLike(id, e)
	if len(a.likeEdits) == 0 && a.route.page == pagePlaylist && a.playlists[a.route.id] == nil {
		a.loadPlaylist(a.route.id, false)
	}
}

// likeFailed is what a heart NetEase refused says: its reason when it gives
// one, as the liked songs being full (#234), which "try again later" would
// only mislead about; otherwise fallback.
func likeFailed(err error, fallback string) string {
	if r := netease.Reason(err); r != "" {
		return "操作失败：" + r
	}
	return fallback
}

// programLikeAnswered applies a reply only to the login that requested it.
func (a *app) programLikeAnswered(gen int, id int64, like bool, err error) {
	if gen != a.accountGen || a.profile == nil {
		return
	}
	if err != nil {
		a.setProgramLiked(id, !like)
		a.toast = "操作失败，请稍后再试"
	}
}
