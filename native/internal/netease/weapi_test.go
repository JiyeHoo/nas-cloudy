package netease

import (
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
)

// Hearts, and songs put in playlists and taken out, go to the website's
// weapi in the session: through the eapi NetEase answered 200 and took them
// back a day later (#161, #197).
func TestLibraryWritesGoToWeapi(t *testing.T) {
	oldTransport, oldJar := http.DefaultTransport, httpClient.Jar
	defer func() { http.DefaultTransport, httpClient.Jar = oldTransport, oldJar }()
	httpClient.Jar, _ = cookiejar.New(nil)
	httpClient.Jar.SetCookies(siteURL, []*http.Cookie{{Name: "MUSIC_U", Value: "session", Path: "/"}, {Name: "__csrf", Value: "c5rf", Path: "/"}})
	var paths []string
	codes := []string{}
	http.DefaultTransport = songContextTransport(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		if r.Method != "POST" || r.URL.Host != "music.163.com" || r.URL.Query().Get("csrf_token") != "c5rf" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		if r.Header.Get("User-Agent") != UserAgent || !strings.Contains(r.Header.Get("Cookie"), "MUSIC_U=session") {
			t.Errorf("headers %v", r.Header)
		}
		if err := r.ParseForm(); err != nil || r.PostForm.Get("params") == "" || len(r.PostForm.Get("encSecKey")) != 256 {
			t.Errorf("form %v", r.PostForm)
		}
		code := codes[0]
		codes = codes[1:]
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":` + code + `}`)), Request: r}, nil
	})
	const like, tracks = "/weapi/song/like", "/weapi/playlist/manipulate/tracks"
	for _, c := range []struct {
		name  string
		do    func() error
		codes []string
		path  string
		err   func(error) bool
	}{
		{"like", func() error { return Like(1, true) }, []string{"200"}, like, func(err error) bool { return err == nil }},
		{"unlike", func() error { return Like(1, false) }, []string{"200"}, like, func(err error) bool { return err == nil }},
		{"like refused", func() error { return Like(1, true) }, []string{"-460"}, like, func(err error) bool { return err != nil && Reason(err) == "" }},
		// #234: the liked songs full say so, not "try again later".
		{"like full", func() error { return Like(1, true) }, []string{`400,"msg":"歌单已满"`}, like, func(err error) bool { return Reason(err) == "歌单已满" }},
		{"like refused, message", func() error { return Like(1, true) }, []string{`524,"message":"当前环境异常"`}, like, func(err error) bool { return Reason(err) == "当前环境异常" }},
		{"add", func() error { return AddToPlaylist(9, 1, 2) }, []string{"200"}, tracks, func(err error) bool { return err == nil }},
		{"add taken the second time", func() error { return AddToPlaylist(9, 1, 2) }, []string{"512", "200"}, tracks, func(err error) bool { return err == nil }},
		{"add again", func() error { return AddToPlaylist(9, 1) }, []string{"502"}, tracks, func(err error) bool { return errors.Is(err, ErrInPlaylist) }},
		{"add refused", func() error { return AddToPlaylist(9, 1) }, []string{"-460"}, tracks, func(err error) bool { return err != nil }},
		{"remove", func() error { return RemoveFromPlaylist(9, 1) }, []string{"200"}, tracks, func(err error) bool { return err == nil }},
	} {
		paths, codes = nil, c.codes
		want := len(c.codes)
		if err := c.do(); !c.err(err) {
			t.Errorf("%s: %v", c.name, err)
		}
		if len(paths) != want {
			t.Errorf("%s: asked %v", c.name, paths)
		}
		for _, p := range paths {
			if p != c.path {
				t.Errorf("%s went to %s", c.name, p)
			}
		}
	}
}
