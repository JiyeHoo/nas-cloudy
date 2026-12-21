package app

import (
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// What is left of a batch of hearts is not sent as another account (#120).
func TestBatchLikesEndWithLogin(t *testing.T) {
	for _, pause := range []time.Duration{0, 50 * time.Millisecond} {
		a := newTestApp()
		a.profile = &netease.Profile{UserID: 1}
		a.liked = map[int64]bool{}
		oldPause, oldLike := batchLikePause, likeSong
		started, gate := make(chan int64, 9), make(chan bool)
		batchLikePause = pause
		likeSong = func(id int64, _ bool) error { started <- id; <-gate; return nil }
		a.likeAll([]netease.Track{{ID: 1}, {ID: 2}, {ID: 3}})
		<-started
		a.nextLogin()
		gate <- true
		select {
		case id := <-started:
			t.Errorf("pause %v: song %d went to the next account", pause, id)
			gate <- true
		case <-time.After(300 * time.Millisecond):
		}
		batchLikePause, likeSong = oldPause, oldLike
	}
}

// A batch goes through while the login stays.
func TestBatchLikesSendAll(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	a.liked = map[int64]bool{}
	oldPause, oldLike := batchLikePause, likeSong
	defer func() { batchLikePause, likeSong = oldPause, oldLike }()
	started := make(chan int64, 9)
	batchLikePause = time.Millisecond
	likeSong = func(id int64, _ bool) error { started <- id; return nil }
	a.likeAll([]netease.Track{{ID: 1}, {ID: 2}, {ID: 3}})
	for want := int64(1); want <= 3; want++ {
		select {
		case id := <-started:
			if id != want {
				t.Fatalf("sent %d, not %d", id, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("song %d was not sent", want)
		}
	}
}

// A playlist made as the account changes is not shown to the next, nor are
// songs added to it as that account.
func TestPlaylistCreatedForEarlierLogin(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	old := addToPlaylist
	defer func() { addToPlaylist = old }()
	added := make(chan int64, 1)
	addToPlaylist = func(pid int64, _ ...int64) error { added <- pid; return nil }
	a.naming.open, a.naming.busy = true, true
	gen := a.accountGen
	a.nextLogin()
	a.playlistCreated(gen, &netease.Playlist{ID: 9}, nil, &netease.Track{ID: 1}, nil)
	if len(a.mine) != 0 || a.playlists[9] != nil || a.naming.open || a.naming.busy {
		t.Fatal("the next account has the earlier one's playlist")
	}
	select {
	case <-added:
		t.Fatal("a song was added as the next account")
	case <-time.After(100 * time.Millisecond):
	}

	a.naming.busy = true
	a.playlistCreated(a.accountGen, &netease.Playlist{ID: 9}, nil, &netease.Track{ID: 1}, nil)
	select {
	case pid := <-added:
		if pid != 9 || len(a.mine) != 1 || a.route.id != 9 {
			t.Fatalf("added to %d, mine %d, route %+v", pid, len(a.mine), a.route)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the song was not added to the playlist made for it")
	}
}
