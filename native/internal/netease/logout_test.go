package netease

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func sessionIn(jar http.CookieJar) string {
	for _, c := range jar.Cookies(siteURL) {
		if c.Name == "MUSIC_U" {
			return c.Value
		}
	}
	return ""
}

// Signing out forgets the session before NetEase has answered, and the
// answer, however late, does not touch the next listener's.
func TestLogoutForgetsAtOnce(t *testing.T) {
	keys := &fakeKeychain{secrets: map[string][]byte{}}
	useFakeKeychain(t, keys)
	jar, transport := httpClient.Jar, httpClient.Transport
	defer func() { httpClient.Jar, httpClient.Transport = jar, transport }()
	httpClient.Jar, _ = cookiejar.New(nil)
	asked, answer, done := make(chan string, 1), make(chan bool), make(chan bool)
	httpClient.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		sent := ""
		if c, err := r.Cookie("MUSIC_U"); err == nil {
			sent = c.Value
		}
		asked <- sent
		<-answer
		return &http.Response{
			StatusCode: 200, Request: r,
			Header: http.Header{"Set-Cookie": {"MUSIC_U=; Max-Age=0; Path=/"}},
			Body:   closing{strings.NewReader(`{"code":200}`), done},
		}, nil
	})

	signIn := func(value string) {
		httpClient.Jar.SetCookies(siteURL, []*http.Cookie{{Name: "MUSIC_U", Value: value, Path: "/"}})
		if err := SaveSession(); err != nil {
			t.Fatal(err)
		}
	}
	signIn("first")
	Logout()
	if sessionIn(httpClient.Jar) != "" || len(keys.secrets) != 0 {
		t.Fatal("the session is kept until NetEase answers")
	}
	if sent := <-asked; sent != "first" {
		t.Fatalf("NetEase was told to end %q", sent)
	}
	signIn("second")
	close(answer)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the answer was not read")
	}
	if sessionIn(httpClient.Jar) != "second" || len(keys.secrets) != 1 {
		t.Fatal("signing out late took the next listener's session")
	}
}

// closing tells done as it is closed.
type closing struct {
	io.Reader
	done chan bool
}

func (c closing) Close() error { close(c.done); return nil }
