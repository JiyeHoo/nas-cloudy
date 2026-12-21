package app

import (
	"os"
	"path/filepath"
	"testing"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

// A song that cannot be deleted keeps its lyrics, deleted alone or with
// others (#126); deleted, they go together.
func TestDeleteRefusedKeepsLyrics(t *testing.T) {
	for _, batch := range []bool{false, true} {
		a := testDownloadApp(t)
		// A folder with something in it stands for a file in use: it is
		// refused the same, on every system.
		path := filepath.Join(a.settings.DownloadFolder, "a.mp3")
		if err := os.MkdirAll(filepath.Join(path, "held"), 0o755); err != nil {
			t.Fatal(err)
		}
		lrc := download.LyricsPath(path)
		if err := os.WriteFile(lrc, []byte("[00:00]x"), 0o644); err != nil {
			t.Fatal(err)
		}
		it := download.Item{Track: netease.Track{ID: 8, Name: "a"}, Path: path}
		remove := func() {
			if batch {
				a.deleteDownloadItems([]download.Item{it})
			} else {
				a.confirmDeleteDownload(it.Track)
				a.deleteDownload()
			}
		}
		a.dl.items = []download.Item{it}
		remove()
		if _, err := os.Stat(lrc); err != nil || len(a.dl.items) != 1 {
			t.Fatalf("batch %v: lyrics %v, listed %d: the song was not deleted", batch, err, len(a.dl.items))
		}

		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("ID3"), 0o644); err != nil {
			t.Fatal(err)
		}
		remove()
		if _, err := os.Stat(lrc); !os.IsNotExist(err) {
			t.Fatalf("batch %v: lyrics left behind: %v", batch, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) || len(a.dl.items) != 0 {
			t.Fatalf("batch %v: not deleted: %v, %d listed", batch, err, len(a.dl.items))
		}
	}
}
