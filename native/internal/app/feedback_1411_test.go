package app

import (
	"testing"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

// The badge under the progress names what plays as the file is, not only
// as NetEase's level says: its "lossless" 24-bit or 96 kHz is Hi-Res.
func TestQualityTier(t *testing.T) {
	for _, tc := range []struct {
		level      string
		rate, bits int
		want       string
	}{
		{"exhigh", 44100, 0, ""},
		{"lossless", 0, 0, ""}, // not decoded yet
		{"lossless", 44100, 16, "无损"},
		{"lossless", 48000, 16, "无损"},
		{"lossless", 44100, 24, "Hi-Res"},
		{"lossless", 96000, 24, "Hi-Res"},
		{"hires", 0, 0, "Hi-Res"},
		{"hires", 44100, 16, "Hi-Res"},
		{"jymaster", 44100, 16, "超清母带"},
		{"hires", 2822400, 1, "Hi-Res"}, // DSD
	} {
		got, ink := qualityTier(&netease.Stream{Level: tc.level}, tc.rate, tc.bits)
		if got != tc.want {
			t.Errorf("%s %d Hz %d bit: %q, want %q", tc.level, tc.rate, tc.bits, got, tc.want)
		}
		if got != "" && ink.A == 0 {
			t.Errorf("%s: no color", got)
		}
	}
	if got, _ := qualityTier(nil, 44100, 16); got != "" {
		t.Errorf("no stream: %q", got)
	}
	_, li := qualityTier(&netease.Stream{Level: "lossless"}, 44100, 16)
	_, hi := qualityTier(&netease.Stream{Level: "hires"}, 0, 0)
	_, mi := qualityTier(&netease.Stream{Level: "jymaster"}, 0, 0)
	if li == hi || hi == mi || li == mi {
		t.Error("无损, Hi-Res and 超清母带 share a color")
	}
}

// In the smallest window the analysis leaves the lyrics out and its type
// never runs into the next: the readings' names fit their columns, the
// meters' names their rows (#98).
func TestAnalysisFitsSmallestWindow(t *testing.T) {
	top := float32(110)
	s, tall := analysisScale(880, 580, top)
	if tall != anTightH {
		t.Errorf("smallest window: tall %v, want %v (no lyrics)", tall, float32(anTightH))
	}
	if s < 0.5 {
		t.Errorf("smallest window: scale %v", s)
	}
	if s2, tall2 := analysisScale(1180, 780, top); tall2 != anH || s2 < anTight {
		t.Errorf("default window: scale %v tall %v, want the lyrics", s2, tall2)
	}
	for _, sc := range []float32{0.4, 0.45, 0.52, 0.6, 0.7, 0.9} {
		small := func(size float32) float32 { return max(size*anFloor(sc), size*sc) }
		// Four CJK characters, about a size each, bold.
		if w, col := 4.1*small(11.5), (anReadX[1]-anReadX[0])*sc; w > col {
			t.Errorf("scale %v: a reading's name %v wide, its column %v", sc, w, col)
		}
		if h, row := 1.25*small(12.5), float32(anMeterGap)*sc; h > row {
			t.Errorf("scale %v: a meter's name %v tall, its row %v", sc, h, row)
		}
	}
}

// Back to a playlist searched, it is as left: its search, its sort and
// where it was scrolled; a page not to be gone back to keeps nothing
// (#100).
func TestBackKeepsPlaylistSearch(t *testing.T) {
	a := newTestApp()
	pl := route{page: pagePlaylist, id: 1}
	ar := route{page: pageArtist, id: 42}
	a.route = pl
	a.plView = plView{route: pl, query: "周杰伦", sort: 2}
	a.pageScroll.Y = 120
	a.pushHistory(a.route)
	a.keepPage()
	a.route = ar
	a.plView = plView{route: ar}
	a.restorePage(pl)
	if a.plView.route != pl || a.plView.query != "周杰伦" || a.plView.sort != 2 {
		t.Fatalf("back: %+v, want the search kept", a.plView)
	}
	if a.restoreY != 120 {
		t.Errorf("back: page at %v, want 120", a.restoreY)
	}
	// Gone from the history, its keep goes too.
	a.history = nil
	a.route = ar
	a.keepPage()
	if len(a.keeps) != 1 || a.keeps[0].route != ar {
		t.Errorf("keeps %+v, want only the page open", a.keeps)
	}
	a.plView = plView{}
	a.restorePage(pl)
	if a.plView.query != "" {
		t.Errorf("a page not to go back to kept its search %q", a.plView.query)
	}
}

// A song plays from the listener's file of it: one that says it is the
// song, or, asked, one of the same title, artist and length (#84).
func TestLocalFileFor(t *testing.T) {
	a := newTestApp()
	song := netease.Track{ID: 7, Name: "晴天", Artists: []netease.Artist{{Name: "周杰伦"}}, Duration: 269000}
	other := netease.Track{ID: 8, Name: "稻香", Artists: []netease.Artist{{Name: "周杰伦"}}, Duration: 223000}
	file := func(name, artist string, ms int64, path string) download.Item {
		return download.Item{Track: netease.Track{ID: downloadFileID(path), Name: name, Artists: []netease.Artist{{Name: artist}}, Duration: ms}, Path: path}
	}
	a.lib.items = []download.Item{
		{Track: netease.Track{ID: 8, Name: "稻香"}, Path: `D:\Music\稻香.flac`},
		file("晴天", "周杰伦", 270500, `D:\Music\晴天.flac`),
		file("晴天", "周杰伦", 300000, `D:\Music\晴天 (Live).flac`),
	}
	a.noteLocalFiles()
	if got := a.localFileFor(other); got != `D:\Music\稻香.flac` {
		t.Errorf("by ID: %q", got)
	}
	if got := a.localFileFor(song); got != "" {
		t.Errorf("by name, not asked: %q", got)
	}
	a.settings.PreferLocal = true
	a.noteLocalFiles()
	if got := a.localFileFor(song); got != `D:\Music\晴天.flac` {
		t.Errorf("by name: %q", got)
	}
	song.Name = "ＷＯＮＤＥＲ"
	a.lib.items = append(a.lib.items, file("wonder", "周杰伦", 269000, `D:\Music\wonder.mp3`))
	a.noteLocalFiles()
	if got := a.localFileFor(song); got != `D:\Music\wonder.mp3` {
		t.Errorf("full-width title: %q", got)
	}
	song.Duration = 200000
	if got := a.localFileFor(song); got != "" {
		t.Errorf("another length: %q", got)
	}
}

// NetEase marks a song, and an album, explicit in a bit of mark; an album
// without its own mark is explicit as a song of it is (#87).
func TestExplicitMark(t *testing.T) {
	if !(&netease.Track{Mark: 17181188096}).Explicit() || (&netease.Track{Mark: 17180139520}).Explicit() {
		t.Error("song mark")
	}
	al := netease.AlbumProfile{Album: netease.Album{Mark: 8192}}
	if al.Explicit() {
		t.Error("clean album explicit")
	}
	al.Songs = []netease.Track{{Mark: 0}, {Mark: 1 << 20}}
	if !al.Explicit() {
		t.Error("album of an explicit song not explicit")
	}
	if !(&netease.AlbumProfile{Album: netease.Album{Mark: 1056768}}).Explicit() {
		t.Error("album mark")
	}
}
