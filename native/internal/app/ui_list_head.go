package app

import (
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The pages of the listener's own songs (本地音乐, 下载歌曲, 我的音乐云盘)
// head their lists as a playlist or an album heads its: a cover, what kind
// of list it is, its name, a line of what it holds, and a row of buttons
// that starts with 播放 and 随机播放, has what the page does most, and ends
// in a ⋯ with the rest. A narrow window, or the drawer open beside it,
// leaves the buttons their icons alone, as on a playlist's page.

// listHead is what a page of the listener's own songs says at its head.
type listHead struct {
	kind, title string
	meta        string
	warn        string // what went wrong, under meta, in the accent
	cover       string
	covers      []string // stacked on the right, as a playlist's are
	tracks      []netease.Track
	// hint takes the buttons' place while songs are being chosen.
	hint string
	// buttons are the page's own, after 播放 and 随机播放; words says
	// whether they keep theirs.
	buttons func(c *ui.Context, words bool)
	// more is what the ⋯ at the row's end opens; none, no ⋯.
	more func() [][]menuAction
	// below is under the buttons: a download on its way.
	below func(c *ui.Context)
}

// listHeader draws h as the head of a page of songs.
func (a *app) listHeader(c *ui.Context, h listHead) {
	p := a.pal
	listHeaderLayout(c).Padding(0, 0, 26, 0).Children(func() {
		a.headCover(c, h.cover)
		info := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8)
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Text(c, h.kind).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, h.title).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.Text(c, h.meta).FontSize(13).TextColor(p.muted)
			if h.warn != "" {
				ui.Text(c, h.warn).FontSize(12.5).TextColor(p.accent)
			}
			if h.hint != "" {
				ui.Text(c, h.hint).FontSize(12.5).TextColor(p.muted).Margin(10, 0, 0, 0)
			} else {
				tight := playlistTight(a.pageWidth(c))
				buttons, _ := a.headRow(c, a.pageWidth(c), tight)
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					if len(h.tracks) > 0 {
						if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
							a.playList(h.tracks, false)
						}
						if a.wordPill(c.Key("shuffle"), iconShuffle, "随机播放", !tight).Clicked() {
							a.playList(h.tracks, true)
						}
					}
					if h.buttons != nil {
						h.buttons(c, !tight)
					}
					if h.more != nil {
						more := iconButton(c.Key("more"), iconMore, 18, p.muted, "更多")
						if more.Clicked() {
							a.menuBelow(more, false, h.more(), nil)
						}
					}
				})
			}
			if h.below != nil {
				h.below(c)
			}
		})
		a.coverStackURLs(c, h.covers)
	})
}

// listCovers are the first three different covers of tracks, to stack
// beside a head.
func listCovers(tracks []netease.Track) []string {
	urls := make([]string, 0, 3)
	seen := map[string]bool{}
	for i := range tracks {
		url := tracks[i].Album.PicURL
		if url != "" && !seen[url] {
			seen[url] = true
			urls = append(urls, url)
			if len(urls) == 3 {
				break
			}
		}
	}
	return urls
}
