package player

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// The cloud drive's AAC plays as it downloads, its index (moov) at the
// file's end included, which Media Foundation seeks to (#88).
func TestCloudAACStreams(t *testing.T) {
	for _, tc := range []struct{ name, typ string }{{"sine.m4a", "m4a"}, {"sine-alac.m4a", "m4a"}, {"sine.aac", "aac"}} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := os.ReadFile("testdata/" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.ServeContent(w, r, tc.name, time.Time{}, bytes.NewReader(b))
			}))
			defer srv.Close()
			c := NewCache(t.TempDir(), 1<<30)
			dl := c.download(7, &netease.Stream{URL: srv.URL, Size: int64(len(b)), Level: "exhigh", Type: tc.typ})
			s, err := openStream(dl, 2000)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			frames, _, power := decodeTone(t, s)
			if frames < 80000 || frames > 95000 || power < 0.001 {
				t.Errorf("%d frames at power %f, want about 88200 of a tone", frames, power)
			}
		})
	}
}
