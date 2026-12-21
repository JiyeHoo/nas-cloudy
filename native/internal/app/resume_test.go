package app

import (
	"path/filepath"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

func isolateResumePath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "resume.json")
	old := resumePath
	resumePath = func() (string, error) { return path, nil }
	t.Cleanup(func() { resumePath = old })
	return path
}

func resumeTracks(n int) []netease.Track {
	tracks := make([]netease.Track, n)
	for i := range tracks {
		tracks[i] = netease.Track{ID: int64(100 + i), Name: string(rune('A' + i)), Duration: 200000}
	}
	return tracks
}

// A playlist left at its third song, a minute in, goes on from there; one
// left at its start, or at its very end, starts over (#145).
func TestSpotInPlaylist(t *testing.T) {
	tracks := resumeTracks(4)
	cases := []struct {
		name   string
		spot   listSpot
		i      int
		at     time.Duration
		resume bool
	}{
		{"midway", listSpot{Song: 102, At: 60000}, 2, time.Minute, true},
		{"a song's start", listSpot{Song: 101, At: 1000}, 1, 0, true},
		{"the list's start", listSpot{Song: 100, At: 4000}, 0, 0, false},
		{"the first song well in", listSpot{Song: 100, At: 90000}, 0, 90 * time.Second, true},
		{"nearly over", listSpot{Song: 101, At: 196000}, 2, 0, true},
		{"the last song over", listSpot{Song: 103, At: 199000}, 0, 0, false},
		{"a song since removed", listSpot{Song: 999, At: 60000}, 0, 0, false},
	}
	for _, c := range cases {
		i, at, ok := spotIn(tracks, c.spot)
		if ok != c.resume || ok && (i != c.i || at != c.at) {
			t.Errorf("%s: got %d at %v (%v), want %d at %v (%v)", c.name, i, at, ok, c.i, c.at, c.resume)
		}
	}
}

// The queue played on a playlist's page is that playlist's; another queue
// is not, and the place it was left is offered on its page, kept across
// launches with the playlist the queue played.
func TestPlaylistResumesWhereLeft(t *testing.T) {
	isolateResumePath(t)
	a := newTestApp()
	pl := &netease.Playlist{ID: 9, Name: "通勤", Tracks: resumeTracks(5)}
	a.playlists[pl.ID] = pl
	a.route = route{page: pagePlaylist, id: pl.ID}
	a.pl.Cue(pl.Tracks)
	a.resume.gen = -1
	a.followResume()
	if a.resume.from != pl.ID {
		t.Fatalf("queue played on the page is of playlist %d, want %d", a.resume.from, pl.ID)
	}
	if _, _, ok := a.resumeAt(pl); ok {
		t.Error("the playlist playing offers to go on")
	}

	// Left at its fourth song, 42 s in, for another queue.
	a.resume.spots[pl.ID] = listSpot{Song: 103, At: 42000, When: time.Now().Unix()}
	a.route = route{page: pageSearch}
	a.pl.Cue(resumeTracks(2)[1:])
	a.resume.gen = -1
	a.followResume()
	if a.resume.from != 0 {
		t.Fatalf("another queue is of playlist %d", a.resume.from)
	}
	i, at, ok := a.resumeAt(pl)
	if !ok || i != 3 || at != 42*time.Second {
		t.Fatalf("goes on from %d at %v (%v), want 3 at 42s", i, at, ok)
	}

	// Kept, it is offered after a restart.
	a.resume.from = pl.ID
	a.saveResume()
	b := newTestApp()
	b.loadResume()
	if b.resume.kept != pl.ID {
		t.Errorf("restarted, the queue played playlist %d, want %d", b.resume.kept, pl.ID)
	}
	if s := b.resume.spots[pl.ID]; s.Song != 103 || s.At != 42000 {
		t.Errorf("restarted, left at %+v", s)
	}
}

// A song played now in a playlist's midst keeps the queue the playlist's,
// and says nothing of where in it playback is.
func TestSongPlayedNowKeepsPlaylist(t *testing.T) {
	songs := songIDs(resumeTracks(3))
	queue := append(resumeTracks(3), netease.Track{ID: 7})
	if !queueHolds(queue, songs) {
		t.Error("a song put in the playlist's queue made it another's")
	}
	if queueHolds(resumeTracks(2), songs) {
		t.Error("a queue of part of the playlist is still it")
	}
}

// Places older than resumeFor, and beyond the latest resumeKeep, go.
func TestPruneSpots(t *testing.T) {
	now := time.Now()
	spots := map[int64]listSpot{1: {When: now.Add(-resumeFor - time.Hour).Unix()}}
	for i := range resumeKeep + 3 {
		spots[int64(10+i)] = listSpot{When: now.Add(-time.Duration(i) * time.Minute).Unix()}
	}
	pruneSpots(spots, now)
	if _, ok := spots[1]; ok {
		t.Error("a place left too long ago is kept")
	}
	if len(spots) != resumeKeep {
		t.Errorf("%d places kept, want %d", len(spots), resumeKeep)
	}
	if _, ok := spots[10]; !ok {
		t.Error("the latest place went")
	}
}
