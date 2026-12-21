package app

import (
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// An album's, a playlist's and a podcast's page say how many saved it,
// commented on it and shared it, as NetEase's own apps do, each number on
// the button that does it (#115); the comments come out in the drawer of
// Now Playing's, beside the songs they speak of.

// albumCounts loads how many saved an album, and the like; tests replace it.
var albumCounts = netease.AlbumCounts

// pageSocial is the comments' drawer over the pages, and the numbers on the
// buttons of the page shown, as they roll.
type pageSocial struct {
	out     bool
	at      route        // the page the comments are of
	cs      commentState // the comments, kept as the drawer goes back
	gen     int          // the login they were loaded for
	k       float32      // how far out the drawer is, eased, 0 to 1
	lift    float32      // how far up its foot is, over the bar of a batch
	head    rollState    // the count over the comments
	rolls   map[string]*rollState
	rollsOf route // the page rolls are of
	// stackOf is the page whose covers showed beside it, and in which frame.
	stackOf    route
	stackFrame uint64
	// song is the song whose comments are out in place of the page's, from
	// its row's button (#245); songOn, whether they are.
	song   netease.Track
	songOn bool
}

// drawerThread names the comments the drawer over the page holds: a
// song's, or those of what the page is about.
func (a *app) drawerThread() string {
	if s := &a.more.social; s.songOn {
		return s.song.Thread()
	}
	return a.pageThread()
}

// songCommentsOut reports whether the comments of the song id are out over
// the page.
func (a *app) songCommentsOut(id int64) bool {
	s := &a.more.social
	return a.pageCommentsOut() && s.songOn && s.song.ID == id
}

// toggleSongComments brings the comments of tr out over the page, beside
// its songs, without playing it, or puts them away (#245).
func (a *app) toggleSongComments(tr netease.Track) {
	s := &a.more.social
	if a.songCommentsOut(tr.ID) {
		s.out = false
		return
	}
	s.out, s.at, s.song, s.songOn = true, a.route, tr, true
	a.loadDrawerComments()
}

// loadDrawerComments loads the comments the drawer holds, unless they are
// those loaded, for the login signed in.
func (a *app) loadDrawerComments() {
	s := &a.more.social
	thread := a.drawerThread()
	if s.cs.thread != thread || s.gen != a.accountGen {
		s.cs, s.gen = commentState{thread: thread}, a.accountGen
		a.loadComments(&s.cs)
	}
}

// pageThread names the comments of what the page shown is about, or "" if
// it has none.
func (a *app) pageThread() string {
	id := a.route.id
	switch a.route.page {
	case pageAlbum:
		return netease.AlbumThread(id)
	case pagePlaylist:
		return netease.PlaylistThread(id)
	case pagePodcast:
		return netease.PodcastThread(id)
	}
	return ""
}

// pageCommentsOut reports whether the drawer of comments is out over the
// page shown: its own, or a song's of it.
func (a *app) pageCommentsOut() bool {
	return a.more.social.out && a.more.social.at == a.route && a.drawerThread() != ""
}

// ownCommentsOut reports whether the comments of the page shown are out,
// not a song's.
func (a *app) ownCommentsOut() bool { return a.pageCommentsOut() && !a.more.social.songOn }

// togglePageComments brings the comments of the page shown out, in place
// of a song's, or puts them away.
func (a *app) togglePageComments() {
	s := &a.more.social
	if a.ownCommentsOut() {
		s.out = false
		return
	}
	s.out, s.at, s.songOn = true, a.route, false
	a.loadDrawerComments()
}

// pageCommentCount is how many comments the page shown has: as many as
// NetEase said with the page, or as its comments said since.
func (a *app) pageCommentCount(n int) int {
	if cs := &a.more.social.cs; cs.loaded && cs.thread == a.pageThread() && a.more.social.gen == a.accountGen {
		return cs.total
	}
	return n
}

// socialWide is how wide a page is, at least, for the buttons of its header
// to have all their room; playlistStack, for a playlist's to leave room for
// its covers beside.
const (
	socialWide    = 760
	playlistStack = 960
)

// headFit is how close the buttons of a header are set, and their words in
// them.
type headFit struct{ pad, gap float32 }

// headFitFor is how close they are on a page w wide: in the narrowest
// windows, all in a line still.
func headFitFor(w float32, tight bool) headFit {
	switch {
	case w < 700:
		return headFit{pad: 7, gap: 5}
	case tight:
		return headFit{pad: 12, gap: 8}
	}
	return headFit{pad: 15, gap: 10}
}

// eased is fit as the buttons of row come to it.
func (fit headFit) eased(a *app, row ui.Element) headFit {
	if a.motion == motionFull {
		fit.pad, fit.gap = row.AnimateTo("pad", fit.pad, npDrawerMove), row.AnimateTo("gap", fit.gap, npDrawerMove)
	}
	return fit
}

// headRow is the row of a header's buttons on a page w wide, in a line
// where they fit in one.
func (a *app) headRow(c *ui.Context, w float32, tight bool) (ui.Element, headFit) {
	row := ui.Row(c.Key("head-buttons"))
	fit := headFitFor(w, tight).eased(a, row)
	if w < 860 {
		row.Wrap()
	}
	return row.GapX(fit.gap).GapY(8).Margin(10, 0, 0, 0), fit
}

// playlistTight reports whether the buttons of a playlist's page w wide do
// without what words they can: the covers beside them take room too.
func playlistTight(w float32) bool {
	return w < 860 || w >= playlistStack && w < 1080
}

// wordPill is a pillButton that closes up round its icon, its words going,
// where there is no room for them.
func (a *app) wordPill(c *ui.Context, icon *ui.SVG, label string, words bool) ui.Element {
	return a.countPill(c, icon, label, 0, words)
}

// countPill is a wordPill with how many things wait in what it opens (下载队列,
// 上传列表) as a badge: after its words, or on the corner of its icon once
// they go. A plain number after the words read as which queue it was.
func (a *app) countPill(c *ui.Context, icon *ui.SVG, label string, n int, words bool) ui.Element {
	p := a.pal
	name := label
	if n > 0 {
		name = fmt.Sprintf("%s，%d 首", label, n)
	}
	b := pillBase(c, p.hover.Over(p.bg), p.text).Gap(0).Label(name)
	k := b2f(words)
	if a.motion == motionFull {
		k = b.AnimateTo("words", k, npDrawerMove)
	}
	b.PaddingX(lerp(11, 18, k))
	if !words {
		b.Tooltip(name)
	}
	b.Children(func() {
		ui.Box(c.Key("icon")).Size(14, 14).Shrink(0).Children(func() {
			ui.Icon(c, icon).Size(14, 14)
			if n > 0 && k < 0.5 {
				countBadge(c.Key("corner"), n, p.accent, p.onAccent).Absolute().Top(-7).Left(9)
			}
		})
		if k <= 0.01 {
			return
		}
		// The words stay whole, cut off by the pill as it closes.
		room := max(0, (wordPillText(label)+8+countBadgeWidth(n))*k)
		row := ui.Row(c.Key("words")).Width(room).Height(20).Shrink(0).Clip().AlignItems(ui.Center).Opacity(easeRange(k, 0.2, 0.9))
		if k < 0.99 {
			row.Effect(sideEdgeFade{depth: 22 * clamp01((1-k)*5)})
		}
		row.Children(func() {
			ui.Text(c, label).FontSize(14).FontWeight(600).SingleLine().Width(wordPillText(label)).Shrink(0).Margin(0, 0, 0, 8)
			if n > 0 && k >= 0.5 {
				countBadge(c.Key("after"), n, p.accent, p.onAccent).Margin(0, 0, 0, 6)
			}
		})
	})
	return b
}

// sideEdgeFade fades the right end of what it is on, depth DIPs of it.
type sideEdgeFade struct{ depth float32 }

func (sideEdgeFade) EffectMargin() ui.Point { return ui.Point{} }

func (f sideEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X + from*scale, Y: inset.Y, W: (to - from) * scale, H: box.H * scale}
		dst := ui.Rect{X: box.X + from, Y: box.Y, W: to - from, H: box.H}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	depth := min(f.depth, box.W)
	solid := box.W - depth
	if solid > 0 {
		draw(0, solid, 1)
	}
	const steps = 12
	for i := range steps {
		t := float32(i) / steps
		draw(solid+depth*t, solid+depth*(t+1.0/steps), 1-(t+0.5/steps))
	}
}

// wordPillText is how wide the words of a wordPill are, full-width
// characters all.
func wordPillText(label string) float32 { return float32(utf8.RuneCountInString(label))*14 + 1 }

// privatePlaylist is the Privacy of a playlist only its creator sees.
const privatePlaylist = 10

// pageDrawerFrom is how wide a page is, at least, to make room for the
// drawer: in a narrower one it goes over the songs.
const pageDrawerFrom = 1200

// pageDrawerWidth is how wide the drawer is over a page w wide.
func pageDrawerWidth(w float32) float32 { return min(npDrawerW, w-32) }

// pageDrawerGap is between the page, its scroll bar at its edge, and the
// drawer, which is 16 from the window's.
const pageDrawerGap = 8

// pageRoom is how much of a page w wide the drawer takes from its right, k
// of the way out.
func pageRoom(w, k float32) float32 {
	if w < pageDrawerFrom {
		return 0
	}
	return k * (pageDrawerWidth(w) + 16 + pageDrawerGap)
}

// pageRoomNow is the room the drawer takes as it moves: none from another
// page than its own, which it leaves over.
func (a *app) pageRoomNow(w float32) float32 {
	if a.more.social.at != a.route {
		return 0
	}
	if a.motion == motionLite {
		// It only fades: the songs make room at once.
		return pageRoom(w, b2f(a.pageCommentsOut()))
	}
	return pageRoom(w, a.more.social.k)
}

// pageWidth is how wide the page is, beside the sidebar and the drawer, as
// it will be once the drawer has come to rest: what shows for a width
// changes as the drawer starts, not somewhere on its way.
func (a *app) pageWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	w -= a.sideWidth(w)
	return w - pageRoom(w, b2f(a.pageCommentsOut()))
}

// stackFits reports whether the covers beside a playlist have room: those
// showing stay while the drawer moves, others come once it made room.
func (a *app) stackFits(c *ui.Context) bool {
	s := &a.more.social
	to := a.pageWidth(c)
	if to < playlistStack {
		return false
	}
	w, _ := c.Size()
	w -= a.sideWidth(w)
	kept := s.stackOf == a.route && s.stackFrame+1 >= a.mk.frame
	if !kept && w-a.pageRoomNow(w) < to-60 {
		return false
	}
	s.stackOf, s.stackFrame = a.route, a.mk.frame
	return true
}

// pageDrawerStep moves the drawer, on main, the box of the page.
func (a *app) pageDrawerStep(main ui.Element) {
	s := &a.more.social
	to := b2f(a.pageCommentsOut())
	switch a.motion {
	case motionOff:
		s.k = to
	case motionLite:
		s.k = main.AnimateTo("page-comments", to, motionFade)
	default:
		s.k = main.AnimateTo("page-comments", to, npDrawerMove)
	}
	if to == 0 && s.k < 0.001 {
		s.k = 0
	}
	// Above the bar of a batch, too.
	s.lift = b2f(a.batch.on) * 60
	if a.motion == motionFull {
		s.lift = main.AnimateTo("page-comments-lift", s.lift, motionPane)
	}
}

// pageDrawer is the drawer of the page's comments, over the page and under
// the player's bar.
func (a *app) pageDrawer(c *ui.Context, foreground float32) {
	s := &a.more.social
	if s.k <= 0.001 || foreground == 0 {
		return
	}
	out := a.pageCommentsOut()
	w, _ := c.Size()
	a.drawComments(c, commentDrawerLook{
		key: "page-comments", k: s.k, opacity: foreground, out: out,
		w: pageDrawerWidth(w - a.sideWidth(w)), top: topBar(c) + 4, bottom: playerBarHeight + 12 + s.lift,
		still: a.motion == motionLite,
		cs:    &s.cs, count: s.cs.total, roll: &s.head, close: func() { s.out = false },
		about: a.drawerAbout(),
	})
	if out && !a.nowPlaying && !a.menu.open && !a.batch.on {
		c.OnShortcut(0, ui.KeyEscape, func() { s.out = false })
	}
}

// socialPill is a button of a page's header with how many did what it does:
// the label where none did, or NetEase has not said. what is said of the
// number as the pointer rests on it, as 人收藏.
func (a *app) socialPill(c *ui.Context, key string, icon *ui.SVG, label string, n int, what string, fg ui.Color, on bool, fit headFit) ui.Element {
	p, s := a.pal, &a.more.social
	bg := p.hover.Over(p.bg)
	if on {
		bg = p.press.Over(p.bg)
	}
	if s.rolls == nil || s.rollsOf != a.route {
		s.rolls, s.rollsOf = map[string]*rollState{}, a.route
	}
	st := s.rolls[key]
	if st == nil {
		st = &rollState{n: n}
		s.rolls[key] = st
	}
	b := pillBase(c.Key(key), bg, fg).Label(label)
	b.PaddingX(fit.pad)
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15)
		text := label
		if n > 0 {
			text = count(n)
		}
		if a.motion != motionFull {
			ui.Text(c, text).FontSize(14).FontWeight(600).FontFeatures("tnum").SingleLine()
			return
		}
		rollText(c, st, n, text, fg, 14)
	})
	if n > 0 {
		b.Tooltip(grouped(n) + " " + what)
	} else {
		b.Tooltip(label)
	}
	return b
}

// grouped writes n with its thousands apart, as 15,381.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// commentPill brings out the comments of the page, n of them.
func (a *app) commentPill(c *ui.Context, n int, fit headFit) {
	if a.socialPill(c, "comments", iconComment, "评论", a.pageCommentCount(n), "条评论", a.pal.text, a.ownCommentsOut(), fit).Clicked() {
		a.togglePageComments()
	}
}

// sharePill offers the link of a page, of kind, named name, shared n times.
func (a *app) sharePill(c *ui.Context, kind, name, url string, n int, fit headFit) {
	b := a.socialPill(c, "share", iconShare, "分享", n, "次分享", a.pal.text, false, fit)
	if b.Clicked() {
		a.menuBelow(b, false, [][]menuAction{a.linkActions(kind, name, url)}, nil)
	}
}

// savePill saves what the page shows or unsaves it, saved by n listeners.
func (a *app) savePill(c *ui.Context, saved bool, n int, fit headFit) ui.Element {
	label, icon, color, what := "收藏", iconHeart, a.pal.text, "人收藏"
	if saved {
		label, icon, color, what = "已收藏", iconHeartFill, a.pal.accent, "人收藏，你已收藏"
	}
	return a.socialPill(c, "save", icon, label, n, what, color, false, fit)
}

// linkActions are what there is to do with the link of a kind of page, as
// 歌单, named name.
func (a *app) linkActions(kind, name, url string) []menuAction {
	return []menuAction{
		{label: "复制" + kind + "链接", icon: iconCopy, do: func() { copyText(url) }},
		{label: "复制" + kind + "名和链接", icon: iconCopy, do: func() { copyText(name + "\n" + url) }},
		{label: "在浏览器中打开", icon: iconLink, do: func() {
			if err := mygo.Shell.OpenExternal(url); err != nil {
				a.toast = "无法打开浏览器"
			}
		}},
	}
}

// savedBy says how many saved a playlist of the listener's own, who cannot
// save it themselves and so has no button that says it.
func savedBy(n int) string { return fmt.Sprintf("%s 人收藏", count(n)) }

// loadAlbumCounts asks how many saved album id and the like, anew each
// time its page shows.
func (a *app) loadAlbumCounts(id int64) {
	d := a.albums[id]
	if d == nil || d.counting {
		return
	}
	d.counting = true
	rev := d.countsRev
	go func() {
		n, err := albumCounts(id)
		a.post(func() { d.countsCame(n, rev, err) })
	}()
}

// countsCame takes n, the numbers asked for at rev: not those from before
// the listener saved the album, or unsaved it.
func (d *albumData) countsCame(n netease.Counts, rev int, err error) {
	d.counting = false
	if err == nil && rev == d.countsRev {
		d.counts = n
	}
}

// savedCounted counts the listener in among those who saved the album, or
// out.
func (d *albumData) savedCounted(saved bool) {
	d.countsRev++
	if d.counts.Saved == 0 && !saved {
		return
	}
	if saved {
		d.counts.Saved++
	} else {
		d.counts.Saved--
	}
}

// refreshPodcastCounts asks for the numbers of a podcast already loaded
// anew, as its page shows again.
func (a *app) refreshPodcastCounts(d *podcastData, id int64) {
	if d.counting || time.Since(d.countedAt) < personalRefreshGap {
		return
	}
	d.counting = true
	go func() {
		pod, err := podcastDetail(id)
		a.post(func() {
			d.counting, d.countedAt = false, time.Now()
			if err != nil || d.podcast == nil || d.subscribing || pod.Subed != d.podcast.Subed {
				return
			}
			d.podcast.SubCount, d.podcast.CommentCount, d.podcast.ShareCount = pod.SubCount, pod.CommentCount, pod.ShareCount
		})
	}()
}

// drawerAbout is the song the drawer's comments are of, under its title,
// or "" for the page's own.
func (a *app) drawerAbout() string {
	s := &a.more.social
	if !s.songOn {
		return ""
	}
	if artists := s.song.ArtistNames(); artists != "" {
		return s.song.Name + " · " + artists
	}
	return s.song.Name
}
