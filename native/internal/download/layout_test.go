package download

import (
	"path/filepath"
	"testing"

	"netease-music-mygo/internal/netease"
)

// Downloads go in folders of their artist or album, named as asked; what a
// song has not drops out cleanly (#83).
func TestLayoutRelPath(t *testing.T) {
	tr := netease.Track{Name: "晴天", Artists: []netease.Artist{{Name: "周杰伦"}, {Name: "某人"}}, Album: netease.Album{Name: "叶惠美"}, No: 3}
	j := filepath.Join
	for _, tc := range []struct {
		l    Layout
		want string
	}{
		{Layout{}, "周杰伦, 某人 - 晴天.flac"},
		{Layout{Folder: "{artist}/{album}"}, j("周杰伦", "叶惠美", "周杰伦, 某人 - 晴天.flac")},
		{Layout{Folder: "{album}", Name: "{track} - {title}"}, j("叶惠美", "03 - 晴天.flac")},
		{Layout{Name: "{title} - {artist}"}, "晴天 - 周杰伦, 某人.flac"},
		{Layout{Folder: `{artist}\{album}`, Name: "{disc}-{track} {title}"}, j("周杰伦", "叶惠美", "03 晴天.flac")},
		{Layout{Folder: "Cloudy"}, j("Cloudy", "周杰伦, 某人 - 晴天.flac")},
	} {
		if got := tc.l.RelPath(tr, "flac"); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.l, got, tc.want)
		}
	}
	odd := netease.Track{Name: "A/B: C?", Artists: []netease.Artist{{Name: "CON"}}}
	if got := (Layout{Folder: "{artist}/{album}"}).RelPath(odd, "mp3"); got != j("CON_", "未知专辑", "CON - A-B- C.mp3") {
		t.Errorf("odd names: %q", got)
	}
}
