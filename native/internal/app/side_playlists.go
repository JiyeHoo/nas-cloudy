package app

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const sidePlaylistGap = 4

type mineSidebar struct {
	expanded   *bool // nil follows the sidebar setting
	revealMore bool  // keep the footer in view when it moves up on collapse
	drag       int64 // playlist ID, 0 when idle
	released   bool
	// moved is how far the pointer moved the dragged one down since it
	// took hold of it, scroll0 where the sidebar was scrolled then; to is
	// the place it would go to, as of the last frame.
	moved   float32
	scroll0 float32
	to      int
}

// sideRowPlace is where a row of the listener's playlists was laid out
// last, and in which order of them, for it to glide from there as the
// order changes rather than jump (as songs do in a playlist, trackRowShift).
type sideRowPlace struct {
	top   float32
	order uint64
}

// sideRowShift is how far row, laid out at top in the order order, is moved
// off its place: part of a row's step, to make room for one dragged past
// it, gliding there; after the order changed, from where it showed to its
// new place. One in the hand (follow) is where the pointer has it.
func (a *app) sideRowShift(row ui.Element, top, part float32, order uint64, follow bool) float32 {
	place := ui.Local(row, "side-place", func() sideRowPlace { return sideRowPlace{top, order} })
	defer func() { *place = sideRowPlace{top, order} }()
	if follow || a.motion != motionFull {
		row.Jump("side-shift", part)
		return part
	}
	anim := ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.CubicBezier(0.22, 0.8, 0.25, 1)}
	if a.mineSidebar.drag != 0 {
		anim = motionLand
	}
	shift := row.AnimateTo("side-shift", part, anim)
	if place.order != order && place.top != top {
		row.Jump("side-shift", shift+place.top-top)
		shift = row.AnimateTo("side-shift", part, motionLand)
	}
	return shift
}

// sideOrderPrint tells one order of playlists from another.
func sideOrderPrint(lists []netease.Playlist) uint64 {
	h := uint64(14695981039346656037)
	for _, pl := range lists {
		h = (h ^ uint64(pl.ID)) * 1099511628211
	}
	return h
}

// orderedMine keeps the sidebar's local order independent of the main page.
func (a *app) orderedMine(lists []netease.Playlist) []netease.Playlist {
	if a.profile == nil {
		return lists
	}
	if a.settings.SidebarRecent {
		return a.recentMine(lists)
	}
	order := a.settings.SidebarPlaylistOrder[a.profile.UserID]
	if len(order) == 0 {
		return lists
	}
	byID := make(map[int64]netease.Playlist, len(lists))
	out := make([]netease.Playlist, 0, len(lists))
	for _, pl := range lists {
		if pl.SpecialType == 5 {
			out = append(out, pl)
		} else {
			byID[pl.ID] = pl
		}
	}
	for _, id := range order {
		if pl, ok := byID[id]; ok {
			out = append(out, pl)
			delete(byID, id)
		}
	}
	for _, pl := range lists {
		if _, ok := byID[pl.ID]; ok {
			out = append(out, pl)
		}
	}
	return out
}

func (a *app) minePlaylistRows(c *ui.Context, rows ui.Element, lists []netease.Playlist) {
	lists = a.orderedMine(lists)
	expanded := a.settings.SidebarAll
	if a.mineSidebar.expanded != nil {
		expanded = *a.mineSidebar.expanded
	}
	shown := len(lists)
	if !expanded {
		shown = min(shown, sidebarShown)
	}
	first := 0
	for first < shown && lists[first].SpecialType == 5 {
		first++
	}
	// The one dragged lifts off the list and follows the pointer; those it
	// passes make room for it, as songs do in a playlist; let go, it
	// settles into that room (ui_song_drag.go).
	d := &a.mineSidebar
	step := a.side().row + sidePlaylistGap
	from, dy := -1, float32(0)
	d.to = -1
	if d.drag != 0 && a.profile != nil && shown-first > 1 {
		from = slices.IndexFunc(lists[:shown], func(pl netease.Playlist) bool { return pl.ID == d.drag })
	}
	if from >= first {
		dy = a.mineDragAt(from, first, shown, step)
	} else {
		from = -1
	}
	order := sideOrderPrint(lists[:shown])
	for i := range shown {
		sortable := a.profile != nil && shown-first > 1 && lists[i].SpecialType != 5 && !a.settings.SidebarRecent
		if i == from {
			// Its room, where it lifted off.
			ui.Box(c.Key("lifted-room")).Height(a.side().row)
			continue
		}
		part := float32(0)
		switch {
		case from < 0:
		case from < i && i <= d.to:
			part = -step
		case d.to <= i && i < from:
			part = step
		}
		a.minePlaylistRow(c, &lists[i], sortable, float32(i)*step, part, order, false)
	}
	if from >= 0 {
		// Last, to show over those it passes.
		a.minePlaylistRow(c, &lists[from], true, float32(from)*step, dy, order, true)
	}
	if len(lists) > sidebarShown {
		a.minePlaylistFooter(c, len(lists), expanded)
	}
	a.finishMinePlaylistDrag(c, rows, lists, first, shown)
}

// mineDragAt notes where the playlist dragged, listed at from, would go
// among first to shown, rows step apart, as the pointer over rows has it,
// and returns how far it is off its place: as far as the pointer moved
// since it took hold of it, along the list, no further than its ends.
func (a *app) mineDragAt(from, first, shown int, step float32) float32 {
	d := &a.mineSidebar
	// The sidebar scrolling under the pointer moves it along the list too.
	y := float32(from)*step + d.moved + a.navScroll.Y - d.scroll0
	top := min(max(y, float32(first)*step), float32(shown-1)*step)
	d.to = min(max(int(math.Round(float64(top/step))), first), shown-1)
	return top - float32(from)*step
}

// minePlaylistRow is a row of the listener's own playlists in the sidebar,
// laid out at top, moved part off it; lifted, out of the list's flow and
// in the pointer's hand, on a pane over the rows it passes.
func (a *app) minePlaylistRow(c *ui.Context, pl *netease.Playlist, sortable bool, top, part float32, order uint64, lifted bool) {
	row := ui.Box(c.Key(pl.ID)).Height(a.side().row)
	if lifted {
		row.Absolute().Left(0).Right(0).Top(top)
	}
	shift := a.sideRowShift(row, top, part, order, lifted)
	lift := b2f(lifted)
	if a.motion != motionOff {
		lift = clamp01(row.AnimateTo("lift", lift, motionFast))
	}
	// A solid sheet under it, not glass, which is laid over what is in it,
	// painted under its row as positioned elements paint over it: in the
	// hand it hides the rows it passes; it fades only as it settles, where
	// none is under it.
	if lift > 0.01 {
		p := a.pal
		sheet := float32(1)
		if !lifted {
			sheet = lift
		}
		fill, edge := p.hover.Over(p.bg), p.hairline
		row.Draw(func(pt *ui.Painter, r ui.Rect) {
			reach := lift * 4
			k := ui.Rect{X: r.X - reach, Y: r.Y - lift, W: r.W + 2*reach, H: r.H + 2*lift}
			pt.Shadow(k, 10, 0, 8*lift, 22*lift, -8, ui.RGBA(0, 0, 0, 0.3*lift*sheet))
			pt.Fill(k, fill.Alpha(float32(fill.A)/255*sheet), 10)
			pt.Stroke(k, edge.Alpha(float32(edge.A)/255*sheet), 10, 0.5)
		})
	}
	row.Translate(0, shift).Children(func() {
		b := a.playlistButton(c, pl, true, sortable)
		if sortable {
			a.minePlaylistGrip(c, pl, b)
		}
	})
}

func (a *app) minePlaylistFooter(c *ui.Context, total int, expanded bool) {
	width, _ := c.Size()
	sideWidth := a.sideWidth(width)
	all := fmt.Sprintf("查看全部 %d 个", total)
	more := fmt.Sprintf("向下展开 %d 个", total)
	allWords, moreWords := all, more
	if sideWidth < 216 {
		allWords, moreWords = fmt.Sprintf("查看全部%d个", total), fmt.Sprintf("向下展开%d个", total)
	}
	forward, arrow := iconForward, iconDown
	if expanded {
		more, moreWords, arrow = "收起", "收起", iconUp
	}
	if sideWidth < 244 {
		forward, arrow = nil, nil
	}
	actions := ui.Row(c.Key("mine-actions"))
	if a.mineSidebar.revealMore {
		actions.ScrollIntoView()
		a.mineSidebar.revealMore = false
	}
	actions.Children(func() {
		if a.sideMoreButton(c, "more", all, allWords, forward).WidthPercent(50).PaddingX(6).Gap(4).Tooltip(all).Clicked() {
			a.openMine(mineMade)
		}
		toggle := a.sideMoreButton(c, "expand", more, moreWords, arrow).WidthPercent(50).PaddingX(6).Gap(4).
			Role(ui.RoleDisclosure).Expanded(expanded).Tooltip(more)
		if toggle.Clicked() {
			a.mineSidebar.expanded = new(!expanded)
			a.mineSidebar.revealMore = expanded
			a.mineSidebar.drag = 0
		}
		ui.Box(c.Key("divider")).Absolute().LeftPercent(50).Top(8).Bottom(8).Width(1).
			Background(a.pal.hairline).PassThrough()
	})
}

func (a *app) minePlaylistGrip(c *ui.Context, pl *netease.Playlist, button ui.Element) {
	drag := &a.mineSidebar
	grip := ui.Box(c.Key("grip")).Absolute().Right(2).Top(0).Bottom(0).Width(24).
		Label("拖动排序 " + pl.Name).Cursor(ui.CursorGrab)
	dx, dy, pressed := grip.Dragged()
	if pressed && (dx != 0 || dy != 0) {
		if drag.drag != pl.ID {
			drag.moved, drag.scroll0 = 0, a.navScroll.Y
		}
		drag.drag = pl.ID
		drag.moved += dy
	}
	active := drag.drag == pl.ID
	if active {
		_, _, drag.released = grip.DragEnded()
		if !pressed && !drag.released {
			drag.drag = 0
			return
		}
		grip.Cursor(ui.CursorGrabbing)
	}
	if active || button.Hovered() || grip.Hovered() {
		grip.Draw(func(p *ui.Painter, r ui.Rect) {
			for x := range 2 {
				for y := range 3 {
					p.Fill(ui.Rect{X: r.X + r.W/2 - 4 + float32(x)*5, Y: r.Y + r.H/2 - 6 + float32(y)*5, W: 2.5, H: 2.5}, a.pal.muted, 1.25)
				}
			}
		})
	}
}

func (a *app) finishMinePlaylistDrag(c *ui.Context, rows ui.Element, lists []netease.Playlist, first, shown int) {
	drag := &a.mineSidebar
	if drag.drag == 0 {
		return
	}
	from := slices.IndexFunc(lists[:shown], func(pl netease.Playlist) bool { return pl.ID == drag.drag })
	if a.profile == nil || from < first || shown-first < 2 {
		drag.drag, drag.released = 0, false
		return
	}
	x, y, _ := rows.PointerPosition()
	box, view := rows.Bounds(), a.navScroll.Bounds(c)
	step := a.side().row + sidePlaylistGap
	if drag.to < 0 {
		// Taken hold of in this frame: where it would go, at once.
		a.mineDragAt(from, first, shown, step)
	}
	to := drag.to
	pointerY := box.Y + y
	inside := box.X+x >= view.X && box.X+x < view.X+view.W && pointerY >= view.Y && pointerY < view.Y+view.H
	// Being dragged, it is drawn again as the pointer moves.
	c.AnimationFrame()
	if drag.released {
		drag.drag, drag.released = 0, false
		if inside && from != to {
			a.keepMinePlaylistOrder(lists, from, to)
		}
		return
	}
	// Continue scrolling while the pointer stays against an edge, stopping
	// once the start or end of this playlist group can be reached.
	const edge = 32
	if view.H <= 2*edge || box.X+x < view.X || box.X+x >= view.X+view.W {
		return
	}
	yScroll := a.navScroll.Y
	lo := min(yScroll, max(0, yScroll+box.Y-view.Y-edge))
	hi := max(yScroll, min(a.navScroll.MaxY, yScroll+box.Y+float32(shown)*step-view.Y-view.H+edge))
	switch {
	case pointerY < view.Y+edge:
		a.navScroll.Y = max(lo, yScroll-min(16, (view.Y+edge-pointerY)/2))
	case pointerY > view.Y+view.H-edge:
		a.navScroll.Y = min(hi, yScroll+min(16, (pointerY-(view.Y+view.H-edge))/2))
	}
	if a.navScroll.Y != yScroll {
		c.After(16 * time.Millisecond)
	}
}

func (a *app) keepMinePlaylistOrder(lists []netease.Playlist, from, to int) {
	order := make([]int64, len(lists))
	for i, pl := range lists {
		order[i] = pl.ID
	}
	id := order[from]
	order = slices.Insert(slices.Delete(order, from, from+1), to, id)
	if a.settings.SidebarPlaylistOrder == nil {
		a.settings.SidebarPlaylistOrder = make(map[int64][]int64)
	}
	a.settings.SidebarPlaylistOrder[a.profile.UserID] = order
	if a.settings.save() != nil {
		a.say("sidebar-playlist-order", "未能保存侧栏歌单顺序")
	}
}

// recentMine is lists by when each was last played on this computer, the
// latest first (#195): the one the queue plays now, then those left, as
// where each was left says (resume.go); those never played after, in their
// own order. 我喜欢的音乐 stays at the top.
func (a *app) recentMine(lists []netease.Playlist) []netease.Playlist {
	a.loadResume()
	r := &a.resume
	when := func(pl netease.Playlist) int64 {
		if pl.ID == r.from && r.from != 0 {
			return math.MaxInt64
		}
		return r.spots[pl.ID].When
	}
	out := slices.Clone(lists)
	slices.SortStableFunc(out, func(x, y netease.Playlist) int {
		if lx, ly := x.SpecialType == 5, y.SpecialType == 5; lx != ly {
			if lx {
				return -1
			}
			return 1
		}
		return cmp.Compare(when(y), when(x))
	})
	return out
}
