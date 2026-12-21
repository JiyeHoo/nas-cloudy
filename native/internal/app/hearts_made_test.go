package app

import (
	"path/filepath"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// A heart NetEase took and later took back by itself is told once, across
// a restart; one taken away here, and another account's, are not.
func TestHeartsTakenBackAreNoticed(t *testing.T) {
	path, old := filepath.Join(t.TempDir(), "hearts-made.json"), heartsPath
	heartsPath = func() (string, error) { return path, nil }
	defer func() { heartsPath = old }()

	start := time.Unix(1_790_000_000, 0)
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 2}
	a.heartMade(9, true, start)
	a.profile = &netease.Profile{UserID: 1}
	for _, id := range []int64{1, 2, 3} {
		a.heartMade(id, true, start)
	}
	a.heartMade(3, false, start)
	if gone := a.heartsGone(map[int64]bool{}, start.Add(10*time.Second)); len(gone) != 0 {
		t.Fatalf("told at once: %v", gone)
	}

	a = newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	gone := a.heartsGone(map[int64]bool{1: true}, start.Add(5*time.Hour))
	if len(gone) != 1 || gone[0].Song != 2 {
		t.Fatalf("gone %v, want song 2", gone)
	}
	if gone := a.heartsGone(map[int64]bool{1: true}, start.Add(6*time.Hour)); len(gone) != 0 {
		t.Fatalf("told again: %v", gone)
	}
}
