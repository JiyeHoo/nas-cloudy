package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNASDownloadAndReadback(t *testing.T) {
	lib, err := openLibrary(t.TempDir(), t.TempDir(), "/cloudy/", true)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.root.Close()
	data := append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 1800)...)
	open := func(r *http.Request, id int64, quality string) (*http.Response, downloadMetadata, string, error) {
		return &http.Response{StatusCode: 200, ContentLength: int64(len(data)), Body: io.NopCloser(bytes.NewReader(data))},
			downloadMetadata{ID: id, Name: "海岸", Artist: "乐队", Album: "第一次", Track: 3, Lyrics: "[00:00.00]海岸"}, "mp3", nil
	}
	mux := http.NewServeMux()
	lib.routes(mux, open)
	send := func(method, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if c != nil {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	change := send("PATCH", "/api/settings", `{"directory":"家庭/歌曲"}`, nil)
	if change.Code != 200 {
		t.Fatal(change.Body.String())
	}
	cookie := change.Result().Cookies()[0]
	other := send("GET", "/api/settings", "", nil)
	if strings.Contains(other.Body.String(), "家庭/歌曲") {
		t.Fatal("preference leaked to another browser")
	}
	w := send("POST", "/api/download", `{"id":42,"folder":"{artist}/{album}","name":"{track} - {title}"}`, cookie)
	if w.Code != 201 || !strings.Contains(w.Body.String(), "家庭/歌曲/乐队/第一次/03 - 海岸.mp3") {
		t.Fatal(w.Code, w.Body.String())
	}
	list := send("GET", "/api/local", "", cookie)
	var result struct{ Items []localTrack }
	if err := json.Unmarshal(list.Body.Bytes(), &result); err != nil || len(result.Items) != 1 {
		t.Fatalf("library: %s", list.Body.String())
	}
	tr := result.Items[0]
	if !tr.Downloaded || tr.SongID != 42 || tr.Artist != "乐队" || tr.Name != "海岸" || tr.Track != 3 || tr.LyricsURL == "" {
		t.Fatalf("%+v", tr)
	}
	elsewhere := send("GET", "/api/local", "", nil)
	if err := json.Unmarshal(elsewhere.Body.Bytes(), &result); err != nil || result.Items[0].Downloaded {
		t.Fatal("download folder filter", elsewhere.Body.String())
	}
	req := httptest.NewRequest("GET", strings.TrimPrefix(tr.URL, "."), nil)
	req.Header.Set("Range", "bytes=0-2")
	media := httptest.NewRecorder()
	mux.ServeHTTP(media, req)
	if media.Code != 206 || media.Body.String() != "ID3" {
		t.Fatalf("media: %d %q", media.Code, media.Body.String())
	}
	lyrics := send("GET", strings.TrimPrefix(tr.LyricsURL, "."), "", nil)
	if !strings.Contains(lyrics.Body.String(), "[00:00.00]海岸") {
		t.Fatal(lyrics.Body.String())
	}
	if err = os.Symlink(t.TempDir(), filepath.Join(lib.display, "连出工作区")); err != nil {
		t.Fatal(err)
	}
	escaped := send("PATCH", "/api/settings", `{"directory":"连出工作区/外部"}`, nil)
	if escaped.Code < 400 {
		t.Fatal("external symlink accepted")
	}
	cross := send("DELETE", strings.Replace(strings.TrimPrefix(tr.URL, "."), "/api/local/media", "/api/download", 1), "", nil)
	if cross.Code != 403 {
		t.Fatal("cross-folder deletion", cross.Code)
	}
	deletion := send("DELETE", strings.Replace(strings.TrimPrefix(tr.URL, "."), "/api/local/media", "/api/download", 1), "", cookie)
	if deletion.Code != 200 {
		t.Fatal(deletion.Code, deletion.Body.String())
	}
	removed := send("GET", "/api/local", "", cookie)
	if !strings.Contains(removed.Body.String(), `"items":[]`) {
		t.Fatal(removed.Body.String())
	}

}
func TestSystemDiskDisablesDownloads(t *testing.T) {
	lib, err := openLibrary(t.TempDir(), t.TempDir(), "/", false)
	if err != nil || lib.root != nil || lib.reason == "" {
		t.Fatal(lib, err)
	}
}
