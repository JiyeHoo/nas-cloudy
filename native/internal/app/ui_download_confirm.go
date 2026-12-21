package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// downloadConfirm is the dialog a batch's 下载 opens (#86), and an album's: how many of the
// chosen songs are on the disk already and how many are not, and the ones
// that will be queued, those already downloaded left out.
type downloadConfirm struct {
	open bool
	// album is the name of the album it downloads, "" for a batch.
	album string
	// fresh is what 下载 queues: the chosen songs not downloaded, not
	// waiting in the queue and allowed to download.
	fresh []netease.Track
	// chosen counts the songs chosen; have those downloaded; pending those
	// in the queue already; locked those NetEase lets no one download.
	chosen, have, pending, locked int
}

// confirmBatchDownload sorts the chosen songs and asks before queueing the
// ones not downloaded. The choice stays until the listener confirms, so a
// cancel leaves the batch as it was.
func (a *app) confirmBatchDownload(chosen []netease.Track) {
	a.confirmDownload(chosen, "")
}

// confirmDownload asks before queueing chosen, the songs of a batch, or
// those of album.
func (a *app) confirmDownload(chosen []netease.Track, album string) {
	if len(chosen) == 0 {
		return
	}
	a.loadDownloads(false)
	d := downloadConfirm{open: true, chosen: len(chosen), album: album}
	for _, tr := range chosen {
		switch {
		case tr.LocalPath != "" || a.downloaded(tr.ID):
			d.have++
		case a.downloadPending(tr.ID):
			d.pending++
		case tr.ProgramID != 0 || !tr.Playable():
			d.locked++
		default:
			d.fresh = append(d.fresh, tr)
		}
	}
	a.dl.confirm = d
	a.redraw()
}

// downloadConfirmed queues the songs the dialog named and ends the batch.
func (a *app) downloadConfirmed() {
	d := &a.dl.confirm
	// What it says stays as it fades out: the next open sorts anew.
	d.open = false
	if d.album == "" {
		a.batch = batchSelection{}
	}
	a.downloadAll(d.fresh)
}

// downloadConfirmNote says what of the songs not downloaded is skipped
// all the same: those queued already, and those without the right.
func downloadConfirmNote(d *downloadConfirm) string {
	switch {
	case d.pending > 0 && d.locked > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首已在下载队列，%d 首暂时没有下载权限，也会跳过。", d.pending, d.locked)
	case d.pending > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首已在下载队列，不会重复加入。", d.pending)
	case d.locked > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首暂时没有下载权限，会跳过。", d.locked)
	}
	return ""
}

func (a *app) downloadConfirmDialog(c *ui.Context) {
	d := &a.dl.confirm
	a.dialog(c, "download-confirm", 0.35, &d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(420).TextColor(ink.text)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			n := len(d.fresh)
			title, sub := "下载选中的歌曲", fmt.Sprintf("选中了 %d 首歌", d.chosen)
			if d.album != "" {
				title, sub = "下载整张专辑", fmt.Sprintf("《%s》共 %d 首歌", d.album, d.chosen)
			}
			switch {
			case n == 0 && d.have == d.chosen:
				sub += "，都已经下载过了。"
			case n == 0:
				sub += "，没有需要下载的歌曲。"
			case d.have > 0:
				sub += "，已下载的会自动剔除，只下载未下载的。"
			default:
				sub += "，都还没有下载。"
			}
			dialogHeader(c, ink, title, sub, func() { d.open = false })
			ui.Row(c).Gap(10).Padding(0, 28, 0, 28).Children(func() {
				downloadConfirmStat(c.Key("have"), ink, "已下载", d.have, ink.muted)
				downloadConfirmStat(c.Key("fresh"), ink, "未下载", d.chosen-d.have, a.pal.accent)
			})
			if note := downloadConfirmNote(d); note != "" {
				ui.Text(c, note).FontSize(12.5).TextColor(ink.muted).LineHeight(1.4).Padding(12, 28, 0, 28)
			}
			dialogFooter(c, func() {
				if n == 0 {
					if primaryButton(c.Key("ok"), "知道了", nil, a.pal, false).Clicked() {
						d.open = false
					}
					return
				}
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					d.open = false
				}
				if primaryButton(c.Key("download"), fmt.Sprintf("下载 %d 首", n), iconDownload, a.pal, false).Clicked() {
					a.downloadConfirmed()
				}
			})
		})
	})
}

// downloadConfirmStat is one count of the dialog: the number large, what
// it counts under it.
func downloadConfirmStat(c *ui.Context, ink paneInk, label string, n int, tone ui.Color) {
	ui.Column(c).Grow(1).Basis(0).Gap(2).Padding(12, 16, 12, 16).Radius(14).Background(ink.hover).Children(func() {
		ui.Textf(c, "%d", n).FontSize(24).FontWeight(700).TextColor(tone)
		ui.Text(c, label).FontSize(12.5).TextColor(ink.muted)
	})
}
