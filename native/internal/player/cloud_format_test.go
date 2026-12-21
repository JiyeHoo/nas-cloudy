package player

import (
	"context"
	"errors"
	"slices"
	"testing"

	"netease-music-mygo/internal/netease"
)

// A cloud drive's song of a type the player cannot take is said so, and
// skipped: it stopped playback on "unsupported format ape" (#88).
func TestCloudUnsupportedTypeSkipped(t *testing.T) {
	old := songURL
	defer func() { songURL = old }()
	songURL = func(ctx context.Context, id int64, level string) (*netease.Stream, error) {
		return nil, &netease.UnsupportedFormatError{Type: "ape"}
	}
	_, _, err := (&Player{}).openContext(context.Background(), netease.Track{ID: 1}, "exhigh")
	var format *UnsupportedError
	if !errors.As(err, &format) || format.Format != "APE" {
		t.Fatalf("%v, want APE unsupported", err)
	}
	if !unplayable(err) {
		t.Error("not skipped")
	}
	if _, again := retryWait(err, 0); again {
		t.Error("fetched again")
	}
}

// What the cache keeps, it finds again when it prunes.
func TestCacheKeepsStreamTypes(t *testing.T) {
	for _, typ := range netease.StreamTypes {
		if !keepable("exhigh", typ) {
			t.Errorf("%s not kept", typ)
		}
	}
	if keepable("exhigh", "ape") || slices.Contains(netease.StreamTypes, "") {
		t.Error("kept what the player cannot take")
	}
}
