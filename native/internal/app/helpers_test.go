package app

import (
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

func newTestApp() *app {
	a := &app{
		playlists: map[int64]*netease.Playlist{}, loadingPl: map[int64]bool{}, plErr: map[int64]string{},
		artists: map[int64]*artistData{}, albums: map[int64]*albumData{}, users: map[int64]*userData{},
		podcasts: map[int64]*podcastData{}, podcastTab: &podcastTab{}, searches: map[route]*searchData{},
		lyricAt: -1, queueAt: -1, splashed: true,
		// The F11 bubble showed long ago, not to count in what tests see.
		fullHintAt: time.Unix(1, 0),
	}
	a.art = newArtCache(func(func()) {})
	albumCounts = func(int64) (netease.Counts, error) { return netease.Counts{}, os.ErrNotExist }
	// No chorus is asked of NetEase.
	songChoruses = func([]int64) (map[int64]netease.Chorus, error) { return nil, os.ErrNotExist }
	a.pl = player.New(func(func()) {})
	a.pl.SetVolume(0.5)
	tagDownload = func(download.Item) bool { return true }
	a.dl.fixed = true
	// The songs played on this computer are none, not the developer's.
	a.recent.loaded = true
	a.recognized.loaded = true
	recognizedPath = func() (string, error) { return "", os.ErrNotExist }
	// The system is not asked, as no app runs: starting at login is off,
	// and the outputs are none.
	off := false
	a.loginKnown = &off
	a.outputList.at = time.Now().Add(24 * time.Hour)
	return a
}

// chooseItem clicks through the rows of the menu open, each after the last
// has shown what it opens.
// settle lets what is opening grow out of what opened it, as a menu, to
// where its rows take the pointer.
func settle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
}

func chooseItem(tt *ui.Tester, path ...string) error {
	for i, label := range path {
		// What the label before opened grows first. The first opens:
		// it goes at once, as on Now Playing, whose controls rest.
		if i > 0 {
			settle(tt)
		} else {
			tt.Frame()
		}
		if err := tt.Click(label); err != nil {
			return err
		}
	}
	tt.Frame()
	return nil
}
