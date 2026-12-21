package app

import (
	"errors"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// What the home page showed one listener does not come back for the next:
// not from a load still on its way, nor where the next load fails (#143).
func TestHomeOfEarlierLogin(t *testing.T) {
	old := fetchHome
	defer func() { fetchHome = old }()
	fetchHome = func(bool) homeReply { return homeReply{err: errors.New("offline")} }

	reply := func(id int64) homeReply {
		return homeReply{
			charts: []netease.Playlist{{ID: 1}},
			rec:    []netease.Playlist{{ID: id}},
			daily:  []netease.Track{{ID: id}},
		}
	}
	a := newTestApp()
	a.loadHome()
	a.homeAnswered(a.homeGen, time.Now(), reply(100))
	if len(a.daily) != 1 || a.homeLoading {
		t.Fatal("the home page did not load")
	}

	a.loadHome()
	late := a.homeGen
	a.signedIn(nil)
	if len(a.daily) != 0 || len(a.recPlaylists) != 0 {
		t.Fatal("the earlier login's songs still show")
	}
	a.homeAnswered(late, time.Now(), reply(100))
	if len(a.daily) != 0 || len(a.recPlaylists) != 0 {
		t.Fatal("a late reply brought the earlier login's songs back")
	}
	if !a.homeLoading {
		t.Fatal("a late reply ended the load of the next login")
	}
	a.homeAnswered(a.homeGen, time.Now(), homeReply{err: errors.New("offline")})
	if len(a.daily) != 0 || a.homeLoading {
		t.Fatal("a load that failed left the earlier login's songs, or goes on")
	}

	a.homeAnswered(a.homeGen, time.Now(), reply(200))
	if len(a.daily) != 1 || a.daily[0].ID != 200 {
		t.Fatalf("daily %+v", a.daily)
	}
}
