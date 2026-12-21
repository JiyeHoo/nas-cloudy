package app

import (
	"fmt"
	"time"

	"netease-music-mygo/internal/netease"

	"github.com/egoist/mygo/ui"
)

// cloudState is the listener's music cloud drive, as the 我的音乐云盘 page
// lists it.
type cloudState struct {
	drive   *netease.CloudDrive
	loading bool
	err     string
	gen     int  // the account the drive is loading for (accountGen)
	stale   bool // read again once the reading under way is done
	// deletion asks before songs leave the drive (#75).
	deletion cloudDelete
}

// fetchCloud reads the drive; tests replace it.
var fetchCloud = netease.CloudSongs

// loadCloud reads the drive once, or again with again.
func (a *app) loadCloud(again bool) {
	s := &a.cloud
	if s.loading && again {
		s.stale = true
	}
	if a.profile == nil || s.loading || (s.drive != nil && !again) {
		return
	}
	s.loading, s.err = true, ""
	gen := a.accountGen
	s.gen = gen
	go func() {
		drive, err := fetchCloud()
		a.post(func() {
			if a.accountGen != gen {
				return
			}
			s.loading = false
			if s.stale {
				s.stale = false
				defer a.loadCloud(true)
			}
			if err != nil {
				s.err = "无法读取音乐云盘，请检查网络后重试"
				return
			}
			s.drive = drive
		})
	}()
}

// cloudUsage says how much of the drive the songs take: how many, how long
// they play, and the room they take of the drive's.
func cloudUsage(d *netease.CloudDrive) string {
	var total time.Duration
	for i := range d.Songs {
		total += d.Songs[i].Length()
	}
	songs := fmt.Sprintf("%d 首 · %s", len(d.Songs), longTime(total))
	gb := func(n int64) string {
		if n < 1<<30 {
			return fmt.Sprintf("%d MB", n>>20)
		}
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	if d.Max <= 0 {
		return songs
	}
	return fmt.Sprintf("%s · 已用 %s / %s", songs, gb(d.Used), gb(d.Max))
}

// cloudPage lists the songs the listener uploaded to their cloud drive,
// which play whole whatever their rights: those taken down, or for VIPs.
func (a *app) cloudPage(c *ui.Context) {
	s := &a.cloud
	if a.profile == nil {
		a.centered(c, "登录后可以播放上传到网易云音乐云盘的歌曲", nil)
		return
	}
	a.loadCloud(false)
	switch {
	case s.err != "":
		a.centered(c, s.err, func() { a.loadCloud(true) })
		return
	case s.drive == nil:
		a.centered(c, "正在读取音乐云盘…", nil)
		return
	}
	tracks := s.drive.Songs
	header := a.cloudHeader
	if len(tracks) == 0 {
		a.trackRows(c, nil, true, header, func(c *ui.Context) {
			a.empty(c, "云盘里还没有歌曲，点「上传音乐」把电脑里的歌传上来")
		})
		return
	}
	a.toolRows(c, tracks, true, header)
}

// cloudHeader is the drive's page as a playlist is (listHeader): the cover
// of its newest song, what it holds, and what plays or uploads.
func (a *app) cloudHeader(c *ui.Context) {
	s := &a.cloud
	tracks := s.drive.Songs
	covers := listCovers(tracks)
	cover := ""
	if len(covers) > 0 {
		cover = covers[0]
	}
	a.listHeader(c, listHead{
		kind: "云盘", title: "我的音乐云盘", meta: cloudUsage(s.drive),
		cover: cover, covers: covers, tracks: tracks,
		buttons: func(c *ui.Context, words bool) {
			if a.wordPill(c.Key("upload"), iconUpload, "上传音乐", words).Clicked() {
				a.pickUploads()
			}
			// How far the song going up has come stays in the words.
			label := "上传列表"
			if q := &a.up.queue; q.running != nil && q.size > 0 && q.done > 0 {
				label = fmt.Sprintf("上传中 %d%%", q.done*100/q.size)
			}
			if a.countPill(c.Key("uploads"), iconQueue, label, a.uploadQueueCount(), words).Clicked() {
				a.openUploadQueue()
			}
		},
		more: func() [][]menuAction {
			label := "刷新"
			if s.loading {
				label = "正在刷新…"
			}
			return [][]menuAction{{{label: label, icon: iconReload, do: func() { a.loadCloud(true) }}}}
		},
	})
}
