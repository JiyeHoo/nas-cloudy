package app

import (
	"slices"
	"strings"
	"time"

	"netease-music-mygo/internal/netease"
)

// Changing the order of the songs of the listener's own playlists, by
// dragging them in the playlist's page (ui_song_drag.go). The page shows it
// at once, then NetEase is told, one move at a time; refused, the page goes
// back to what NetEase has.

// movePlaylistSongs moves songs with NetEase; tests replace it.
var movePlaylistSongs = netease.MovePlaylistSongs

// An orderMove is songs to move to before another, or to netease.AtEnd.
type orderMove struct {
	songs  []int64
	before int64
}

// An orderEdit is the moves of a playlist NetEase has not answered yet, the
// first on its way, and its songs before them.
type orderEdit struct {
	moves  []orderMove
	before []netease.Track
}

// orderedHere reports whether the listener may change the order of playlist
// id: one they made, or their liked songs, once no heart is on its way, which
// NetEase's list may not have yet.
func (a *app) orderedHere(id int64) bool {
	for i := range a.mine {
		if pl := &a.mine[i]; pl.ID == id {
			return pl.SpecialType != 5 || len(a.likeEdits) == 0 && a.likeBatches == 0
		}
	}
	return false
}

// orderable returns the playlist the page shows if the songs listed can be
// dragged to another place in it: the listener's own, all of it, in its own
// order.
func (a *app) orderable(tracks []netease.Track) *netease.Playlist {
	if a.route.page != pagePlaylist || !a.orderedHere(a.route.id) || len(tracks) < 2 {
		return nil
	}
	v := &a.plView
	if v.sort != 0 || v.album != "" || strings.TrimSpace(v.query) != "" {
		return nil
	}
	pl := a.playlists[a.route.id]
	if pl == nil || len(pl.Tracks) != len(tracks) {
		return nil
	}
	return pl
}

// moveSongs moves songs of the listener's playlist pid to before the song
// before, or to netease.AtEnd, and tells NetEase.
func (a *app) moveSongs(pid int64, songs []int64, before int64) {
	pl := a.playlists[pid]
	if pl == nil || len(songs) == 0 {
		return
	}
	was := pl.Tracks
	if !reorderTracks(pl, songs, before) {
		return
	}
	a.orderRevision++
	if a.playlistAt == nil {
		a.playlistAt = map[int64]time.Time{}
	}
	a.playlistAt[pid] = time.Now()
	if a.orderEdits == nil {
		a.orderEdits = map[int64]*orderEdit{}
	}
	e := a.orderEdits[pid]
	if e == nil {
		e = &orderEdit{before: was}
		a.orderEdits[pid] = e
	}
	e.moves = append(e.moves, orderMove{songs, before})
	if len(e.moves) == 1 {
		a.sendMove(pid, e)
	}
	a.redraw()
}

// reorderTracks moves songs in pl, as listed, and reports whether that
// changed their order. Its list is a new one: the player may be playing the
// old.
func reorderTracks(pl *netease.Playlist, songs []int64, before int64) bool {
	ids := make([]int64, len(pl.Tracks))
	at := make(map[int64]int, len(ids))
	for i := range pl.Tracks {
		ids[i] = pl.Tracks[i].ID
		at[ids[i]] = i
	}
	order, ok := netease.MoveIDs(ids, songs, before)
	if !ok || slices.Equal(order, ids) {
		return false
	}
	tracks := make([]netease.Track, len(order))
	for i, id := range order {
		tracks[i] = pl.Tracks[at[id]]
	}
	pl.Tracks = tracks
	return true
}

// sendMove tells NetEase the first of the moves of playlist pid.
func (a *app) sendMove(pid int64, e *orderEdit) {
	gen, ends, m := a.accountGen, a.loginEnds(), e.moves[0]
	go func() {
		// Not as another account.
		select {
		case <-ends:
			return
		default:
		}
		order, err := movePlaylistSongs(pid, m.songs, m.before)
		a.post(func() {
			if gen == a.accountGen && a.orderEdits[pid] == e {
				a.moveAnswered(pid, e, order, err)
			}
		})
	}()
}

// moveAnswered goes on with the moves of playlist pid, or gives them up.
func (a *app) moveAnswered(pid int64, e *orderEdit, order []int64, err error) {
	pl := a.playlists[pid]
	if err != nil {
		delete(a.orderEdits, pid)
		if pl != nil {
			pl.Tracks = inOrderOf(pl.Tracks, e.before)
			a.orderRevision++
		}
		a.toast = "调整顺序失败，已恢复原来的顺序"
		a.reloadOrder(pid)
		return
	}
	e.moves = e.moves[1:]
	if len(e.moves) > 0 {
		a.sendMove(pid, e)
		return
	}
	delete(a.orderEdits, pid)
	if pl != nil && !listedIn(pl.Tracks, order) {
		// Changed elsewhere meanwhile.
		a.reloadOrder(pid)
	}
	// The sidebar's covers may have changed.
	if a.profile != nil {
		a.loadMine(a.profile.UserID)
	}
}

// inOrderOf is tracks in the order before has them, those it has not, as
// liked meanwhile, first.
func inOrderOf(tracks, before []netease.Track) []netease.Track {
	at := make(map[int64]int, len(before))
	for i := range before {
		at[before[i].ID] = i + 1
	}
	out := slices.Clone(tracks)
	slices.SortStableFunc(out, func(x, y netease.Track) int { return at[x.ID] - at[y.ID] })
	return out
}

// reloadOrder asks for playlist pid again, its songs staying meanwhile.
func (a *app) reloadOrder(pid int64) {
	delete(a.playlistAt, pid)
	a.askPlaylist(pid)
}

// listedIn reports whether tracks are in order, songs of it that are not
// listed aside.
func listedIn(tracks []netease.Track, order []int64) bool {
	i := 0
	for _, id := range order {
		if i < len(tracks) && tracks[i].ID == id {
			i++
		}
	}
	return i == len(tracks)
}
