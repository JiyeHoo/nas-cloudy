package netease

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// The user agent names the client the header does: with the iPhone app's and
// a Windows header NetEase refused every song's address with -460.
func TestEapiUserAgentMatchesClient(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	var ua, cookie string
	http.DefaultTransport = songContextTransport(func(r *http.Request) (*http.Response, error) {
		ua, cookie = r.Header.Get("User-Agent"), r.Header.Get("Cookie")
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":200}`)), Request: r}, nil
	})
	if err := eapiOK("/api/test", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	appver := eapiClient["appver"]
	if !strings.Contains(cookie, "os=pc") || !strings.Contains(cookie, "appver="+appver) {
		t.Fatalf("cookie %s", cookie)
	}
	if !strings.Contains(ua, "Windows NT") || !strings.HasSuffix(ua, "NeteaseMusicDesktop/"+appver) {
		t.Errorf("user agent %s", ua)
	}
}
