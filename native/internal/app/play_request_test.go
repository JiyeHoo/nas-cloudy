package app

import (
	"errors"
	"path/filepath"
	"testing"

	"netease-music-mygo/internal/netease"
)

// missing is a song of the listener's whose file is gone: it queues as any
// other, and nothing is asked of the network.
func missing(t *testing.T, id int64) netease.Track {
	return netease.Track{ID: id, LocalPath: filepath.Join(t.TempDir(), "missing.wav")}
}

func playsNow(a *app) int64 {
	if cur := a.pl.Current(); cur != nil {
		return cur.ID
	}
	return 0
}

// A playlist that loads late does not replace what was chosen since (#122).
func TestLatePlaylistKeepsLaterChoice(t *testing.T) {
	a := newTestApp()
	late := &netease.Playlist{ID: 7, Tracks: []netease.Track{missing(t, -10)}}
	a.loadingPl[7], a.loadingPl[8] = true, true

	// A song, a song in the queue, and another playlist each go before it.
	for name, choose := range map[string]func(){
		"queue": func() { a.pl.PlayQueue([]netease.Track{missing(t, -20)}, 0) },
		"song":  func() { a.pl.PlayNow(missing(t, -20)) },
		"jump":  func() { a.pl.Jump(0) },
	} {
		t.Run(name, func(t *testing.T) {
			a.pl.PlayQueue([]netease.Track{missing(t, -20), missing(t, -30)}, 1)
			delete(a.playlists, 7)
			a.loadPlaylist(7, true)
			choose()
			a.playlistAnswered(a.accountGen, 7, late, nil)
			if playsNow(a) != -20 {
				t.Fatalf("plays %d, the playlist replaced the later choice", playsNow(a))
			}
		})
	}

	delete(a.playlists, 7)
	a.loadPlaylist(7, true)
	a.loadPlaylist(8, true)
	a.playlistAnswered(a.accountGen, 8, &netease.Playlist{ID: 8, Tracks: []netease.Track{missing(t, -40)}}, nil)
	a.playlistAnswered(a.accountGen, 7, late, nil)
	if playsNow(a) != -40 {
		t.Fatalf("plays %d, not the playlist asked for last", playsNow(a))
	}
}

// Skipping on, as when a song ends, does not give up on the playlist.
func TestLatePlaylistPlaysAfterSkip(t *testing.T) {
	a := newTestApp()
	a.loadingPl[7] = true
	a.pl.PlayQueue([]netease.Track{missing(t, -20), missing(t, -30)}, 0)
	a.loadPlaylist(7, true)
	a.pl.Next()
	a.playlistAnswered(a.accountGen, 7, &netease.Playlist{ID: 7, Tracks: []netease.Track{missing(t, -10)}}, nil)
	if playsNow(a) != -10 {
		t.Fatalf("plays %d, not the playlist", playsNow(a))
	}
}

// Playing a playlist already on its way to its page plays it, once.
func TestPlaylistLoadingToShowPlays(t *testing.T) {
	a := newTestApp()
	a.loadingPl[7] = true
	a.loadPlaylist(7, true)
	pl := &netease.Playlist{ID: 7, Tracks: []netease.Track{missing(t, -10)}}
	a.playlistAnswered(a.accountGen, 7, pl, nil)
	if playsNow(a) != -10 {
		t.Fatal("the press was lost")
	}
	a.pl.PlayQueue([]netease.Track{missing(t, -20)}, 0)
	a.playlistAnswered(a.accountGen, 7, pl, nil)
	if playsNow(a) != -20 {
		t.Fatal("a refresh played the playlist again")
	}
	// Failing forgets that it was to play: opening it later only shows it.
	delete(a.playlists, 7)
	a.loadingPl[7] = true
	a.loadPlaylist(7, true)
	a.playlistAnswered(a.accountGen, 7, nil, errors.New("offline"))
	a.playlistAnswered(a.accountGen, 7, pl, nil)
	if playsNow(a) != -20 {
		t.Fatal("a load that failed played later")
	}
}

// Asking for a playlist and a radio, the later wins, whichever answers last.
func TestPlaylistAndRadioLaterWins(t *testing.T) {
	a := newTestApp()
	a.loadingPl[7] = true
	pl := &netease.Playlist{ID: 7, Tracks: []netease.Track{missing(t, -10)}}
	a.loadPlaylist(7, true)
	req := a.requestRadio(heartRadio)
	a.playlistAnswered(a.accountGen, 7, pl, nil)
	if playsNow(a) != 0 || !a.acceptRadio(req) {
		t.Fatal("the radio asked for last lost to the playlist")
	}
	delete(a.playlists, 7)
	a.loadingPl[7] = true
	req = a.requestRadio(heartRadio)
	a.loadPlaylist(7, true)
	if a.radioStarting != "" || a.acceptRadio(req) {
		t.Fatal("the playlist asked for last did not take the radio's place")
	}
	a.playlistAnswered(a.accountGen, 7, pl, nil)
	if playsNow(a) != -10 {
		t.Fatal("the playlist asked for last did not play")
	}
}

// Leaving a radio that plays does not drop a playlist asked for since.
func TestExitRadioKeepsPlaylistAsked(t *testing.T) {
	a := newTestApp()
	a.pl.PlayRadio(heartRadio, []netease.Track{missing(t, -20)}, func(func([]netease.Track)) {})
	a.loadingPl[7] = true
	a.loadPlaylist(7, true)
	a.exitRadio()
	a.playlistAnswered(a.accountGen, 7, &netease.Playlist{ID: 7, Tracks: []netease.Track{missing(t, -10)}}, nil)
	if playsNow(a) != -10 {
		t.Fatal("the playlist was dropped")
	}
}

// A podcast that loads late does not replace what was chosen since, nor
// plays for another login (#144).
func TestLatePodcastKeepsLaterChoice(t *testing.T) {
	load := func(a *app, d *podcastData) {
		d.podcast = &netease.Podcast{ID: 5}
		episode := netease.Program{ID: 1}
		episode.MainSong.ID = 60
		d.programs = []netease.Program{episode}
		d.page.loaded = true
		a.playLoaded(d)
	}
	for _, c := range []struct {
		name string
		then func(a *app)
		want bool
	}{
		{"nothing", func(*app) {}, true},
		{"song", func(a *app) { a.pl.PlayNow(missing(t, -20)) }, false},
		{"other podcast", func(a *app) {
			a.podcasts[6] = &podcastData{loading: true, page: paged{loading: true}}
			a.playPodcast(6)
		}, false},
		{"login", func(a *app) { a.accountGen++ }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newTestApp()
			d := &podcastData{loading: true, page: paged{loading: true}}
			a.podcasts[5] = d
			a.playPodcast(5)
			c.then(a)
			load(a, d)
			if got := playsNow(a) != 0 && playsNow(a) != -20; got != c.want {
				t.Fatalf("plays %d, podcast wanted %v", playsNow(a), c.want)
			}
		})
	}
}
