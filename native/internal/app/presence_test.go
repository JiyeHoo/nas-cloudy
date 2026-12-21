package app

import (
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

func TestPresenceOf(t *testing.T) {
	now := time.Now()
	tr := &netease.Track{ID: 1, Name: "歌", Duration: 240000, Artists: []netease.Artist{{Name: "甲"}, {Name: "乙"}},
		Album: netease.Album{Name: "专辑", PicURL: "http://p1.music.126.net/a.jpg"}}
	a := presenceOf(tr, time.Minute, 1, now)
	if a.Title != "歌" || a.Artists != tr.ArtistNames() || a.Album != "专辑" || a.Cover != "https://p1.music.126.net/a.jpg?param=512y512" {
		t.Errorf("%+v", a)
	}
	if !a.Start.Equal(now.Add(-time.Minute)) || !a.End.Equal(now.Add(3*time.Minute)) {
		t.Errorf("from %v to %v", a.Start.Sub(now), a.End.Sub(now))
	}
	// A single names its album no more.
	single := *tr
	single.Album.Name = single.Name
	if a := presenceOf(&single, 0, 1, now); a.Album != "" {
		t.Errorf("album %q", a.Album)
	}
	// Faster, it ends sooner.
	if a := presenceOf(tr, time.Minute, 1.5, now); !a.End.Equal(now.Add(2 * time.Minute)) {
		t.Errorf("at 1.5 times ends in %v", a.End.Sub(now))
	}
	// A cover on this computer is not shown.
	tr.Album.PicURL = `C:\music\cover.jpg`
	if a := presenceOf(tr, 0, 1, now); a.Cover != "" {
		t.Errorf("cover %q", a.Cover)
	}
}
