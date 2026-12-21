package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// songActions lists what can be done with tr, in groups: playing it next
// (or, playing, once more), copying its title, its title with its artists,
// or the link to its page, opening its artists' or album's, and, signed in,
// adding it to a playlist or taking it out of pid, the playlist it is
// listed in, if set.
func (a *app) songActions(tr *netease.Track, pid int64) [][]menuAction {
	return a.songActionsNext(tr, pid, true)
}

// songActionsNext is songActions with 下一首播放 or without it: the player
// bar's menu has it under 音质 instead.
func (a *app) songActionsNext(tr *netease.Track, pid int64, withNext bool) [][]menuAction {
	// A file put in the folder by hand is no NetEase song: only its file
	// can be acted on. A downloaded song is still one, with its file too.
	if tr.LocalPath != "" && tr.ID <= 0 {
		groups := a.downloadedSongActions(tr)
		if next := a.nextActions(*tr); withNext && len(next) > 0 {
			groups = append([][]menuAction{next}, groups...)
		}
		return a.withCoverAction(groups, tr)
	}
	// The list can move under the menu; the song it names cannot.
	song := *tr
	var next []menuAction
	if withNext {
		next = a.nextActions(song)
	}
	if tr.ProgramID != 0 {
		groups := a.programActions(tr)
		if first := a.withComments(next, song); len(first) > 0 {
			groups = append([][]menuAction{first}, groups...)
		}
		return a.withCoverAction(groups, tr)
	}
	a.loadDownloads(false)
	save := menuAction{label: "下载到机械硬盘", icon: iconDownload, do: func() { a.startDownload(song) }}
	if tr.LocalPath != "" && a.inDownloads(tr.LocalPath) || tr.LocalPath == "" && a.downloaded(tr.ID) {
		save = a.nasDeleteAction(song)
	} else if tr.LocalPath != "" {
		// A file of the listener's own music, which NetEase knows.
		save = menuAction{label: "下载到机械硬盘", icon: iconDownload, do: func() {
			song.LocalPath = ""
			a.startDownload(song)
		}}
	}
	groups := [][]menuAction{
		append([]menuAction{a.togetherAction(song)}, next...),
		{
			{label: "复制歌名", icon: iconCopy, do: func() { copyText(tr.Name) }},
			{label: "复制歌名和歌手", icon: iconCopy, do: func() { copyText(tr.Name + " - " + tr.ArtistNames()) }},
			{label: "复制链接", icon: iconLink, do: func() { copyText(tr.URL()) }},
		},
	}
	// 查看评论 beside the first (#245).
	groups[0] = a.withComments(groups[0], song)
	if tr.LocalPath != "" {
		groups = append(groups, []menuAction{
			{label: "复制文件路径", icon: iconCopy, do: func() { copyText(strings.TrimPrefix(song.LocalPath, "nas-file:")) }},
		})
	}
	files := []menuAction{save, {label: "下载歌词", icon: iconLyrics, do: func() { a.openLyricDownload(song) }}}
	files = append(files, a.ownLyricsActions(song)...)
	if tr.Album.PicURL != "" {
		files = append(files, a.coverAction(tr))
	}
	groups = append(groups, files)
	// Its artists' and album's pages, those NetEase has.
	var pages []menuAction
	for _, ar := range tr.Artists {
		if ar.ID != 0 {
			pages = append(pages, menuAction{label: "查看歌手：" + ar.Name, title: ar.Name, note: "歌手", icon: iconUser,
				do: func() { a.openArtist(ar.ID) }})
		}
	}
	if tr.Album.ID != 0 {
		pages = append(pages, menuAction{label: "查看专辑：" + tr.Album.Name, title: tr.Album.Name, note: "专辑", icon: iconAlbum,
			do: func() { a.openPage(route{page: pageAlbum, id: tr.Album.ID}) }})
	}
	if len(pages) > 0 {
		groups = append(groups, pages)
	}
	if lists := a.playlistActions(tr, pid); len(lists) > 0 {
		groups = append(groups, lists)
	}
	if label, do := a.dislikeKind(tr); do != nil {
		groups = append(groups, []menuAction{{label: label, icon: iconTrash, do: do}})
	}
	// On the drive's page, a song of the drive can leave it (#75).
	if a.route.page == pageCloud {
		if id, _ := a.cloud.drive.File(song); id != 0 {
			groups = append(groups, []menuAction{{label: "从云盘删除", icon: iconTrash, danger: true, do: func() {
				a.confirmCloudDelete([]netease.Track{song})
			}}})
		}
	}
	return groups
}

// nextActions is 下一首播放 for song, under 一起听 (the user, 2026-12-03),
// or, for the song playing, 再听一遍: it plays once more as it ends, and a
// second press takes that back. In a room, where both hear the same, it
// does not play again for one of them.
func (a *app) nextActions(song netease.Track) []menuAction {
	cur := a.pl.Current()
	if cur == nil || cur.ID != song.ID || cur.LocalPath != song.LocalPath || cur.ProgramID != song.ProgramID {
		return []menuAction{{label: "下一首播放", icon: iconNext, do: func() { a.playNext([]netease.Track{song}) }}}
	}
	if a.together.in {
		return nil
	}
	on := a.pl.Again()
	return []menuAction{{label: "再听一遍", icon: iconRepeat1, checked: on, do: func() {
		a.pl.SetAgain(!on)
		a.toast = "这首播完再听一遍"
		if on {
			a.toast = "播完不再重听"
		}
		a.redraw()
	}}}
}

// togetherAction is 一起听 in the menu of song: it opens the panel, to
// listen to song with a friend, or, in a room, to see it.
func (a *app) togetherAction(song netease.Track) menuAction {
	act := menuAction{label: "一起听…", icon: iconTogether, do: func() { a.openTogether(&song) }}
	if t := &a.together; t.in {
		act.label, act.note = "一起听", "等对方加入"
		if t.room.Connected {
			act.note = a.togetherPartnerName()
		}
	}
	return act
}

// withCoverAction adds saving the cover, in a group of its own, to the
// menus that have no download row to put it beside.
func (a *app) withCoverAction(groups [][]menuAction, tr *netease.Track) [][]menuAction {
	if tr.Album.PicURL == "" {
		return groups
	}
	return append(groups, []menuAction{a.coverAction(tr)})
}

// playNext puts tracks right after the song playing, and says so.
func (a *app) playNext(tracks []netease.Track) {
	n := a.pl.PlayNext(tracks)
	switch {
	case n == 0:
		a.toast = "已经是下一首了"
	case n == 1:
		a.toast = "下一首播放：" + tracks[0].Name
	default:
		a.toast = fmt.Sprintf("已安排 %d 首在下一首播放", n)
	}
	a.redraw()
}

// programActions lists what can be done with an episode: copying its title
// or the link to its page, or opening its podcast's.
func (a *app) programActions(tr *netease.Track) [][]menuAction {
	return [][]menuAction{
		{
			{label: "复制节目名", icon: iconCopy, do: func() { copyText(tr.Name) }},
			{label: "复制链接", icon: iconLink, do: func() { copyText(tr.URL()) }},
		},
		{{label: "查看播客", icon: iconPodcast, do: func() { a.openPage(route{page: pagePodcast, id: tr.PodcastID}) }}},
	}
}

// songHead heads the menu of tr with what it is about.
func (a *app) songHead(tr *netease.Track) func(c *ui.Context, ink paneInk) {
	return func(c *ui.Context, ink paneInk) {
		ui.Row(c).Height(58).Padding(0, 8, 0, 8).Gap(11).AlignItems(ui.Center).Children(func() {
			a.cover(c, tr.Album.PicURL, 96, 40, 8).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).SingleLine()
				ui.Text(c, tr.ArtistNames()).FontSize(12).TextColor(ink.muted).SingleLine()
			})
		})
	}
}

// songMenu is three dots that open the menu of tr, over Now Playing. Its
// menu takes the theme, as the player bar's does: a dark glass in a light
// theme stood out (the user, 1.3.7-test.6).
func (a *app) songMenu(c *ui.Context, tr *netease.Track, size float32, color ui.Color) ui.Element {
	return a.songMenuLabeled(c, tr, false, size, color, "更多")
}

// songMenuLabeled is songMenu with the name its button is known by: the
// player bar calls it details. onDark makes its menu dark whatever the
// theme; both take the theme now.
func (a *app) songMenuLabeled(c *ui.Context, tr *netease.Track, onDark bool, size float32, color ui.Color, label string, extra ...[]menuAction) ui.Element {
	b := iconButton(c, iconMore, size, color, label)
	if b.Clicked() {
		// The details of what plays, which the sound effects shape too.
		fx := menuAction{label: "音效", icon: iconWave, note: a.effectsNote(), do: a.openEffects}
		// 下一首播放, or 再听一遍, under 音质 (the user, 2026-12-03).
		first := append([]menuAction{fx, a.qualityAction(tr)}, a.nextActions(*tr)...)
		groups := append([][]menuAction{first}, extra...)
		a.menuBelow(b, onDark, append(groups, a.songActionsNext(tr, 0, false)...), a.songHead(tr))
	}
	return b
}

// compactPlayerActions keeps the tools omitted from a narrow bar in its
// existing menu, including the playback mode and floating windows.
func (a *app) compactPlayerActions(tr *netease.Track) []menuAction {
	var modes []menuAction
	for _, mode := range []player.PlayMode{player.ModeOrder, player.ModeLoop, player.ModeOne, player.ModeShuffle} {
		modes = append(modes, menuAction{label: mode.Name(), icon: modeIcon(mode), checked: a.pl.Mode() == mode, do: func() {
			a.pl.SetMode(mode)
			a.say("mode", mode.Name())
		}})
	}
	actions := []menuAction{
		{label: "播放模式", icon: modeIcon(a.pl.Mode()), note: a.pl.Mode().Name(), sub: [][]menuAction{modes}},
	}
	// Signed in, the song actions already have the playlist submenu.
	if a.profile == nil && tr.ProgramID == 0 && tr.ID > 0 {
		actions = append(actions, menuAction{label: "添加到歌单", icon: iconListPlus, do: func() {
			a.toast = "登录后才能添加到歌单"
			a.openLogin()
		}})
	}
	return actions
}

// songContext opens the menu of tr, listed in pid if set, on a right click
// on el, what shows it.
func (a *app) songContext(el ui.Element, tr *netease.Track, pid int64) {
	a.contextMenu(el, false, func() [][]menuAction { return a.songActions(tr, pid) }, a.songHead(tr))
}

// qualityAction is 音质 in the menu of tr, what plays: its levels, the one
// chosen checked, each taking at once (#60). A song of the listener's cloud
// drive streams as uploaded whatever their membership, so nothing of it is
// locked or tagged (#253).
func (a *app) qualityAction(tr *netease.Track) menuAction {
	cloud := tr != nil && tr.Privilege != nil && tr.Privilege.Cs
	var levels []menuAction
	note := ""
	for _, q := range qualityLevels {
		on := q.level == a.settings.Quality
		if on {
			note = qualityShort(q.label)
		}
		tag, locked := levelNeeds(q.level), a.levelLocked(q.level)
		if cloud {
			tag, locked = "", ""
		}
		levels = append(levels, menuAction{label: q.label, checked: on, tag: tag, locked: locked, do: func() { a.setQuality(q.level) }})
	}
	return menuAction{label: "音质", icon: iconHeadset, note: note, sub: [][]menuAction{levels}}
}

// qualityShort is a level's label without what is in brackets: 极高 for
// 极高（320k）.
func qualityShort(label string) string {
	if i := strings.Index(label, "（"); i > 0 {
		return label[:i]
	}
	return label
}

// setQuality streams at level from now on, what plays too, again from
// where it is.
func (a *app) setQuality(level string) {
	if level == a.settings.Quality {
		return
	}
	a.settings.Quality = level
	a.changed()
	a.pl.Requality()
	for _, q := range qualityLevels {
		if q.level == level {
			a.toast = "已切换为" + qualityShort(q.label) + "音质"
		}
	}
}
