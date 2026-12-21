package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Touch layouts keep the selected pane in the middle and transport within reach.
// The cover, title, play button and scrubber keep their normal shared transitions.
func (a *app) narrowNowPlaying(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h float32) {
	pl := a.pl
	pad := min(float32(22), w*.045)
	ui.Row(c.Key("np-header")).Height(46).Shrink(0).PaddingX(6).AlignItems(ui.Center).Children(func() {
		if iconButton(c.Key("close"), iconDown, 21, white, "关闭正在播放").Size(44, 44).Clicked() {
			a.nowPlaying = false
		}
		ui.Spacer(c)
		tabs := a.npTabs()
		b := ui.ButtonBase(c.Key("pane-picker")).Height(38).Gap(5).PaddingX(14).Radius(19).Background(white.Alpha(.12)).AlignItems(ui.Center).Label("切换播放页面")
		b.Children(func() {
			for _, tab := range tabs {
				if tab.pane == a.npPane {
					ui.Text(c, tab.label).FontSize(14).FontWeight(600)
					break
				}
			}
			ui.Icon(c, iconDown).Size(13, 13)
		})
		if b.Clicked() {
			var items []menuAction
			for _, tab := range tabs {
				items = append(items, menuAction{label: tab.label, checked: tab.pane == a.npPane, do: func() { a.choosePane(tab.pane) }})
			}
			a.menuBelow(b, true, [][]menuAction{items}, nil)
		}
		ui.Spacer(c)
		a.songMenu(c.Key("more"), tr, 20, white).Size(44, 44)
	})
	cover := min(float32(86), max(float32(48), h*.088))
	ui.Row(c.Key("np-song")).Padding(4, pad, 8, pad).Gap(10).Shrink(0).AlignItems(ui.Center).Children(func() {
		a.npCover(c, tr, art, cover)
		ui.Column(c.Key("np-info")).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			_, title := a.marqueeLine(c, "np-title", tr.Name, 18, 700, -.3)
			a.npSpot.title = title.LayoutBounds()
			if a.npTitleFlying() {
				title.Opacity(0)
			}
			a.artistLinks(c, tr, white.Alpha(.68), white, true).FontSize(13).SingleLine()
		})
		a.likeCountButton(c.Key("like"), tr, 18, white.Alpha(.8))
		a.commentCountButton(c.Key("comment-count"), tr, 18, white.Alpha(.8))
	})
	pane := ui.Column(c.Key("pane")).Grow(1).Basis(0).MinHeight(0).MinWidth(0).Margin(0, pad).Clip()
	r := pane.LayoutBounds()
	a.more.npPaneW = w - 2*pad
	pane.Children(func() {
		switch a.npPane {
		case paneStage:
			a.stage(c, tr, accent)
			ui.Box(c).Absolute().Right(0).Top(0).Children(func() { a.stageStyleButton(c) })
		case paneProgram:
			a.programPane(c, tr)
		case paneCaptions:
			a.captionsPane(c, tr, max(1, r.H))
		case paneWiki:
			a.wikiPane(c, tr)
		case paneWall:
			if r.W > 0 && r.H > 0 {
				a.wall(c, 0, r.W, r.H, 0, 0, 0)
			} else {
				c.AnimationFrame()
			}
		case paneAnalysis:
			a.narrowAnalysis(c)
		case paneQueue:
			a.queuePane(c)
		default:
			a.lyricsPane(c, tr, max(1, r.H))
		}
	})
	ui.Column(c.Key("np-controls")).Shrink(0).Padding(4, pad, 6, pad).Gap(2).Children(func() {
		s := a.scrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(.18), white.Alpha(.9), 14, accent.Mix(white, .35))
		a.npSpot.scrub = s.LayoutBounds()
		a.flown(s)
		ui.Row(c).AlignItems(ui.Center).Height(16).Children(func() {
			ui.Text(c, clock(pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(.68))
			ui.Spacer(c)
			if tr.ProgramID != 0 {
				a.speedButton(c)
			} else {
				a.qualityBadge(c)
			}
			ui.Spacer(c)
			ui.Text(c, clock(pl.Duration())).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(.68))
		})
		ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			tint := white.Alpha(.6)
			if a.settings.LyricTrans {
				tint = accent
			}
			if iconButton(c.Key("translate"), iconTranslate, 18, tint, "歌词翻译").Size(40, 40).Clicked() {
				a.toggleLyricTrans()
			}
			a.playFlies = a.flown
			a.transport(c, white, white.Alpha(.6), accent, 24)
			a.playFlies = nil
			a.npSpot.play = a.playSpot
			a.volumeButton(c, white.Alpha(.78), 18)
		})
	})
}

func (a *app) narrowAnalysis(c *ui.Context) {
	ui.Scroll(c.Key("analysis")).Grow(1).MinHeight(0).Gap(10).Padding(8).Children(func() {
		ui.Box(c.Key("spectrum")).Height(74).Draw(func(p *ui.Painter, r ui.Rect) {
			a.an.step(p.Now(), a.pl)
			anMiniSpectrum(p, r, &a.an, 1)
			if a.an.moving(a.pl.Playing()) {
				p.After(time.Second / 25)
			}
		})
		values := a.anReadings()
		for i, metric := range anReads {
			ui.Row(c.Key(i)).Height(32).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, metric.name).Grow(1).MinWidth(0).FontSize(14).TextColor(white.Alpha(.72))
				ui.Text(c, values[i]).FontSize(15).FontWeight(600).FontFeatures("tnum")
			})
		}
	})
}
