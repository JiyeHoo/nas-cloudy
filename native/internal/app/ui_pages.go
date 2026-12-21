package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

const pagePad = 40

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	inner := a.pageWidth(c) - 2*pagePadding(c)
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) chartColumns(c *ui.Context) int {
	if phoneBrowser(c) {
		return 1
	}
	return min(4, a.columns(c, 260))
}

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if sub != "" {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6)
	})
}

func (a *app) section(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(34, 0, 14, 0)
}

// sectionLarge is a section's title where the page turns on it, as the FM
// page does on heart mode and on roaming a style: set larger than the
// sections that only list things.
func (a *app) sectionLarge(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(24).FontWeight(700).LetterSpacing(-0.4).Margin(38, 0, 16, 0)
}

func (a *app) homePage(c *ui.Context) {
	loading := len(a.featured) == 0 && len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("home")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePadding(c), bottom+48, pagePadding(c)).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		hello := greeting(now)
		if a.profile != nil {
			hello += "，" + a.profile.Nickname
		}
		a.heading(c, hello, fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now)))
		if loading {
			a.homeSkeleton(c, a.pageShimmer(c))
			return
		}
		a.homeDeck(c, now)
		// The sections, in the order the listener chose, those hidden
		// left out (#228).
		for _, id := range a.settings.homeOrder() {
			if !a.settings.homeOn(id) {
				continue
			}
			switch id {
			case "daily":
				if len(a.recPlaylists) > 0 {
					a.recommendedGrid(c)
				}
			case "radar":
				a.radarSection(c)
			case "charts":
				a.section(c, "官方榜单")
				official := a.charts[:min(4, len(a.charts))]
				cols := a.chartColumns(c)
				ui.Grid(c.Key("home-charts")).Columns(cols).Gap(20).Children(func() {
					for i := range official {
						a.chartCard(c.Key(official[i].ID), &official[i])
					}
				})
			case "playlists":
				a.recommendedPlaylists(c)
			}
		}
	})
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage(c *ui.Context) {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("charts")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePadding(c), bottom+48, pagePadding(c)).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.heading(c, "排行榜", "每日更新")
		if loading {
			s := a.pageShimmer(c)
			a.chartCardsSkeleton(c, s)
			a.section(c, "全部榜单")
			a.playlistCardsSkeleton(c, s, a.columns(c, 150)*2, 150, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		cols := a.chartColumns(c)
		ui.Grid(c).Columns(cols).Gap(20).Children(func() {
			for i := range official {
				a.chartCard(c.Key(official[i].ID), &official[i])
			}
		})
		if len(a.charts) > 4 {
			a.section(c, "全部榜单")
			rest := a.charts[4:]
			ui.Grid(c).Columns(a.columns(c, 150)).GapX(20).GapY(28).Children(func() {
				for i := range rest {
					a.playlistCard(c.Key(rest[i].ID), &rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(c *ui.Context, pl *netease.Playlist) {
	if a.coverCard(c, pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(pl.ID, true) }) {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
func (a *app) coverCard(c *ui.Context, name, cover string, playCount float64, sub string, play func()) bool {
	_, clicked := a.coverCardOf(c, name, cover, playCount, sub, play)
	return clicked
}

// coverCardOf is coverCard, with the card itself, for a menu of its own.
func (a *app) coverCardOf(c *ui.Context, name, cover string, playCount float64, sub string, play func()) (ui.Element, bool) {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(name)
	a.cardIn(card, 0)
	hovered := card.Hovered() || a.menuHeld(card)
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(14)
		artAt = art.Bounds()
		a.landBack(c, art, cover)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -5, Scale: 1.015}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(a.pressedLift(card, lift), motionPress)
		art.Children(func() {
			a.coverFill(c, cover, 400, 14)
			if playCount > 0 {
				ui.Row(c).Absolute().Top(8).Right(8).Padding(2, 7).Radius(999).Gap(3).AlignItems(ui.Center).
					Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
					ui.Icon(c, iconHeadset).Size(10, 10)
					ui.Text(c, plays(playCount)).FontSize(10.5).FontWeight(600)
				})
			}
			a.coverPlayButton(c, hovered, play)
		})
		ui.Text(c, name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		if sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
		}
	})
	clicked := card.Clicked()
	if clicked {
		a.flyFrom(c, cover, artAt, 14)
	}
	return card, clicked
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	a.coverFillBox(c, nil, url, px, 0, radius)
}

func (a *app) coverFillBox(c *ui.Context, key any, url string, px, fallbackPx int, radius float32) {
	if key != nil {
		c = c.Key(key)
	}
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	bmp := a.coverBitmap(box, key != nil, url, px, fallbackPx)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
	}
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(c *ui.Context, shown bool, play func()) {
	b := a.coverPlay(c.Key("play"), shown, 38, "播放", false).Absolute().Bottom(10).Right(10)
	if b.Clicked() {
		play()
	}
}

// coverPlayControl reveals the private message play button on keyboard focus.
func (a *app) coverPlayControl(c *ui.Context, shown bool, size float32, label string) ui.Element {
	return a.coverPlay(c, shown, size, label, true)
}

func (a *app) coverPlay(c *ui.Context, shown bool, size float32, label string, revealOnFocus bool) ui.Element {
	scale := size / 38
	b := ui.ButtonBase(c).Size(size, size).Radius(999).Center().
		TextColor(ui.RGB(255, 255, 255)).Label(label).FocusRing(false).
		Shadow(0, 4*scale, 12*scale, 0, ui.RGBA(0, 0, 0, 0.3))
	b.Background(a.pal.accent)
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6 * scale}
	if shown || b.Hovered() || (revealOnFocus && b.FocusVisible()) {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			pose.Scale = 1.08
		}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconPlay).Size(15*scale, 15*scale).Margin(0, 0, 0, 2*scale) })
	return b
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(c *ui.Context, pl *netease.Playlist) {
	p := a.pal
	card := ui.ButtonBase(c).Gap(14).Padding(12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(pl.Name)
	hovered := card.Hovered()
	bg := p.hover
	if hovered {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, motionHover))
	a.cardIn(card, 0.98)
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box(c).Size(84, 84).Radius(8).Shadow(0, 3, 10, -2, p.cardShade)
		artAt = art.Bounds()
		a.landBack(c, art, pl.Cover())
		art.Children(func() { a.coverFill(c, pl.Cover(), 200, 8) })
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, pl.Name).FontSize(14).FontWeight(700).SingleLine()
				ui.Text(c, pl.UpdateFreq).FontSize(11).TextColor(p.faint).SingleLine()
			})
			for i, line := range pl.Preview {
				ui.Row(c).Gap(7).Children(func() {
					ui.Textf(c, "%d", i+1).FontSize(12).FontWeight(700).Width(10).FontFeatures("tnum").TextColor(p.muted)
					ui.RichText(c,
						ui.Span{Text: line.First, Weight: 500},
						ui.Span{Text: "  " + line.Second, Color: p.muted},
					).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
				})
			}
		})
	})
	if card.Clicked() {
		a.flyFrom(c, pl.Cover(), artAt, 8)
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

func (a *app) playlistPage(c *ui.Context) {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(c, a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.toolRows(c, pl.Tracks, true, func(c *ui.Context) { a.playlistHeader(c, pl) })
}

func (a *app) playlistHeader(c *ui.Context, pl *netease.Playlist) {
	p := a.pal
	head := listHeaderLayout(c).Padding(0, 0, 26, 0)
	head.Children(func() {
		a.headCover(c, pl.Cover())
		info := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8)
		a.loadedIn(info, 0)
		info.Children(func() {
			kind := "歌单"
			if pl.UpdateFreq != "" {
				kind = "榜单 · " + pl.UpdateFreq
			}
			ui.Text(c, kind).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, pl.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			var meta []string
			if pl.Creator.Nickname != "" {
				meta = append(meta, pl.Creator.Nickname)
			}
			if pl.PlayCount > 0 {
				meta = append(meta, plays(pl.PlayCount)+" 次播放")
			}
			if !a.savable(pl) && pl.SubscribedCount > 0 {
				meta = append(meta, savedBy(pl.SubscribedCount))
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted)
			a.introLine(c, "歌单简介", pl.Description, 0)
			if a.batchActive(pl.ID) {
				hint := "选择歌曲，完成后在下方选择下载、喜欢、下一首播放或加入队列"
				if pl.SpecialType == 5 {
					hint = "选择歌曲，完成后在下方选择下载、取消喜欢或加入队列"
				}
				if a.batch.order {
					hint = "按住歌曲拖到想要的位置；先点选几首，可以一起拖"
				}
				ui.Text(c, hint).FontSize(12.5).TextColor(p.muted).Margin(10, 0, 0, 0)
			} else {
				// Beside the drawer, or in a narrow window, the buttons
				// that do without their words do.
				tight := playlistTight(a.pageWidth(c))
				buttons, fit := a.headRow(c, a.pageWidth(c), tight)
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					// Left midway, it goes on from there (#145).
					if i, at, ok := a.resumeAt(pl); ok {
						b := pillButton(c.Key("play"), iconPlay, "继续播放", p.accent, p.onAccent).
							Tooltip("从「" + pl.Tracks[i].Name + "」继续")
						if b.Clicked() {
							a.resumeList(pl, i, at)
						}
					} else if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
						a.playList(pl.Tracks, false)
					}
					if a.wordPill(c.Key("shuffle"), iconShuffle, "随机播放", !tight).Clicked() {
						a.playList(pl.Tracks, true)
					}
					if a.savable(pl) && a.savePill(c, a.isSaved(pl), pl.SubscribedCount, fit).Clicked() {
						a.toggleSaved(*pl)
					}
					switch {
					case pl.SpecialType != 5:
					case a.pl.Radio() == heartRadio:
						if a.wordPill(c.Key("heart"), iconX, "退出心动模式", !tight).Clicked() {
							a.exitRadio()
						}
					default:
						label := "心动模式"
						if a.radioStarting == heartRadio {
							label = "正在开启…"
						}
						if a.wordPill(c.Key("heart"), iconHeartFill, label, !tight).Clicked() {
							a.startHeartMode()
						}
					}
					a.commentPill(c, pl.CommentCount, fit)
					if pl.Privacy != privatePlaylist {
						// Nobody else can open a private one's link.
						a.sharePill(c, "歌单", pl.Name, pl.URL(), pl.ShareCount, fit)
					}
					// One ⋯, with what the listener can do to the playlist and
					// what there is to know of it, rather than two side by side.
					// The listener's own playlists have them too: they were
					// left with renaming and deleting alone.
					mine := a.editable(pl.ID)
					details := a.savable(pl) || pl.SpecialType == 5 || mine != nil
					if details {
						label := "歌单详情"
						if mine != nil {
							label = "更多"
						}
						more := iconButton(c.Key("more"), iconMore, 18, p.muted, label)
						if more.Clicked() {
							a.menuBelow(more, false, a.playlistDetailsMenu(pl), a.playlistDetailsHead(pl))
						}
					}
				})
			}
		})
		a.coverStack(c, pl)
	})
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(c *ui.Context, tracks []netease.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	a.trackRowsGrouped(c, tracks, nil, covers, header, footer...)
}

// trackRowsGrouped lists tracks as trackRows does, each of groups, the
// albums of a list sorted by album, under a title of its own.
func (a *app) trackRowsGrouped(c *ui.Context, tracks []netease.Track, groups []albumGroup, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	p := a.pal
	// What each row of the list is, after the header: a song, by where it
	// is in tracks, or the title of an album, as -1 - which.
	items := make([]int, 0, len(tracks)+len(groups))
	a.trackRow = a.trackRow[:0]
	a.groupRow = a.groupRow[:0]
	for g, i := 0, 0; i < len(tracks); i++ {
		if g < len(groups) && groups[g].start == i {
			a.groupRow = append(a.groupRow, len(items)+1)
			items = append(items, -1-g)
			g++
		}
		a.trackRow = append(a.trackRow, len(items)+1)
		items = append(items, i)
	}
	a.shownTracks = tracks
	batch := a.rowsBatchActive()
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	// An album's page has no column of the album its songs are on.
	wide := a.pageWidth(c) > 820 && a.route.page != pageAlbum
	top, bottom := a.insets(c)
	listBottom := bottom
	if batch {
		listBottom += 64
	}
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	rows := len(items) + 1 + len(footer)
	// Sorted by album, the albums may show as a grid of covers in place of
	// the songs, under the same header (ui_album_grid.go).
	grid := a.albumGridShown() && len(groups) > 1
	a.listOpened(c, items, grid)
	// Songs gone since the frame before leave where they were (track_leave.go).
	leaving := a.trackRowsLeaving(c, tracks, items, grid)
	a.tracksLeaving = len(leaving) > 0
	cols, lines := 1, 0
	if grid {
		cols = a.columns(c, 156)
		a.more.gridCols = cols
		lines = (len(groups) + cols - 1) / cols
		rows = 1 + lines + len(footer)
	}
	// Stable song identities let a row carry its animation to a new slot.
	// Keep the viewport offset while neighboring rows close a removed gap.
	likedRows := !grid && a.route.page == pagePlaylist && a.isLikedPlaylist(a.route.id)
	// Songs of their own playlist are dragged to where they should be.
	own := a.orderable(tracks)
	if grid || len(groups) > 0 {
		own = nil
	}
	a.trackList.Reorder, a.trackList.Fixed, a.trackList.Lift = nil, nil, false
	if own != nil {
		a.trackList.Reorder = func([]int, int) { a.dropSongs(own) }
		a.trackList.Lift = true
		a.trackList.Fixed = func(row int) bool { return row == 0 || row > len(items) }
	}
	d := &a.songDrag
	_, h := c.Size()
	a.followSongDrag(own, h-listBottom)
	moveRows := likedRows || own != nil
	var positions []float32
	if moveRows {
		positions = a.movingTrackRows(tracks, items, groups, rows)
		// A song dragged away must not take what shows along.
		a.trackList.KeepOffset = likedRows && !d.on && time.Since(d.settleAt) > time.Second
	} else {
		a.trackList.Key = nil
		a.trackList.KeepOffset = false
		a.trackLayout = trackRowLayout{}
	}
	// The columns of a song's row, the at-th, which its card shows too as it
	// is dragged.
	ordering := own != nil && a.ordering(own.ID)
	// What can be done with a song, in its row as it is looked at (#245).
	phone := phoneBrowser(c)
	actsFit := !batch && !ordering && rowActsFit(a.pageWidth(c))
	cells := func(c *ui.Context, row ui.Element, tr *netease.Track, at int, hovered bool) {
		playing := cur != nil && cur.ID == tr.ID
		selected := batch && a.batch.selected[a.batchKey(*tr)]
		length, faint := clock(tr.Length()), p.faint
		if d.moving() && tr.ID == d.id && len(d.ids) > 1 {
			// How many its card stands for.
			length, faint = fmt.Sprintf("%d 首", len(d.ids)), p.accent
		}
		if !phone || !covers || batch || ordering {
			ui.Box(c).Width(26).Center().Children(func() {
				if ordering && !selected && !hovered {
					ui.Textf(c, "%d", at+1).FontSize(13).FontFeatures("tnum").TextColor(p.faint)
					return
				}
				if batch {
					a.batchCheck(c, selected)
					return
				}
				if playing {
					a.nowPlayingBars(c)
					return
				}
				a.indexOrPlay(c, row, at+1, hovered && tr.Playable(), p.text, p.faint)
			})
		}
		if covers {
			grown := float32(1)
			if hovered {
				grown = 1.08
			}
			a.trackCover(c, tr, 96, 38, 8).AnimatePose(ui.Pose{Scale: grown}, ui.Snappy)
		}
		ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
			name := p.text
			if playing {
				name = p.accent
			}
			spans := []ui.Span{{Text: tr.Name, Weight: 600, Color: name}}
			if len(tr.Alias) > 0 {
				spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Color: p.faint})
			}
			ui.RichText(c, spans...).FontSize(14).SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if tr.Explicit() {
					explicitBadge(c, p.muted, p.bg, 13)
				}
				if !tr.Playable() {
					ui.Text(c, "VIP").FontSize(9).FontWeight(800).TextColor(p.accent).Padding(0, 4).Radius(3).Border(1, p.accent.Alpha(0.6))
				}
				if batch {
					ui.Text(c, tr.ArtistNames()).FontSize(12.5).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
				} else {
					a.artistLinks(c, tr, p.muted, p.text).FontSize(12.5).SingleLine().Shrink(1).MinWidth(0)
				}
				if tr.Reason != "" {
					ui.Text(c, tr.Reason).FontSize(10.5).FontWeight(600).TextColor(p.accent).Padding(1, 6).Radius(999).Background(p.accent.Alpha(0.1)).SingleLine()
				}
			})
		})
		if actsFit {
			a.rowActs(c, row, tr, pid, hovered || a.rowActsHeld(tr))
		}
		if wide {
			// As quiet as the artists under the title, a column of the
			// list rather than a word floating in it; brighter as the row
			// is looked at.
			shade := p.muted.Alpha(0.85)
			if hovered {
				shade = p.text.Alpha(0.85)
			}
			album := ui.RichText(c.Key("album-column")).Grow(2).Basis(0).MinWidth(0).FontSize(12.5).TextColor(shade).SingleLine()
			if a.motion != motionOff {
				// Coming and going as the drawer takes its room.
				album.Transition(ui.ElementTransition{Animation: &motionFade, Colors: true, Enter: &ui.Motion{}, Exit: &ui.Motion{}})
			}
			album.Children(func() {
				if batch || tr.Album.ID == 0 {
					ui.Text(c, tr.Album.Name)
				} else {
					a.link(c.Key("album"), tr.Album.Name, shade, p.text, route{page: pageAlbum, id: tr.Album.ID})
				}
			})
		}
		// A liked song's heart shows; the others' as the pointer is on them.
		// A downloaded song, NetEase's still, has one too (1.3.10); a
		// file NetEase knows nothing of keeps the room, its row in line.
		if phone && !batch && !ordering {
			more := iconButton(c.Key("song-actions"), iconMore, 18, p.muted, "歌曲操作").Size(44, 44)
			if more.Clicked() {
				a.menuBelow(more, false, a.songActions(tr, pid), a.songHead(tr))
			}
		} else if !batch {
			ui.Box(c).Size(32, 32).Center().Children(func() {
				if !heartless(tr) && (a.liked[tr.ID] || hovered) {
					a.likeButton(c.Key("like"), tr, 15, p.muted)
				}
			})
		}
		if !phone {
			ui.Text(c, length).FontSize(12.5).FontFeatures("tnum").TextColor(faint).Width(44).TextAlign(ui.End)
		}
		if ordering {
			songGrip(c, p, hovered || d.moving() && tr.ID == d.id)
		}
	}
	rowAt := func(i int) {
		if i == 0 {
			// An album opening or closing: the head comes in with the rows.
			head := ui.Column(c.Key(listView{album: a.plView.album}))
			a.albumHeadIn(c, head)
			head.Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > len(items) {
			footer[i-len(items)-1](c)
			return
		}
		slot := i - 1
		i = items[slot]
		if i < 0 {
			a.albumTitle(c, groups[-1-i], -1-i == 0)
			return
		}
		tr := &tracks[i]
		playing := cur != nil && cur.ID == tr.ID
		selected := batch && a.batch.selected[a.batchKey(*tr)]
		rowKey := tr.ID
		if batch {
			rowKey = a.batchKey(*tr)
		}
		row := ui.ButtonBase(c.Key(rowKey)).Height(54).PaddingX(12).Gap(14).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
		if phone {
			row.Gap(8).PaddingX(8)
		}
		shift := float32(0)
		if moveRows {
			shift = a.trackRowShift(row, positions[slot], float32(d.part(i)*songRowH))
		}
		if own != nil {
			d.noteRow(row, i)
		}
		if !batch {
			a.songContext(row, tr, pid)
		}
		hovered := row.Hovered() && !d.on
		switch {
		case d.moving():
			row.Cursor(ui.CursorGrabbing)
		case ordering:
			row.Cursor(ui.CursorGrab)
		}
		// Its menu open, the row keeps its hover, as on macOS.
		held := hovered || a.menuHeld(row) || a.rowActsHeld(tr)
		a.trackRowBuilt(tr, held)
		bg := ui.Transparent
		switch {
		case selected:
			bg = p.accent.Alpha(0.14)
		case playing:
			bg = p.accent.Alpha(0.09)
		case held:
			bg = p.hover
			if tint, ok := a.rowTint(tr.Album.PicURL); ok {
				bg = tint.Alpha(0.16)
			}
		}
		row.Background(row.AnimateColor("bg", bg, motionHover))
		if playing && !batch {
			a.rowGlow(row)
		}
		shown := a.rowIn(c, i)
		if shown < 1 {
			shift += 10 * (1 - shown)
		}
		row.Translate(0, shift)
		if !tr.Playable() {
			shown *= 0.42
		}
		if own != nil {
			along := b2f(d.goesAlong(tr.ID))
			if a.motion != motionOff {
				along = row.AnimateTo("along", along, motionHover)
			}
			shown *= 1 - 0.65*along
		}
		if d.on && own != nil && tr.ID == d.id {
			// Its card shows it.
			shown = 0
		}
		if shown < 1 {
			row.Opacity(shown)
		}
		a.pressPose(row, 0.99)
		row.Children(func() { cells(c, row, tr, i+d.part(i), hovered) })
		if row.Clicked() {
			switch {
			case batch:
				a.clickBatch(tracks, i, row.ClickModifiers())
			case tr.Playable() && a.route.page == pageSearch:
				// A song searched for joins what plays, after the one
				// playing, rather than the results replacing the queue.
				a.pl.PlayNow(*tr)
			case tr.Playable():
				a.playPicked(a.queueShown(tracks, i))
			default:
				// Grey, as it came: it may play now, a membership renewed.
				search := a.route.page == pageSearch
				queue, at := a.queueShown(tracks, i)
				a.playGrey(tracks, i, func() {
					if search {
						a.pl.PlayNow(tracks[i])
					} else {
						queue[at] = tracks[i] // as it is now
						a.playPicked(queue, at)
					}
				})
			}
		}
	}
	// Come back to, the list shows where it was left, once its rows are
	// there again (nav_keep.go).
	if r := a.keepRow; r > 0 && r < rows {
		a.trackList.ScrollTo(r, ui.Start)
		a.keepRow = 0
	}
	// The header stays as the rows under it switch between the songs and
	// the grid, those coming sliding in from the side of their button.
	// A song leaving shows as it was, among the rows (list_leave.go).
	for _, l := range leaving {
		g := l.item.(trackGhost)
		l.draw = func(c *ui.Context) {
			bg := ui.Transparent
			if g.held {
				bg = p.hover
			}
			row := ui.Row(c).Height(songRowH).PaddingX(12).Gap(14).Radius(14).AlignItems(ui.Center).Background(bg)
			row.Children(func() { cells(c, row, &g.track, g.at, g.held) })
		}
	}
	if k := a.trackList.Key; k != nil && len(leaving) > 0 {
		a.trackList.Key = func(n int) any { return leaveKeyOf(leaving, n, k) }
	}
	now := c.Now()
	list := ui.List(c.Key(a.route), &a.trackList, rows+len(leaving), func(n int) {
		i, gone := leaveRow(leaving, n)
		if gone != nil {
			a.leaveGhost(c, leaving, gone, 0)
			return
		}
		if i == 0 {
			rowAt(0)
			return
		}
		view := ui.Column(c.Key(listView{grid, a.plView.album}))
		if y := a.leaveShift(leaving, i, 0, now); y > 0 {
			view.Translate(0, y)
		}
		a.slideIn(c, view, grid)
		view.Children(func() {
			if !grid {
				rowAt(i)
				return
			}
			if i == rows-1 {
				defer a.endMark(c)
			}
			if i > lines {
				footer[i-lines-1](c)
				return
			}
			a.albumGridLine(c, i-1, cols, groups, tracks)
		})
	}).Grow(1).Padding(top+pageGap, listPagePadding(c), listBottom+32, listPagePadding(c)).ScrollbarInsets(top, 0, listBottom, 0)
	// Only while it glides (listFloats): kept always, the offset it wrote
	// put the list a pixel off its rows where it was built again, as Now
	// Playing closed over it. A glide starts from where the list shows.
	if a.listScroll.Scrolling() {
		list.TrackScroll(&a.listScroll)
	}
	a.listBox = list.LayoutBounds()
	a.listFloats(c, listBottom, grid)
	a.orderGlides(c, top)
	a.songCard(c, own, top, h-listBottom, func(c *ui.Context, card ui.Element, tr *netease.Track, at int, lift float32) {
		// The row it comes to be, chosen or playing, shows as its pane goes.
		rest := float32(0)
		switch {
		case batch && a.batch.selected[a.batchKey(*tr)]:
			rest = 0.14
		case cur != nil && cur.ID == tr.ID:
			rest = 0.09
		}
		ui.Row(c.Key("cells")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PaddingX(12).Gap(14).AlignItems(ui.Center).
			Radius(14).Background(p.accent.Alpha(rest * (1 - lift))).Children(func() { cells(c, card, tr, at, false) })
	})
}

// listView keys the rows of a list apart as songs or as a grid of albums,
// and as the songs of an album opened.
type listView struct {
	grid  bool
	album string // the album opened (ui_album_open.go), or ""
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
