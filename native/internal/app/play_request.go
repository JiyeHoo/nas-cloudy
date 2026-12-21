package app

// playRequest is what the listener asked to play before its songs had
// loaded: a radio, a playlist, a podcast, a song shared or looked up. It
// belongs to one login and to the last choice: whatever is asked for or
// chosen since, even the same thing again, takes its place.
type playRequest struct{ gen, choice, account int }

// requestPlay asks to play something still to load, instead of anything
// asked for before.
func (a *app) requestPlay() playRequest {
	a.playGen++
	a.radioStarting = ""
	return playRequest{a.playGen, a.pl.Choice(), a.accountGen}
}

// acceptPlay reports whether what req asked for, loaded now, is still what
// the listener wants to hear.
func (a *app) acceptPlay(req playRequest) bool {
	return req.gen == a.playGen && req.choice == a.pl.Choice() && req.account == a.accountGen
}

// playlistPlay is a playlist to play once it has loaded.
type playlistPlay struct {
	id  int64
	req playRequest
}

// wantsPlaylist reports whether playlist id is to play once it has loaded.
func (a *app) wantsPlaylist(id int64) bool {
	return a.playlistPlay != nil && a.playlistPlay.id == id
}

// playWanted plays playlist id, loaded now, if the listener asked to and
// chose nothing else since.
func (a *app) playWanted(id int64) {
	if !a.wantsPlaylist(id) {
		return
	}
	req := a.playlistPlay.req
	a.playlistPlay = nil
	if pl := a.playlists[id]; pl != nil && a.acceptPlay(req) {
		a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
	}
}
