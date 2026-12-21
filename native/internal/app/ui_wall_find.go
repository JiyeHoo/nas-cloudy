package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The wall is searched from a field beside Now Playing's tabs, which grows
// out of its icon. What matches glows a little, each cover in its own color,
// and the rest dim where they are: the wall keeps its layout and the queue
// its songs. The wall goes to the first that matches, the arrows to the
// others, and Enter plays the one it is at (#214).

// wallFind is the search of the wall.
type wallFind struct {
	open  bool
	used  bool // opened since the wall showed: the covers have their glow
	query string
	box   ui.Handle
	focus bool // the field is to take the focus as it is built
	at    int  // which of found the wall is at
	shown int  // the song the wall last went to, or -1
	// found are the songs of the queue that match, worked out again as what
	// they were found from changes.
	found []int
	hit   map[int]bool
	asked string
	first *netease.Track
	n     int
}

const (
	wallFindWidth = 248
	wallDim       = 0.24 // how much of a cover that doesn't match shows
)

// finding reports whether covers are told apart by a search.
func (f *wallFind) finding() bool { return f.open && strings.TrimSpace(f.query) != "" }

// search works out which songs of queue match. A song the wall is at stays
// so as the query changes, while it matches.
func (f *wallFind) search(queue []netease.Track) {
	q := strings.ToLower(strings.TrimSpace(f.query))
	var first *netease.Track
	if len(queue) > 0 {
		first = &queue[0]
	}
	if q == f.asked && first == f.first && len(queue) == f.n {
		return
	}
	was := f.current()
	f.asked, f.first, f.n = q, first, len(queue)
	f.found, f.hit, f.at = nil, map[int]bool{}, 0
	if q == "" {
		return
	}
	for i := range queue {
		if strings.Contains(trackWords(&queue[i]), q) {
			if i == was {
				f.at = len(f.found)
			}
			f.found = append(f.found, i)
			f.hit[i] = true
		}
	}
}

// current is the song of the queue the wall is at, or -1.
func (f *wallFind) current() int {
	if f.at >= len(f.found) {
		return -1
	}
	return f.found[f.at]
}

// step goes to the next song that matches, or the one before, around.
func (f *wallFind) step(by int) {
	if n := len(f.found); n > 0 {
		f.at = (f.at + by + n) % n
	}
}

// openWallFind opens the search of the wall, or goes back to its field.
func (a *app) openWallFind() {
	f := &a.wallState.find
	if !f.open {
		*f = wallFind{box: f.box}
	}
	f.open, f.used, f.focus, f.shown = true, true, true, -1
	a.redraw()
}

// closeWallFind ends the search: the covers show as ever, where they are.
// What was searched for fades with the field as it goes.
func (a *app) closeWallFind() {
	f := &a.wallState.find
	f.open, f.focus, f.shown = false, false, -1
	a.redraw()
}

// playWallFound plays the song the wall is at, which ends the search.
func (a *app) playWallFound() {
	f := &a.wallState.find
	queue := a.pl.Queue()
	i := f.current()
	if i < 0 || i >= len(queue) {
		return
	}
	id := queue[i].ID
	play := func() {
		if q := a.pl.Queue(); i < len(q) && q[i].ID == id {
			a.closeWallFind()
			a.pl.Jump(i)
		}
	}
	if !queue[i].Playable() {
		a.playGrey(queue, i, play)
		return
	}
	play()
}

// wallFindField is the search of the wall, beside the tabs: an icon, out of
// which its field grows to the right.
func (a *app) wallFindField(c *ui.Context) {
	f := &a.wallState.find
	f.search(a.pl.Queue())
	field := ui.Row(c.Key("wall-find")).Height(npTabsHeight).Radius(999).AlignItems(ui.Center).Clip().Shrink(0)
	k := b2f(f.open)
	if a.motion != motionOff {
		k = clamp01(field.AnimateTo("open", k, motionPane))
	}
	field.Width(lerp(npTabsHeight, wallFindWidth, k))
	bg, fg := ui.Transparent, white.Alpha(0.55)
	switch {
	case f.open:
		bg, fg = white.Alpha(0.14), white.Alpha(0.8)
	case field.Hovered():
		bg, fg = white.Alpha(0.06), white.Alpha(0.8)
	}
	field.Background(field.AnimateColor("bg", bg, motionHover))
	field.Children(func() {
		// What the field shows keeps its place as the field grows over it.
		ui.Row(c).Width(wallFindWidth).Shrink(0).Height(npTabsHeight).Padding(0, 6, 0, 0).AlignItems(ui.Center).Children(func() {
			icon := ui.ButtonBase(c.Key("wall-find-icon")).Size(npTabsHeight, npTabsHeight).Shrink(0).Center().
				FocusRing(false).Label("搜索队列").Tooltip("搜索队列 (Ctrl+F)")
			icon.Children(func() { ui.Icon(c, iconSearch).Size(14, 14).TextColor(fg) })
			if icon.Clicked() {
				a.openWallFind()
			}
			if !f.open && k < 0.01 {
				return
			}
			rest := ui.Row(c.Key("rest")).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Opacity(easeRange(k, 0.3, 1))
			if !f.open {
				rest.PassThrough()
			}
			rest.OnShortcut(0, ui.KeyDown, func() { f.step(1) })
			rest.OnShortcut(0, ui.KeyUp, func() { f.step(-1) })
			rest.Children(func() {
				input := ui.Row(c.Key("input")).Grow(1).MinWidth(0).AlignItems(ui.Center)
				var in ui.Element
				input.Children(func() {
					if !f.open {
						// Going, it has no field, which would keep the keyboard.
						ui.Text(c, f.query).FontSize(13).SingleLine()
						return
					}
					in = ui.TextInputBase(c.Key("wall-query"), &f.query).Bind(&f.box).Grow(1).MinWidth(0).
						FontSize(13).TextColor(white).Label("搜索这里的歌")
					if f.query == "" && !in.Composing() {
						// Not a placeholder of its own, which takes the
						// theme's ink, dark over a dark view in a light theme.
						ui.Text(c, "搜索歌名、歌手、专辑").Absolute().Left(0).PassThrough().FontSize(13).TextColor(white.Alpha(0.42)).SingleLine()
					}
				})
				if f.focus {
					f.box.Focus(c)
					f.focus = false
				}
				if f.open && in.Submitted() {
					a.playWallFound()
				}
				if strings.TrimSpace(f.query) != "" {
					text := "没有找到"
					if n := len(f.found); n > 0 {
						text = fmt.Sprintf("%d / %d", f.at+1, n)
					}
					ui.Text(c, text).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5)).SingleLine().Shrink(0).
						Tooltip("↑ ↓ 换一首，回车播放")
				}
				if iconButton(c.Key("wall-find-close"), iconX, 11, white.Alpha(0.6), "关闭搜索").Size(20, 20).Shrink(0).Clicked() && f.open {
					a.closeWallFind()
				}
			})
		})
	})
}

// wallGlow is the light behind the cover of tr, in its own color: there
// while the cover matches the search, brighter for the one the wall is at.
// It only fades, in frames that only paint.
func (a *app) wallGlow(c *ui.Context, tr *netease.Track, match, at bool) {
	tint := white
	if art := a.art.peek(netease.Sized(tr.Album.PicURL, 240)); art != nil && !art.failed {
		tint = art.tint.Mix(white, 0.45)
	}
	glow := func(key string, blur, spread, alpha float32, on bool) {
		fade := float32(1)
		if on {
			fade = 0
		}
		ui.Box(c.Key(key)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(14).PassThrough().
			Shadow(0, 0, blur, spread, tint.Alpha(alpha)).AnimatePose(ui.Pose{Fade: fade}, a.wallFade())
	}
	glow("glow", 18, 0, 0.5, match)
	glow("glow-at", 34, 3, 0.65, at)
}

// wallFade is how covers dim, and light up.
func (a *app) wallFade() ui.Animation {
	if a.motion == motionOff {
		return ui.Animation{}
	}
	return ui.Animation{Duration: 280 * time.Millisecond, Ease: motionEase}
}
