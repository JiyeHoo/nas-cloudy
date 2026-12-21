package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type progressRecord struct {
	Type, Path, Error string
	Done, Total       int64
}

func TestStreamingDownload(t *testing.T) {
	for _, mode := range []string{"denied", "complete", "broken", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			lib, err := openLibrary(t.TempDir(), t.TempDir(), "/", true)
			if err != nil {
				t.Fatal(err)
			}
			defer lib.root.Close()
			source, feed := io.Pipe()
			defer source.Close()
			defer feed.Close()
			finished := make(chan struct{})
			mux := http.NewServeMux()
			lib.routes(mux, func(r *http.Request, id int64, quality string) (*http.Response, downloadMetadata, string, error) {
				if mode == "denied" {
					return nil, downloadMetadata{}, "", errors.New("下载授权未通过")
				}
				go func() { <-r.Context().Done(); source.CloseWithError(r.Context().Err()) }()
				return &http.Response{StatusCode: 200, ContentLength: 12, Body: source}, downloadMetadata{Name: "短音频"}, "wav", nil
			})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(finished)
				mux.ServeHTTP(w, r)
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/download", strings.NewReader(`{"id":3}`))
			req.Header.Set("Accept", "application/x-ndjson")
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			dec := json.NewDecoder(resp.Body)
			read := func() progressRecord {
				t.Helper()
				var record progressRecord
				if err := dec.Decode(&record); err != nil {
					t.Fatal(err)
				}
				return record
			}
			if mode == "denied" {
				if resp.StatusCode != 502 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") || read().Error == "" {
					t.Fatal("pre-stream failure")
				}
				return
			}
			first := read()
			if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/x-ndjson") || first.Type != "progress" || first.Total != 12 || first.Done != 0 {
				t.Fatal(resp.Status, first)
			}
			if _, err := feed.Write([]byte("RIFF")); err != nil {
				t.Fatal(err)
			}
			if u := read(); u.Type != "progress" || u.Done != 4 {
				t.Fatalf("missing in-flight progress: %+v", u)
			}
			switch mode {
			case "complete":
				if _, err = feed.Write([]byte{4, 0, 0, 0, 'W', 'A', 'V', 'E'}); err != nil {
					t.Fatal(err)
				}
				feed.Close()
				if end := read(); end.Type != "complete" || end.Path == "" {
					t.Fatal(end)
				}
			case "broken":
				feed.CloseWithError(io.ErrUnexpectedEOF)
				if end := read(); end.Type != "error" || end.Error == "" {
					t.Fatal(end)
				}
			case "cancel":
				cancel()
			}
			select {
			case <-finished:
			case <-time.After(2 * time.Second):
				t.Fatal("download not stopped")
			}
			items, err := os.ReadDir(lib.display + "/音乐")
			if err != nil {
				t.Fatal(err)
			}
			if mode == "complete" && len(items) != 1 || mode != "complete" && len(items) != 0 {
				t.Fatal(items)
			}
		})
	}
}
