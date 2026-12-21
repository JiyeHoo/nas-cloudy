package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

// Where each playlist was left (#145): a playlist played, then left for
// other songs, offers to go on from the song it was left at, and from
// where in it, as its page's play button says 继续播放. The places are kept
// in resume.json in the user data directory, with the session.

// listSpot is where a playlist was left.
type listSpot struct {
	Song int64 `json:"song"` // the song playing
	At   int64 `json:"at"`   // how far into it, in milliseconds
	When int64 `json:"when"` // when, in Unix seconds
}

// resumeState is what the app knows of where playlists were left.
type resumeState struct {
	spots  map[int64]listSpot // by playlist
	from   int64              // the playlist the queue plays, or 0
	songs  map[int64]bool     // that playlist's songs, by ID
	gen    int                // the player's queue generation from was found for
	saved  string             // resume.json as last kept
	kept   int64              // from as resume.json last said, for the session restored
	loaded bool
}

// resumeFile is resume.json.
type resumeFile struct {
	From  int64              `json:"from,omitempty"` // the playlist the queue played
	Spots map[int64]listSpot `json:"spots"`
}

// resumeKeep is how many playlists' places are kept, the latest left, and
// resumeFor how long.
const (
	resumeKeep = 200
	resumeFor  = 60 * 24 * time.Hour
)

var resumePath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "resume.json"), nil
}

// loadResume reads the places kept, once.
func (a *app) loadResume() {
	r := &a.resume
	if r.loaded {
		return
	}
	r.loaded = true
	r.spots = map[int64]listSpot{}
	path, err := resumePath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var f resumeFile
	if json.Unmarshal(b, &f) != nil {
		return
	}
	if f.Spots != nil {
		r.spots = f.Spots
	}
	r.kept = f.From
	r.saved = string(b)
}

// restoreResumeList takes up the playlist the restored queue played, so
// that where it goes on is noted.
func (a *app) restoreResumeList() {
	a.loadResume()
	r := &a.resume
	if r.kept == 0 || a.pl.Radio() != "" || len(a.pl.Queue()) == 0 {
		return
	}
	r.from, r.songs, r.gen = r.kept, songIDs(a.pl.Queue()), a.pl.RadioGeneration()
}

// saveResume keeps the places, if they changed, the oldest dropped.
func (a *app) saveResume() {
	r := &a.resume
	if !r.loaded {
		return
	}
	pruneSpots(r.spots, time.Now())
	b, err := json.Marshal(resumeFile{From: r.from, Spots: r.spots})
	if err != nil || string(b) == r.saved {
		return
	}
	path, err := resumePath()
	if err != nil {
		return
	}
	if writeFileAtomic(path, b, 0o600) == nil {
		r.saved = string(b)
	}
}

// pruneSpots drops the places too old to go back to, and those beyond the
// latest resumeKeep.
func pruneSpots(spots map[int64]listSpot, now time.Time) {
	type kept struct {
		id   int64
		when int64
	}
	var all []kept
	for id, s := range spots {
		if now.Sub(time.Unix(s.When, 0)) > resumeFor {
			delete(spots, id)
			continue
		}
		all = append(all, kept{id, s.When})
	}
	if len(all) <= resumeKeep {
		return
	}
	slices.SortFunc(all, func(x, y kept) int { return int(y.when - x.when) })
	for _, k := range all[resumeKeep:] {
		delete(spots, k.id)
	}
}

// followResume hears that playback changed: it finds which playlist a new
// queue plays, and notes where in it playback is.
func (a *app) followResume() {
	r := &a.resume
	if gen := a.pl.RadioGeneration(); gen != r.gen {
		r.gen = gen
		a.findResumeList()
	}
	a.noteSpot()
}

// findResumeList finds the playlist the queue is, played on its page: or
// the one it was, a song played now put in it, or none.
func (a *app) findResumeList() {
	r := &a.resume
	if a.pl.Radio() != "" {
		r.from, r.songs = 0, nil
		return
	}
	if a.route.page == pagePlaylist {
		if pl := a.playlists[a.route.id]; pl != nil && len(pl.Tracks) > 0 && a.queueIs(pl.Tracks) {
			r.from, r.songs = pl.ID, songIDs(pl.Tracks)
			return
		}
	}
	if r.from != 0 && !queueHolds(a.pl.Queue(), r.songs) {
		r.from, r.songs = 0, nil
	}
}

// queueHolds reports whether all of songs are in the queue still.
func queueHolds(queue []netease.Track, songs map[int64]bool) bool {
	found := 0
	seen := map[int64]bool{}
	for i := range queue {
		id := queue[i].ID
		if songs[id] && !seen[id] {
			seen[id] = true
			found++
		}
	}
	return found > 0 && found == len(songs)
}

func songIDs(tracks []netease.Track) map[int64]bool {
	ids := make(map[int64]bool, len(tracks))
	for i := range tracks {
		if tracks[i].ID != 0 {
			ids[tracks[i].ID] = true
		}
	}
	return ids
}

// noteSpot notes where the playlist the queue plays is, if a song of it
// plays: a song played now in its midst says nothing of where it is.
func (a *app) noteSpot() {
	r := &a.resume
	cur := a.pl.Current()
	if r.from == 0 || cur == nil || !r.songs[cur.ID] {
		return
	}
	a.loadResume()
	r.spots[r.from] = listSpot{Song: cur.ID, At: a.pl.Position().Milliseconds(), When: time.Now().Unix()}
}

// resumeAt is where pl goes on from, if it was left: the song, as where
// it is in pl's songs, and how far into it. A playlist that plays, or was
// left at its start or its end, has none.
func (a *app) resumeAt(pl *netease.Playlist) (int, time.Duration, bool) {
	if pl == nil || a.resume.from == pl.ID {
		return 0, 0, false
	}
	a.loadResume()
	s, ok := a.resume.spots[pl.ID]
	if !ok || time.Since(time.Unix(s.When, 0)) > resumeFor {
		return 0, 0, false
	}
	return spotIn(pl.Tracks, s)
}

// spotIn finds s in tracks: a song nearly over goes on with the next that
// plays, and none is left at the first song's start.
func spotIn(tracks []netease.Track, s listSpot) (int, time.Duration, bool) {
	i := slices.IndexFunc(tracks, func(t netease.Track) bool { return t.ID == s.Song })
	if i < 0 {
		return 0, 0, false
	}
	at := time.Duration(s.At) * time.Millisecond
	if n := tracks[i].Length(); n > 0 && at > n-8*time.Second {
		i, at = i+1, 0
		for i < len(tracks) && !tracks[i].Playable() {
			i++
		}
		if i >= len(tracks) {
			return 0, 0, false
		}
	}
	if at < 3*time.Second {
		at = 0
	}
	if i == firstPlayable(tracks) && at < 10*time.Second {
		return 0, 0, false
	}
	if !tracks[i].Playable() {
		return 0, 0, false
	}
	return i, at, true
}

// resumeList plays pl from where it was left, as the mode is.
func (a *app) resumeList(pl *netease.Playlist, i int, at time.Duration) {
	a.pl.PlayQueueAt(pl.Tracks, i, at)
}
