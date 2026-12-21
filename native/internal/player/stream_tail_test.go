package player

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// A reader that jumped near the end of a song still coming in ends there,
// when the connection ahead has brought in the rest, without waiting for
// the head to bring in all that lies before (#123).
func TestJumpToTailEndsWithoutHead(t *testing.T) {
	body := make([]byte, 1<<20)
	rand.New(rand.NewSource(1)).Read(body)
	headBlocked := make(chan struct{})
	defer close(headBlocked)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rng := r.Header.Get("Range"); rng != "" {
			s, _, _ := strings.Cut(strings.TrimPrefix(rng, "bytes="), "-")
			from, _ := strconv.Atoi(s)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(body)-1, len(body)))
			w.Header().Set("Content-Length", strconv.Itoa(len(body)-from))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(body[from:])
			return
		}
		// The head sends the start of the song, then nothing more for now:
		// a slow connection.
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		w.Write(body[:4096])
		w.(http.Flusher).Flush()
		select {
		case <-headBlocked:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	c := NewCache(t.TempDir(), 1<<30)
	dl := c.download(14, &netease.Stream{URL: srv.URL, Size: int64(len(body)), Level: "exhigh", Type: "mp3"})
	defer dl.Close()
	if !dl.waitAt(0, 4096) {
		t.Fatal("head brought nothing in")
	}

	from := int64(len(body) - 3000)
	r := &downloadReader{d: dl, pos: from, rebuffer: true}
	done := make(chan []byte, 1)
	go func() {
		got, _ := io.ReadAll(r)
		done <- got
	}()
	select {
	case got := <-done:
		if !bytes.Equal(got, body[from:]) {
			t.Fatalf("read %d bytes of the tail's %d", len(got), len(body)-int(from))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the tail is in, yet the reader waits for the head")
	}
}
