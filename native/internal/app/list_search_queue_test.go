package app

import (
	"testing"

	"netease-music-mygo/internal/netease"
)

// A song found by a search of the list plays among all of the list, sorted
// as it shows (#213); an album opened stays that album.
func TestSearchedSongPlaysInItsList(t *testing.T) {
	song := func(id int64, name, singer string, album int64, ms int64) netease.Track {
		return netease.Track{ID: id, Name: name, Duration: ms, Artists: []netease.Artist{{Name: singer}},
			Album: netease.Album{ID: album, Name: "专辑" + string(rune('A'+album))}}
	}
	list := []netease.Track{song(1, "晴天", "周杰伦", 1, 200000), song(2, "Anchor", "Novo Amor", 2, 300000),
		song(3, "稻香", "周杰伦", 1, 100000), song(3, "稻香", "周杰伦", 1, 100000)}
	ids := func(q []netease.Track) (out []int64) {
		for _, tr := range q {
			out = append(out, tr.ID)
		}
		return
	}
	for _, tc := range []struct {
		name, query string
		sort        int
		album       bool
		pick, at    int
		want        []int64
	}{
		{"unsearched", "", 0, false, 1, 1, []int64{1, 2, 3, 3}},
		{"searched", "周杰伦", 0, false, 1, 2, []int64{1, 2, 3, 3}},
		{"the second of the same song", "稻香", 0, false, 1, 3, []int64{1, 2, 3, 3}},
		{"searched and sorted", "anchor", 3, false, 0, 0, []int64{2, 1, 3, 3}},
		{"searched in an album", "周杰伦", sortAlbum, true, 1, 1, []int64{1, 3, 3}},
	} {
		a := newTestApp()
		a.route = route{page: pagePlaylist, id: 1}
		a.plView = plView{route: a.route, query: tc.query, sort: tc.sort}
		if tc.album {
			a.plView.album = albumKey(&list[0])
		}
		shown := a.listShown(list)
		q, at := a.queueShown(shown, tc.pick)
		if got := ids(q); len(got) != len(tc.want) || at != tc.at {
			t.Errorf("%s: %v at %d, want %v at %d", tc.name, got, at, tc.want, tc.at)
			continue
		}
		for i := range tc.want {
			if q[i].ID != tc.want[i] {
				t.Errorf("%s: %v, want %v", tc.name, ids(q), tc.want)
				break
			}
		}
	}
	if list[0].ID != 1 {
		t.Error("the list's own songs moved")
	}
}

// A click on a song found replaces the queue with the whole list, from it.
func TestClickOnSearchedSongQueuesTheList(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pagePlaylist, id: 1}
	list := []netease.Track{{ID: 1, Name: "晴天", LocalPath: "a"}, {ID: 2, Name: "稻香", LocalPath: "b"}}
	a.plView = plView{route: a.route, query: "稻香"}
	a.playPicked(a.queueShown(a.listShown(list), 0))
	if q := a.pl.Queue(); len(q) != 2 || a.pl.Current() == nil || a.pl.Current().ID != 2 {
		t.Errorf("queue of %d, playing %v", len(q), a.pl.Current())
	}
}
