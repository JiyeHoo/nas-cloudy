package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// albumDetail loads an album from NetEase; tests replace it.
var albumDetail = netease.AlbumDetail

// albumData is what the app has of an album.
type albumData struct {
	album   *netease.AlbumProfile
	loading bool
	err     string
	// counts are how many saved it and the like; countsRev counts the
	// listener saving it or not since, for numbers from before to go.
	counts    netease.Counts
	counting  bool
	countsRev int
}

func (a *app) loadAlbum(id int64) {
	d := a.albums[id]
	if d == nil {
		d = &albumData{}
		a.albums[id] = d
	}
	if d.album != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		al, err := albumDetail(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "专辑加载失败"
				return
			}
			d.album = al
		})
	}()
}

func (a *app) albumPage(c *ui.Context) {
	id := a.route.id
	d := a.albums[id]
	if d.album == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.loadAlbum(id) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, false, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.toolRows(c, d.album.Songs, false, func(c *ui.Context) { a.albumHeader(c, d) })
}

func (a *app) albumHeader(c *ui.Context, d *albumData) {
	p, al := a.pal, d.album
	listHeaderLayout(c).Padding(0, 0, 26, 0).Children(func() {
		a.headCover(c, al.PicURL)
		info := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8)
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "专辑").FontSize(12).FontWeight(600).TextColor(p.accent)
				if al.Explicit() {
					explicitBadge(c, p.muted, p.bg, 15)
				}
			})
			ui.Text(c, al.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.RichText(c).FontSize(13).TextColor(p.muted).Children(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(c, ", ")
					}
					a.link(c.Key(i), ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
				}
				meta := fmt.Sprintf(" · %d 首", len(al.Songs))
				if al.PublishTime > 0 {
					meta = " · " + time.UnixMilli(al.PublishTime).Format("2006-01-02") + meta
				}
				ui.Text(c, meta)
			})
			a.introLine(c, "专辑介绍", al.Description, 0)
			buttons, fit := a.headRow(c, a.pageWidth(c), a.pageWidth(c) < socialWide)
			buttons.Children(func() {
				if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
					a.playList(al.Songs, false)
				}
				if a.savePill(c, a.albumSaved(al.ID), d.counts.Saved, fit).Clicked() {
					a.toggleAlbum(*al)
				}
				a.commentPill(c, d.counts.Comments, fit)
				a.sharePill(c, "专辑", al.Name, al.URL(), d.counts.Shares, fit)
				// The whole album at once (#86). It says 已下载 once every
				// song it may download is on the disk, and still downloads
				// again one deleted by hand since.
				label, icon, color := "下载", iconDownload, p.text
				switch a.albumDownloadState(al) {
				case albumDownloaded:
					label, icon, color = "已下载", iconCheck, p.muted
				case albumDownloading:
					label = "下载中"
				}
				if b := pillIcon(c.Key("download"), icon, label, p.hover.Over(p.bg), color); b.Clicked() {
					a.growFrom("download-confirm", b, 18)
					a.confirmAlbumDownload(al)
				}
			})
		})
	})
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(c *ui.Context, albums []netease.AlbumProfile) {
	ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
		for i := range albums {
			a.albumCard(c.Key(albums[i].ID), &albums[i])
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out. It returns the card, for a menu of its own.
func (a *app) albumCard(c *ui.Context, al *netease.AlbumProfile) ui.Element {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(al.Name)
	hovered := card.Hovered()
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(14)
		artAt = art.Bounds()
		a.landBack(c, art, al.PicURL)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(a.pressedLift(card, lift), motionPress)
		art.Children(func() { a.coverFill(c, al.PicURL, 400, 14) })
		ui.Text(c, al.Name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		var meta []string
		if a.route.page != pageArtist {
			meta = append(meta, al.ArtistNames())
		}
		if al.PublishTime > 0 {
			meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006"))
		}
		ui.Row(c).Gap(5).AlignItems(ui.Center).Margin(-6, 0, 0, 0).Children(func() {
			if al.Explicit() {
				explicitBadge(c, p.muted, p.bg, 12)
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(12).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
		})
	})
	if card.Clicked() {
		a.flyFrom(c, al.PicURL, artAt, 14)
		a.open(route{page: pageAlbum, id: al.ID})
	}
	return card
}

// How far an album's songs are downloaded, for its 下载 button.
const (
	albumNotDownloaded = iota
	albumDownloading   // the rest wait in the download queue
	albumDownloaded    // every song that may download is on the disk
)

// albumDownloadState says how far the album's songs are downloaded, by the
// index the player keeps (no disk read each frame).
func (a *app) albumDownloadState(al *netease.AlbumProfile) int {
	files, _ := a.dl.files.Load().(map[int64]string)
	may, have, pending := 0, 0, 0
	for i := range al.Songs {
		tr := &al.Songs[i]
		if tr.ProgramID != 0 || !tr.Playable() {
			continue
		}
		may++
		switch {
		case files[tr.ID] != "":
			have++
		case a.downloadPending(tr.ID):
			pending++
		}
	}
	switch {
	case may == 0 || have+pending < may:
		return albumNotDownloaded
	case pending > 0:
		return albumDownloading
	}
	return albumDownloaded
}

// confirmAlbumDownload asks before queueing the album's songs not
// downloaded yet. The album's own cover and name go with songs the album's
// answer left without them, for their tags.
func (a *app) confirmAlbumDownload(al *netease.AlbumProfile) {
	tracks := make([]netease.Track, len(al.Songs))
	copy(tracks, al.Songs)
	for i := range tracks {
		if tracks[i].Album.PicURL == "" {
			tracks[i].Album.PicURL = al.PicURL
		}
		if tracks[i].Album.Name == "" {
			tracks[i].Album.Name = al.Name
		}
		if tracks[i].Album.ID == 0 {
			tracks[i].Album.ID = al.ID
		}
	}
	a.confirmDownload(tracks, al.Name)
}
