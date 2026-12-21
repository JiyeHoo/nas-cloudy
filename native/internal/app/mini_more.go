package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The mini window's panel: a window of its own beside it, as the desktop
// lyrics' more panel is, opened by the gear at its top right (or a right
// click on it). It holds what the mini window is (kept on the desktop,
// its record turning) and the queue, to play another song of it (#204,
// #205): the mini window itself has no room for them.

const (
	miniMoreW, miniMoreH = 300, 452
	miniMoreGap          = 10 // between it and the mini window
)

// miniMore is the panel's own state.
type miniMore struct {
	win    *mygo.Window
	shut   time.Time // when it last closed
	frames int
	list   ui.ListState
	at     int // the queue's row brought into view, -1 as it opens
}

// toggleMiniMore opens the panel, or closes it.
func (a *app) toggleMiniMore() {
	m := &a.more.miniMore
	if m.win != nil {
		a.closeMiniMore()
		return
	}
	// The press on the gear closed it, as one outside it: not opened
	// again by the click it ends in.
	if time.Since(m.shut) < 400*time.Millisecond {
		return
	}
	a.openMiniMore()
}

// openMiniMore opens the panel beside the mini window: a flyout of the
// tray's icon where there is one, which closes as a menu does, on a press
// outside it or Escape.
func (a *app) openMiniMore() {
	if a.miniWin == nil {
		return
	}
	w, h := miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge
	var win *mygo.Window
	if a.tray != nil {
		win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Focusable: true, Width: w, Height: h, Content: ui.View(a.miniMoreView)})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: mygo.App.Name() + " 迷你窗口设置", Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableShadow: true, DisableResize: true, AlwaysOnTop: true, SkipTaskbar: true,
			Width: w, Height: h, Content: ui.View(a.miniMoreView),
		})
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.closeMiniMore()
		}
	})
	m := &a.more.miniMore
	m.win, m.frames, m.at = win, 0, -1
	// A flyout goes back by its anchor as the app's windows move: put
	// back beside the mini window then.
	win.OnMove(func() {
		if m.win == win {
			a.post(a.placeMiniMore)
		}
	})
	win.Show()
	a.placeMiniMore()
	win.SetAlwaysOnTop(true)
}

// placeMiniMore puts the panel beside the mini window: under it, over it,
// to its right or its left, the first where it is on the screen whole.
func (a *app) placeMiniMore() {
	win := a.more.miniMore.win
	if win == nil || a.miniWin == nil {
		return
	}
	b := a.miniWin.Bounds()
	w, h := miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge
	wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}).WorkArea
	x, y := miniMoreSpot(b, wa, w, h)
	if cur := win.Bounds(); cur.X != x || cur.Y != y {
		win.SetPosition(x, y)
	}
}

// miniMoreSpot is where a panel w by h goes beside the mini window b, on a
// screen whose work area is wa: its own edge, for its shadow, overlapping.
func miniMoreSpot(b, wa mygo.Rectangle, w, h int) (int, int) {
	e, gap := deskMoreEdge, miniMoreGap
	// Lined up with the window's right edge, under it or over it; beside
	// it, with its top.
	alignX := b.X + b.Width - w + e
	spots := [][2]int{
		{alignX, b.Y + b.Height + gap - e},
		{alignX, b.Y - gap - h + e},
		{b.X + b.Width + gap - e, b.Y - e},
		{b.X - gap - w + e, b.Y - e},
	}
	clampX := func(x int) int { return max(wa.X, min(x, wa.X+wa.Width-w)) }
	clampY := func(y int) int { return max(wa.Y, min(y, wa.Y+wa.Height-h)) }
	best, bestIn := spots[0], -1
	for _, s := range spots {
		in := max(0, min(s[0]+w, wa.X+wa.Width)-max(s[0], wa.X)) * max(0, min(s[1]+h, wa.Y+wa.Height)-max(s[1], wa.Y))
		if in == w*h {
			return s[0], s[1]
		}
		if in > bestIn {
			best, bestIn = s, in
		}
	}
	return clampX(best[0]), clampY(best[1])
}

// closeMiniMore closes the panel, if open.
func (a *app) closeMiniMore() {
	m := &a.more.miniMore
	if m.win == nil {
		return
	}
	m.shut = time.Now()
	a.dropFloat(&m.win)
	if a.miniWin != nil {
		a.miniWin.Invalidate()
	}
}

// miniMoreSet saves a change from the panel and shows it on the mini window.
func (a *app) miniMoreSet() {
	a.settings.save()
	a.applyMiniLayer()
	if a.miniWin != nil {
		a.miniWin.Invalidate()
	}
}

// miniMoreView is the panel: its head, what the mini window is, and the
// queue under it, which takes the room left.
func (a *app) miniMoreView(c *ui.Context) {
	a.floatTheme(c)
	s, m := &a.settings, &a.more.miniMore
	lamp := a.pal.accent
	// It comes in from a little lower and smaller, once.
	m.frames++
	pose := ui.Pose{}
	if m.frames <= 1 && a.motion != motionOff {
		pose = ui.Pose{Y: 10, Scale: 0.97, Fade: 1}
		if a.motion == motionLite {
			pose = ui.Pose{Fade: 1}
		}
		c.AnimationFrame()
	}
	ui.Box(c.Key("edge")).Fill().Padding(deskMoreEdge).Children(func() {
		card := ui.Column(c.Key("card")).Fill().Radius(26).Background(a.miniSurface().Alpha(0.97)).
			Border(1, white.Alpha(0.12)).Shadow(0, 12, 32, -10, ui.RGBA(0, 0, 0, 0.6)).Clip()
		card.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}})
		card.Children(func() {
			a.miniMoreHead(c)
			ui.Column(c.Key("body")).Grow(1).MinHeight(0).Padding(0, 14, 14, 14).Children(func() {
				a.deskGroup(c, "窗口", func(rule func()) {
					a.miniToggle(c, "desk", "固定在桌面", &s.MiniDesk, false, lamp)
					rule()
					a.miniToggle(c, "spin", "唱片转动", &s.MiniStill, true, lamp)
				})
				a.miniQueue(c, lamp)
			})
		})
	})
}

// miniMoreHead is the panel's head: what it is, and a button that closes it.
func (a *app) miniMoreHead(c *ui.Context) {
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	ui.Row(c.Key("head")).Padding(16, 14, 6, 18).Gap(11).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "迷你窗口").FontSize(15).FontWeight(700).TextColor(white).Grow(1)
		b := ui.ButtonBase(c.Key("close")).Size(28, 28).Radius(14).Center().FocusRing(false).Label("关闭")
		bg, fg := white.Alpha(0.06), white.Alpha(0.7)
		if b.Hovered() {
			bg, fg = white.Alpha(0.14), white
		}
		b.Background(b.AnimateColor("bg", bg, fade)).TextColor(b.AnimateColor("fg", fg, fade)).Children(func() {
			ui.Icon(c, iconX).Size(11, 11)
		})
		if b.Clicked() {
			a.post(a.closeMiniMore)
		}
	})
}

// miniToggle is a row of the panel that turns a setting on or off: on
// shows it on, or, inverted, off.
func (a *app) miniToggle(c *ui.Context, key, label string, on *bool, inverted bool, lamp ui.Color) {
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	b := ui.ButtonBase(c.Key(key)).Height(44).PaddingX(10).Gap(12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = white.Alpha(0.05)
	}
	b.Background(b.AnimateColor("bg", bg, fade)).Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(white.Alpha(0.94)).Grow(1).PassThrough()
		a.deskSwitch(c, *on != inverted, lamp)
	})
	if b.Clicked() {
		*on = !*on
		a.miniMoreSet()
	}
}

// miniMoreRowH is how tall a song of the panel's queue is.
const miniMoreRowH = 48

// miniQueue is the queue, in the order it plays, the song playing lit and
// in view as it opens: a click plays another.
func (a *app) miniQueue(c *ui.Context, lamp ui.Color) {
	pl, m := a.pl, &a.more.miniMore
	order, cur := pl.PlayOrder()
	queue := pl.Queue()
	ui.Column(c.Key("queue")).Grow(1).MinHeight(0).Gap(7).Margin(14, 0, 0, 0).Children(func() {
		head := "待播清单"
		if len(order) > 0 {
			head = fmt.Sprintf("待播清单 · %d 首", len(order))
		}
		ui.Text(c, head).FontSize(11.5).FontWeight(700).TextColor(white.Alpha(0.5)).Margin(0, 4, 0, 4)
		card := ui.Column(c.Key("card")).Grow(1).MinHeight(0).Radius(14).Background(white.Alpha(0.045)).Border(1, white.Alpha(0.07)).Clip()
		card.Children(func() {
			if len(order) == 0 {
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Text(c, "待播清单是空的").FontSize(12.5).TextColor(white.Alpha(0.45))
				})
				return
			}
			if cur >= 0 && cur != m.at {
				if m.at < 0 {
					m.list.ScrollTo(max(cur-1, 0), ui.Start)
				} else {
					m.list.ScrollIntoView(cur)
				}
				m.at = cur
			}
			m.list.Key = func(row int) any { return queue[order[row]].ID }
			ui.List(c.Key("list"), &m.list, len(order), func(r int) {
				i := order[r]
				a.miniQueueRow(c, &queue[i], i, r == cur, lamp)
			}).Grow(1).Padding(4).Gap(2)
		})
	})
}

// miniQueueRow is a song of the panel's queue, the i-th of the queue.
func (a *app) miniQueueRow(c *ui.Context, tr *netease.Track, i int, playing bool, lamp ui.Color) {
	row := ui.ButtonBase(c.Key(tr.ID)).Height(miniMoreRowH).PaddingX(8).Gap(10).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
	bg := white.Alpha(0)
	switch {
	case playing:
		bg = white.Alpha(0.1)
	case row.Hovered():
		bg = white.Alpha(0.05)
	}
	row.Background(row.AnimateColor("bg", bg, motionHover))
	a.pressPose(row, 0.99)
	if !tr.Playable() {
		row.Opacity(0.4)
	}
	row.Children(func() {
		a.cover(c, tr.Album.PicURL, 96, 32, 8).Shrink(0)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).PassThrough().Children(func() {
			name := white.Alpha(0.86)
			if playing {
				name = white
			}
			ui.Text(c, tr.Name).FontSize(13).FontWeight(600).TextColor(name).SingleLine()
			ui.Text(c, tr.ArtistNames()).FontSize(11.5).TextColor(white.Alpha(0.5)).SingleLine()
		})
		if playing {
			a.nowPlayingBars(c)
		}
	})
	if row.Clicked() && !playing {
		if tr.Playable() {
			a.pl.Jump(i)
		} else {
			a.playGrey([]netease.Track{*tr}, 0, func() { a.pl.Jump(i) })
		}
	}
}
