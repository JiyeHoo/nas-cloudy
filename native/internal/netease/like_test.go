package netease

import (
	"maps"
	"testing"
)

// /api/radio/like is the private FM's: NetEase took its hearts back hours
// later (#81). A song's heart goes to /api/song/like, all of it as strings.
func TestLikeRequest(t *testing.T) {
	path, data := likeRequest(3408803371, true)
	if path != "/api/song/like" {
		t.Errorf("path %s", path)
	}
	want := map[string]any{"trackId": "3408803371", "like": "true", "time": "3"}
	if !maps.Equal(data, want) {
		t.Errorf("data %v, want %v", data, want)
	}
	if _, data := likeRequest(1, false); data["like"] != "false" {
		t.Errorf("unlike sends %v", data)
	}
}
