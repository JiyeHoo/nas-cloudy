package app

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

// batchLikePause spaces the likes of a playlist so that NetEase does not
// take a whole batch for one burst. Tests set it to zero.
var batchLikePause = 100 * time.Millisecond

// playlistDetailsMenu is what a playlist's three dots opens: what to do with
// its songs, then, for the listener's own, how it looks, the ways to share
// it, and last what deletes it.
func (a *app) playlistDetailsMenu(pl *netease.Playlist) [][]menuAction {
	mine := a.editable(pl.ID)
	var songs []menuAction
	if (mine != nil || a.profile != nil && a.isLikedPlaylist(pl.ID) && a.orderedHere(pl.ID)) && len(pl.Tracks) > 1 {
		songs = append(songs, menuAction{label: "调整顺序", icon: iconReorder, do: func() { a.startOrder(pl) }})
	}
	songs = append(songs, menuAction{label: "批量操作", icon: iconCheck, do: func() { a.startBatch(pl) }})
	if mine != nil {
		return append([][]menuAction{songs}, a.playlistMenu(mine)...)
	}
	return [][]menuAction{songs, {a.shareAction(pl)}}
}

// shareAction is the ways to share pl.
func (a *app) shareAction(pl *netease.Playlist) menuAction {
	return menuAction{label: "分享", icon: iconLink, sub: [][]menuAction{a.linkActions("歌单", pl.Name, pl.URL())}}
}

// playlistDetailsHead is the playlist the details menu acts on.
func (a *app) playlistDetailsHead(pl *netease.Playlist) func(c *ui.Context, ink paneInk) {
	return func(c *ui.Context, ink paneInk) {
		ui.Row(c).Height(58).Padding(0, 8, 0, 8).Gap(11).AlignItems(ui.Center).Children(func() {
			a.cover(c, pl.Cover(), 96, 40, 8).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, pl.Name).FontSize(13.5).FontWeight(600).SingleLine()
				meta := "歌单"
				if pl.Creator.Nickname != "" {
					meta += " · " + pl.Creator.Nickname
				}
				if n := max(pl.TrackCount, len(pl.Tracks)); n > 0 {
					meta += fmt.Sprintf(" · %d 首", n)
				}
				ui.Text(c, meta).FontSize(12).TextColor(ink.muted).SingleLine()
			})
		})
	}
}

// downloadAll queues every song of tracks the listener may play and does
// not have yet, in their order.
func (a *app) downloadAll(tracks []netease.Track) {
	a.loadDownloads(false)
	queued, skipped, have := 0, 0, 0
	for _, tr := range tracks {
		if tr.LocalPath != "" || a.downloaded(tr.ID) {
			skipped++
			have++
			continue
		}
		if tr.ProgramID != 0 || !tr.Playable() || a.downloadPending(tr.ID) {
			skipped++
			continue
		}
		a.dl.queue.add(tr)
		queued++
	}
	switch {
	case queued == 0 && have > 0 && have == len(tracks):
		a.toast = "这些歌都已经下载过了"
	case queued == 0:
		a.toast = "没有可下载的歌曲"
	case skipped > 0:
		a.toast = fmt.Sprintf("已加入 %d 首下载，跳过 %d 首", queued, skipped)
	default:
		a.toast = fmt.Sprintf("已加入 %d 首下载", queued)
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// downloadPending reports whether the song is being saved or waits in the
// download queue.
func (a *app) downloadPending(id int64) bool {
	return a.dl.queue.pending(songKey{}.key(netease.Track{ID: id}))
}

// likeAll likes every song of tracks not liked yet. The hearts fill at
// once; the requests go one by one, and one NetEase refuses goes back.
func (a *app) likeAll(tracks []netease.Track) {
	a.setLikedAll(tracks, true)
}

func (a *app) unlikeAll(tracks []netease.Track) {
	a.setLikedAll(tracks, false)
}

// setLikedAll likes or unlikes the songs of tracks that are not already in
// that state. The hearts change at once; the requests go one by one, and
// one NetEase refuses goes back.
func (a *app) setLikedAll(tracks []netease.Track, like bool) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	seen := map[int64]bool{}
	edits := map[int64]*likeEdit{}
	var ids []int64
	for _, tr := range tracks {
		if tr.ProgramID != 0 || tr.ID <= 0 || seen[tr.ID] || a.liked[tr.ID] == like {
			continue
		}
		seen[tr.ID] = true
		edits[tr.ID] = a.newLikeEdit(&tr)
		ids = append(ids, tr.ID)
	}
	if len(ids) == 0 {
		if like {
			a.toast = "这些歌曲都已经在我喜欢的音乐里"
		} else {
			a.toast = "这些歌曲都不在我喜欢的音乐里"
		}
		a.redraw()
		return
	}
	for _, id := range ids {
		a.applyLike(edits[id], like)
	}
	a.likeBatches++
	doing, done := "正在喜欢 %d 首…", "已喜欢 %d 首"
	if !like {
		doing, done = "正在取消喜欢 %d 首…", "已取消喜欢 %d 首"
	}
	a.toast = fmt.Sprintf(doing, len(ids))
	gen, ends := a.accountGen, a.loginEnds()
	go func() {
		failed, reason := 0, ""
		for i, id := range ids {
			// Another account's hearts are not to change.
			select {
			case <-ends:
				return
			default:
			}
			if err := likeSong(id, like); err != nil {
				failed++
				reason = cmp.Or(netease.Reason(err), reason)
				a.post(func() {
					if gen == a.accountGen {
						if a.likeEdits[id] == nil && a.liked[id] == like {
							a.applyLike(edits[id], !like)
						}
					}
				})
			} else {
				a.post(func() {
					if gen == a.accountGen {
						a.heartMade(id, like, time.Now())
					}
				})
			}
			if i+1 < len(ids) && batchLikePause > 0 {
				select {
				case <-ends:
					return
				case <-time.After(batchLikePause):
				}
			}
		}
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			a.likeBatches--
			if failed == 0 {
				a.toast = fmt.Sprintf(done, len(ids))
			} else if reason != "" {
				a.toast = fmt.Sprintf("操作完成，%d 首失败：%s", failed, reason)
			} else {
				a.toast = fmt.Sprintf("操作完成，%d 首失败", failed)
			}
		})
	}()
	a.redraw()
}

// addAllToQueue puts every playable song of tracks at the end of the play
// queue, skipping the songs already there.
func (a *app) addAllToQueue(tracks []netease.Track) {
	var add []netease.Track
	skipped := 0
	for _, tr := range tracks {
		if tr.Playable() && tr.LocalPath == "" && tr.ProgramID == 0 {
			add = append(add, tr)
		} else {
			skipped++
		}
	}
	added := a.pl.AddToQueue(add)
	switch {
	case added == 0:
		a.toast = "这些歌曲已经在播放队列里"
	case skipped > 0:
		a.toast = fmt.Sprintf("已加入 %d 首到播放队列，跳过 %d 首", added, skipped)
	default:
		a.toast = fmt.Sprintf("已加入 %d 首到播放队列", added)
	}
	a.redraw()
}

type batchSelection struct {
	on        bool
	playlist  int64
	songs     bool  // the songs a page other than a playlist lists
	at        route // that page
	downloads bool
	order     bool // to change the playlist's order (ui_order_mode.go)
	selected  map[int64]bool
	// anchor is the song last clicked without Shift: a Shift-click chooses
	// the songs from it to the one clicked, as in Explorer.
	anchor int64
}

// startBatch enters selection in the playlist itself: no dialog, just the
// songs, a check box each, and the actions that wait until songs are chosen.
func (a *app) startBatch(pl *netease.Playlist) {
	a.batch = batchSelection{on: true, playlist: pl.ID, selected: map[int64]bool{}}
	a.redraw()
}

func (a *app) startDownloadBatch() {
	a.batch = batchSelection{on: true, downloads: true, selected: map[int64]bool{}}
	a.redraw()
}

func (a *app) cancelBatch() {
	if !a.batch.on {
		return
	}
	a.batch = batchSelection{}
	a.redraw()
}

func (a *app) batchActive(plID int64) bool {
	return a.batch.on && !a.batch.downloads && a.route.page == pagePlaylist && a.route.id == plID && a.batch.playlist == plID
}

func (a *app) downloadBatchActive() bool {
	return a.batch.on && a.batch.downloads && a.route.page == pageDownloads
}

func (a *app) rowsBatchActive() bool {
	if !a.batch.on {
		return false
	}
	if a.batch.songs {
		return a.route == a.batch.at
	}
	if a.batch.downloads {
		return a.route.page == pageDownloads
	}
	return a.batchActive(a.route.id)
}

// startSongsBatch chooses among the songs the page lists, as a playlist's
// batch does: an album's, an artist's, the daily songs, those found, those
// played lately.
func (a *app) startSongsBatch() {
	a.batch = batchSelection{on: true, songs: true, at: a.route, selected: map[int64]bool{}}
	a.redraw()
}

// songsBatchActive reports whether the page's songs are being chosen.
func (a *app) songsBatchActive() bool {
	return a.batch.on && a.batch.songs && a.route == a.batch.at
}

// batchEntry is the button that starts choosing among the page's songs.
func (a *app) batchEntry(c *ui.Context) {
	if a.songsBatchActive() {
		return
	}
	p := a.pal
	if pillButton(c.Key("batch-start"), iconCheck, "批量操作", p.hover.Over(p.bg), p.text).Clicked() {
		a.startSongsBatch()
	}
}

// chosenOf returns those of tracks chosen.
func (a *app) chosenOf(tracks []netease.Track) []netease.Track {
	var out []netease.Track
	for _, tr := range tracks {
		if a.batch.selected[tr.ID] {
			out = append(out, tr)
		}
	}
	return out
}

func (a *app) toggleBatch(id int64) {
	if !a.batch.on {
		return
	}
	if a.batch.selected[id] {
		delete(a.batch.selected, id)
	} else {
		a.batch.selected[id] = true
	}
	a.batch.anchor = id
	a.redraw()
}

// clickBatch is a click on the at-th of tracks while they are chosen: with
// Shift, every song from the anchor to it takes the anchor's state, chosen
// or not; otherwise the song alone turns, and becomes the anchor.
// Downloads can contain two qualities or copies of the same NetEase song.
// A NAS row follows its exact (case-sensitive) file path during selection.
func (a *app) batchKey(tr netease.Track) int64 {
	if !a.batch.downloads || !strings.HasPrefix(tr.LocalPath, "nas-file:") {
		return tr.ID
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(tr.LocalPath))
	return -1 - int64(h.Sum64()&0x3fffffffffffffff)
}

func (a *app) clickBatch(tracks []netease.Track, at int, mods ui.Modifiers) {
	if !a.batch.on || at < 0 || at >= len(tracks) {
		return
	}
	from := -1
	if mods&ui.Shift != 0 && a.batch.anchor != 0 {
		for i := range tracks {
			if a.batchKey(tracks[i]) == a.batch.anchor {
				from = i
				break
			}
		}
	}
	if from < 0 {
		a.toggleBatch(a.batchKey(tracks[at]))
		return
	}
	lo, hi := min(from, at), max(from, at)
	choose := a.batch.selected[a.batch.anchor]
	for i := lo; i <= hi; i++ {
		if choose {
			a.batch.selected[a.batchKey(tracks[i])] = true
		} else {
			delete(a.batch.selected, a.batchKey(tracks[i]))
		}
	}
	a.redraw()
}

func (a *app) batchCount(pl *netease.Playlist) int {
	n := 0
	for _, tr := range pl.Tracks {
		if a.batch.selected[tr.ID] {
			n++
		}
	}
	return n
}

func (a *app) batchAll(pl *netease.Playlist) bool {
	return len(pl.Tracks) > 0 && a.batchCount(pl) == len(pl.Tracks)
}

func (a *app) downloadBatchCount() int {
	n := 0
	for _, it := range a.dl.items {
		if a.batch.selected[a.batchKey(it.Track)] {
			n++
		}
	}
	return n
}

func (a *app) downloadBatchAll() bool {
	return len(a.dl.items) > 0 && a.downloadBatchCount() == len(a.dl.items)
}

func (a *app) downloadBatchSelectAll() {
	if a.downloadBatchAll() {
		a.batch.selected = map[int64]bool{}
	} else {
		a.batch.selected = make(map[int64]bool, len(a.dl.items))
		for _, it := range a.dl.items {
			a.batch.selected[a.batchKey(it.Track)] = true
		}
	}
	a.redraw()
}

func (a *app) downloadBatchItems() []download.Item {
	var out []download.Item
	for _, it := range a.dl.items {
		if a.batch.selected[a.batchKey(it.Track)] {
			out = append(out, it)
		}
	}
	return out
}

// batchCheck is the mark of a song chosen in the playlist.
func (a *app) batchCheck(c *ui.Context, selected bool) {
	pal := a.pal
	// Round, as every check of the app is.
	box := ui.Box(c).Size(18, 18).Radius(999).Shrink(0).Center().Border(1.5, pal.faint)
	if selected {
		box.Background(pal.accent).Border(1.5, pal.accent).Children(func() {
			ui.Icon(c, iconCheck).Size(12, 12).TextColor(pal.onAccent)
		})
	}
}

// batchBar is the row over the player bar while a playlist is being chosen:
// how many are chosen, Select All, the three actions, and Cancel.
func (a *app) batchBar(c *ui.Context, foreground float32) {
	if !a.batch.on {
		return
	}
	if a.batch.downloads {
		if a.route.page == pageDownloads {
			a.downloadBatchBar(c, foreground)
		}
		return
	}
	if a.songsBatchActive() {
		a.songsBar(c, a.shownTracks, false, foreground)
		return
	}
	if a.route.page != pagePlaylist {
		return
	}
	pl := a.playlists[a.route.id]
	if pl == nil {
		return
	}
	if a.batch.order {
		a.orderBar(c, pl, foreground)
		return
	}
	a.songsBar(c, pl.Tracks, pl.SpecialType == 5, foreground)
}

// songsBar is the row over the player bar while songs of tracks are being
// chosen: how many are chosen, Select All, what to do with them, and
// Cancel. Those of the liked songs are unliked, the others liked.
func (a *app) songsBar(c *ui.Context, tracks []netease.Track, liked bool, foreground float32) {
	pal := a.pal
	chosenN := len(a.chosenOf(tracks))
	all := len(tracks) > 0 && chosenN == len(tracks)
	bar := a.floatBar(c.Key("batch-bar")).Opacity(foreground)
	bar.Children(func() {
		ui.Icon(c, iconCheck).Size(15, 15).TextColor(pal.accent)
		ui.Textf(c, "已选 %d 首", chosenN).FontSize(12.5).FontWeight(600).TextColor(pal.text)
		label := "全选"
		if all {
			label = "取消全选"
		}
		if pillButton(c.Key("batch-all"), nil, label, pal.hover.Over(pal.bg), pal.text).Clicked() {
			if all {
				a.batch.selected = map[int64]bool{}
			} else {
				a.batch.selected = make(map[int64]bool, len(tracks))
				for _, tr := range tracks {
					a.batch.selected[tr.ID] = true
				}
			}
		}
		ui.Spacer(c)
		download := pillButton(c.Key("batch-download"), iconDownload, "下载", pal.accent, pal.onAccent)
		// 喜欢, as the heart says everywhere else: 收藏 is for playlists
		// and albums.
		likeLabel, likeIcon := "喜欢", iconHeart
		if liked {
			likeLabel, likeIcon = "取消喜欢", iconHeartFill
		}
		like := pillButton(c.Key("batch-like"), likeIcon, likeLabel, pal.hover.Over(pal.bg), pal.text)
		next := pillButton(c.Key("batch-next"), iconNext, "下一首播放", pal.hover.Over(pal.bg), pal.text)
		queue := pillButton(c.Key("batch-queue"), iconQueue, "加入队列", pal.hover.Over(pal.bg), pal.text)
		toList := pillButton(c.Key("batch-playlist"), iconPlus, "加入歌单", pal.hover.Over(pal.bg), pal.text)
		buttons := []ui.Element{download, like, next, queue, toList}
		// The drive's songs can leave it (#75), after a dialog that asks.
		var cloudDel ui.Element
		onCloud := a.route.page == pageCloud
		if onCloud {
			cloudDel = pillButton(c.Key("batch-cloud-delete"), iconTrash, "删除", pal.hover.Over(pal.bg), dangerColor)
			buttons = append(buttons, cloudDel)
		}
		if chosenN == 0 {
			for _, b := range buttons {
				b.Disabled(true).Opacity(0.5)
			}
		}
		take := func() []netease.Track {
			chosen := a.chosenOf(tracks)
			a.batch = batchSelection{}
			return chosen
		}
		switch {
		case download.Clicked():
			// The choice stays until the dialog says which of the songs
			// are downloaded already and the listener confirms (#86).
			a.confirmBatchDownload(a.chosenOf(tracks))
		case like.Clicked():
			if liked {
				a.unlikeAll(take())
			} else {
				a.likeAll(take())
			}
		case next.Clicked():
			a.playNext(take())
		case queue.Clicked():
			a.addAllToQueue(take())
		case toList.Clicked():
			// The choice stays until a playlist is picked: the menu may
			// be closed without one.
			a.addAllMenu(toList, false, a.chosenOf(tracks))
		case onCloud && cloudDel.Clicked():
			// The choice stays until the songs are deleted.
			a.confirmCloudDelete(a.chosenOf(tracks))
		}
		if pillButton(c.Key("batch-cancel"), nil, "取消", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.cancelBatch()
		}
	})
}

// floatBar is a bar floating over the player bar, as wide as it and of its
// glass, its corners as round: the batch actions' while songs are chosen.
func (a *app) floatBar(c *ui.Context) ui.Element {
	const h = 52
	bar := ui.Row(c).Absolute().Left(glassBarSide).Right(glassBarSide).Bottom(playerBarHeight + 10).
		Height(h).Gap(8).AlignItems(ui.Center)
	if !a.settings.playerGlass() {
		a.pane(bar, h/2, false)
		return bar.PaddingX(14)
	}
	// The player bar's own glass, shadow and insets: its edges, its first
	// and its last control line up with the bar's under it.
	p := a.pal
	return bar.Padding(0, 20, 0, glassBarInset+6).Radius(h/2).Shadow(0, 6, 24, -6, ui.RGBA(0, 0, 0, 0.3)).
		Material(a.barMaterial(p.dark))
}

// downloadBatchBar is the row over the player bar while downloaded songs
// are chosen for deletion.
func (a *app) downloadBatchBar(c *ui.Context, foreground float32) {
	pal := a.pal
	count := a.downloadBatchCount()
	bar := a.floatBar(c.Key("batch-bar")).Opacity(foreground)
	bar.Children(func() {
		ui.Icon(c, iconCheck).Size(15, 15).TextColor(pal.accent)
		ui.Textf(c, "已选 %d 首", count).FontSize(12.5).FontWeight(600).TextColor(pal.text)
		label := "全选"
		if a.downloadBatchAll() {
			label = "取消全选"
		}
		if pillButton(c.Key("batch-all"), nil, label, pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.downloadBatchSelectAll()
		}
		ui.Spacer(c)
		remove := pillButton(c.Key("download-batch-delete"), iconTrash, "删除选中", pal.accent, pal.onAccent)
		if count == 0 {
			remove.Disabled(true).Opacity(0.5)
		}
		if remove.Clicked() {
			a.confirmDeleteSelectedDownloads()
		}
		if pillButton(c.Key("batch-cancel"), nil, "取消", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.cancelBatch()
		}
	})
}
