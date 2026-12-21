package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Back to a long playlist scrolled down, it shows where it was left (#100).
func TestBackKeepsPlaylistScroll(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Smoke = false
	a.settings.BarSpin = false
	tracks := entranceTracks(200, false)
	pl := route{page: pagePlaylist, id: 7}
	a.playlists[7] = &netease.Playlist{ID: 7, Name: "Tall Playlist", Tracks: tracks, TrackCount: len(tracks)}
	a.route = pl
	tt := ui.NewTester(a.view, 1180, 780)
	for range 5 {
		tt.Frame()
	}
	a.trackList.ScrollTo(80, ui.Start)
	for range 5 {
		tt.Frame()
	}
	first, _ := a.trackList.Visible()
	if first < 70 {
		t.Fatalf("did not scroll: first %d", first)
	}
	a.open(route{page: pageAlbum, id: 99})
	for range 3 {
		tt.Frame()
	}
	a.back()
	for range 6 {
		tt.Frame()
	}
	back, _ := a.trackList.Visible()
	if back < first-2 || back > first+2 {
		t.Errorf("back: first row %d, want about %d", back, first)
	}
}
