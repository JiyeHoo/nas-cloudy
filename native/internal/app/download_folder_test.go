package app

import (
	"os"
	"path/filepath"
	"testing"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

// Songs queued while the download folder cannot be made are kept, to be
// tried again once it can (#125).
func TestDownloadsWaitForFolder(t *testing.T) {
	a := queueDownloadApp(t)
	good := a.settings.DownloadFolder
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a.settings.DownloadFolder = filepath.Join(file, "sub")
	for i := int64(1); i <= 3; i++ {
		a.dl.queue.add(qsong(i, "x"))
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	if _, running := dlRunning(a); running || len(dlWaiting(a)) != 0 || len(dlFailed(a)) != 3 {
		t.Fatalf("running %v, waiting %v, failed %v", running, dlWaiting(a), dlFailed(a))
	}
	if kept, ok := readQueueFile[netease.Track, failedDownload](a.downloadQueuePath()); !ok || len(kept.Failed) != 3 {
		t.Fatalf("kept %+v", kept)
	}

	a.settings.DownloadFolder = good
	a.retryDownloads()
	if tr, running := dlRunning(a); !running || tr.ID != 1 || !sameIDs(dlWaiting(a), []int64{2, 3}) || len(dlFailed(a)) != 0 {
		t.Fatalf("running %v %v, waiting %v, failed %v", running, tr.ID, dlWaiting(a), dlFailed(a))
	}
	a.dl.queue.reset()
}

// A song that finishes in the folder before the one chosen meanwhile is not
// listed among the new one's, and may be downloaded there (#127).
func TestDownloadFinishesInEarlierFolder(t *testing.T) {
	a := queueDownloadApp(t)
	before := a.settings.DownloadFolder
	a.startDownload(qsong(1, "x"))
	after := filepath.Join(t.TempDir(), "after")
	a.setDownloadFolder(after)
	path := filepath.Join(before, "x.mp3")
	if err := os.WriteFile(path, []byte("ID3"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.finishDownload(download.Item{Track: qsong(1, "x"), Path: path}, nil)
	if len(a.dl.items) != 0 || a.downloadedFile(1) != "" {
		t.Fatalf("listed %+v", a.dl.items)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("the song downloaded is gone")
	}
	a.startDownload(qsong(1, "x"))
	if tr, running := dlRunning(a); !running || tr.ID != 1 {
		t.Fatalf("not downloaded again: %q", a.toast)
	}
	a.dl.queue.reset()

	// Back in its folder, it is listed.
	a.setDownloadFolder(before)
	if len(a.dl.items) != 1 {
		t.Fatalf("not listed in its own folder: %+v", a.dl.items)
	}
}
