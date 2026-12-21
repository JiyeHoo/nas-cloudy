package netease

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// The cloud drive's AAC and WMA play below lossless; a lossless level
// still turns them down, for SongURLContext to ask again at exhigh; what
// the player cannot take at all says what it is (#88).
func TestStreamTypes(t *testing.T) {
	for _, tc := range []struct {
		typ, level string
		ok         bool
	}{
		{"mp3", "exhigh", true}, {"flac", "lossless", true}, {"wav", "hires", true},
		{"m4a", "exhigh", true}, {"aac", "standard", true}, {"wma", "higher", true},
		{"m4a", "lossless", false}, {"aac", "hires", false},
		{"ape", "exhigh", false}, {"ogg", "standard", false},
	} {
		st, err := streamFromSongURLData(200, songURLData{URL: "https://audio.test/s", Type: tc.typ, Code: 200}, tc.level)
		if tc.ok {
			if err != nil || st.Type != tc.typ {
				t.Errorf("%s at %s: %v, %v", tc.typ, tc.level, st, err)
			}
			continue
		}
		var format *UnsupportedFormatError
		if !errors.As(err, &format) || format.Type != tc.typ || !errors.Is(err, errUnsupportedFormat) {
			t.Errorf("%s at %s: %v, want it unsupported", tc.typ, tc.level, err)
		}
	}
}

// Asked for losslessly, a cloud drive's M4A, answered as M4A at every
// level, plays at exhigh; a song of the catalog answered as M4A only
// losslessly still plays as its exhigh MP3.
func TestLosslessM4AFallsBack(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	for _, tc := range []struct{ then, want string }{{"m4a", "m4a"}, {"mp3", "mp3"}} {
		calls := 0
		http.DefaultTransport = songContextTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			typ := "m4a"
			if calls > 1 {
				typ = tc.then
			}
			body := `{"code":200,"data":[{"code":200,"url":"https://audio.test/s","type":"` + typ + `"}]}`
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
		})
		st, err := SongURL(1, "lossless")
		if err != nil || st.Type != tc.want {
			t.Errorf("then %s: %v, %v; want %s", tc.then, st, err, tc.want)
		}
	}
}
