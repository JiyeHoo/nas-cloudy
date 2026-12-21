package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/recognition"
)

// hearNothing has recognitions wait until they are cancelled, and sends the
// source of each started.
func hearNothing(t *testing.T) chan recognition.Source {
	started := make(chan recognition.Source, 8)
	old := recognizeSong
	t.Cleanup(func() { recognizeSong = old })
	recognizeSong = func(ctx context.Context, source recognition.Source, _ func(recognition.Progress)) ([]recognition.Result, error) {
		started <- source
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return started
}

// The button opens the dialog and listens at once, and dismissing it stops.
func TestSongRecognitionDismissesCapture(t *testing.T) {
	if !recognition.Available {
		t.Skip("system audio capture is available on Windows")
	}
	started := hearNothing(t)
	a := newTestApp()
	tt := ui.NewTester(a.view, 900, 600)
	tt.SetScale(0.25)
	if err := tt.Click("听歌识曲"); err != nil {
		t.Fatal(err)
	}
	if source := <-started; source != recognition.System || !a.songRecognition.open || a.songRecognition.cancel == nil {
		t.Fatalf("open=%v, listening to %v", a.songRecognition.open, source)
	}
	ctx := a.songRecognition.request
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.songRecognition.open || a.songRecognition.cancel != nil || ctx.Err() != context.Canceled {
		t.Fatal("Escape should close the dialog and cancel recognition")
	}
}

// Choosing the microphone stops listening to the system and listens to it.
func TestSongRecognitionChangesSource(t *testing.T) {
	if !recognition.Available {
		t.Skip("system audio capture is available on Windows")
	}
	started := hearNothing(t)
	a := newTestApp()
	a.songRecognition.open = true
	a.startSongRecognition()
	if <-started != recognition.System {
		t.Fatal("did not listen to the system first")
	}
	before := a.songRecognition.request
	tt := ui.NewTester(a.view, 900, 600)
	tt.SetScale(0.25)
	settle(tt)
	if err := tt.Click("麦克风"); err != nil {
		t.Fatal(err)
	}
	if source := <-started; source != recognition.Microphone || before.Err() != context.Canceled || !a.settings.RecognizeMic {
		t.Fatalf("listening to %v, the system's %v", source, before.Err())
	}
	a.closeSongRecognition()
}

// What Cloudy itself plays, heard, is said to be.
func TestSongRecognitionHearsCloudy(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 19, Name: "Test song", Duration: 120000}})
	found := []recognition.Result{{Track: netease.Track{ID: 19}}}
	a.songRecognized(recognition.System, found, nil, false)
	if a.songRecognition.note != "" {
		t.Fatal("a song that does not play was said to")
	}
	a.pl.Hold(5 * time.Second)
	a.songRecognized(recognition.System, found, nil, false)
	if a.songRecognition.note == "" {
		t.Fatal("the song playing was not said to be it")
	}
}

// Playing a match starts at the recognized position even when it is the current song.
func TestSongRecognitionPlaysMatchedPosition(t *testing.T) {
	if !recognition.Available {
		t.Skip("system audio capture is available on Windows")
	}
	a := newTestApp()
	track := netease.Track{ID: 19, Name: "Test song", Duration: 120000}
	a.pl.Cue([]netease.Track{track})
	a.pl.Hold(5 * time.Second)
	at := 45020 * time.Millisecond
	a.songRecognition.open = true
	a.songRecognition.results = []recognition.Result{{Track: track, Start: &at}}
	tt := ui.NewTester(a.view, 900, 600)
	tt.SetScale(0.25)
	settle(tt)
	if err := tt.Click("从 0:45 播放 Test song"); err != nil {
		t.Fatal(err)
	}
	if a.songRecognition.open || a.pl.Position() != at {
		t.Fatalf("click left dialog open=%v, position=%v, want %v", a.songRecognition.open, a.pl.Position(), at)
	}
}

// Playing a match goes on from where the song has got to since it was heard.
func TestSongRecognitionCatchesUp(t *testing.T) {
	a := newTestApp()
	track := netease.Track{ID: 19, Name: "Test song", Duration: 120000}
	a.pl.Cue([]netease.Track{track})
	a.pl.Hold(5 * time.Second)
	at := 45 * time.Second
	a.playRecognized(recognition.Result{Track: track, Start: &at, HeardAt: time.Now().Add(-10 * time.Second)})
	if p := a.pl.Position(); p < 55*time.Second || p > 57*time.Second {
		t.Fatalf("position %v, want about 55s", p)
	}
}

// A match is asked without the account, so a member's VIP songs came greyed
// and could not be played (1.4.1): they take what the listener may play.
func TestSongRecognitionTakesTheListenersPrivileges(t *testing.T) {
	defer func(f func([]int64) ([]netease.Track, error)) { privilegeDetails = f }(privilegeDetails)
	privilegeDetails = func(ids []int64) ([]netease.Track, error) {
		return []netease.Track{{ID: 19, Name: "Full name", Privilege: &netease.Privilege{ID: 19, Pl: 320000}}}, nil
	}
	asked := &netease.Privilege{ID: 19}
	tracks := recognizedTracks(context.Background(), []recognition.Result{
		{Track: netease.Track{ID: 19, Name: "Short", Fee: 1, Privilege: asked}},
		{Track: netease.Track{ID: 20, Name: "Not answered"}},
	})
	if !tracks[0].Playable() || tracks[0].Name != "Full name" || tracks[1].Name != "Not answered" {
		t.Fatalf("tracks=%+v", tracks)
	}
}

// A found song's cover, name and artists open their pages, the dialog closed.
func TestSongRecognitionOpensPages(t *testing.T) {
	if !recognition.Available {
		t.Skip("system audio capture is available on Windows")
	}
	track := netease.Track{ID: 19, Name: "Found song", Duration: 120000,
		Artists: []netease.Artist{{ID: 5, Name: "Found artist"}}, Album: netease.Album{ID: 7, Name: "Found album"}}
	for label, want := range map[string]route{
		"查看专辑 Found album": {page: pageAlbum, id: 7},
		"Found song":       {page: pageAlbum, id: 7},
		"Found artist":     {page: pageArtist, id: 5},
	} {
		a := newTestApp()
		a.albums[7] = &albumData{}
		a.artists[5] = &artistData{}
		a.songRecognition.open = true
		a.songRecognition.results = []recognition.Result{{Track: track}}
		tt := ui.NewTester(a.view, 900, 600)
		tt.SetScale(0.25)
		settle(tt)
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if a.songRecognition.open || a.route != want {
			t.Fatalf("%s: open=%v, route=%+v, want %+v", label, a.songRecognition.open, a.route, want)
		}
	}
}

// A greyed found song can be pressed: NetEase is asked again, and says why
// it does not play rather than nothing happening.
func TestSongRecognitionGreyIsAsked(t *testing.T) {
	if !recognition.Available {
		t.Skip("system audio capture is available on Windows")
	}
	a := newTestApp()
	a.songRecognition.open = true
	a.songRecognition.results = []recognition.Result{{Track: netease.Track{ID: 19, Name: "VIP song", Fee: 1}}}
	tt := ui.NewTester(a.view, 900, 600)
	tt.SetScale(0.25)
	settle(tt)
	if err := tt.Click("播放 VIP song"); err != nil {
		t.Fatal(err)
	}
	if !a.songRecognition.open || !tt.HasText("这首歌需要 VIP 才能播放") {
		t.Fatalf("open=%v, and no word of why it does not play", a.songRecognition.open)
	}
}

// Songs recognized are kept, the latest first, each once and no more than
// the limit, and can be cleared with a second click.
func TestRecognizedSongsKept(t *testing.T) {
	if !recognition.Available {
		t.Skip("system audio capture is available on Windows")
	}
	a := newTestApp()
	for i := range recognizedLimit + 5 {
		a.rememberRecognized(netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("Song %d", i+1)}, time.Now())
	}
	a.rememberRecognized(netease.Track{ID: 10, Name: "Song 10"}, time.Now())
	songs := a.recognized.songs
	if len(songs) != recognizedLimit || songs[0].Track.ID != 10 || songs[1].Track.ID != recognizedLimit+5 {
		t.Fatalf("%d songs, first %+v", len(songs), songs[0].Track)
	}
	a.songRecognition.open = true
	tt := ui.NewTester(a.view, 900, 600)
	tt.SetScale(0.25)
	settle(tt)
	if err := tt.Click("识曲记录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for range 2 {
		for _, label := range []string{"清空记录", "再点一次清空"} {
			if err := tt.Click(label); err == nil {
				break
			}
		}
		tt.Frame()
	}
	if len(a.recognized.songs) != 0 || !a.songRecognition.open {
		t.Fatalf("%d songs left", len(a.recognized.songs))
	}
}

// The dialog closed from its records opens to listen.
func TestRecognitionOpensToListen(t *testing.T) {
	if !recognition.Available {
		t.Skip("system audio capture is available on Windows")
	}
	started := hearNothing(t)
	a := newTestApp()
	a.songRecognition.open, a.recognized.open = true, true
	tt := ui.NewTester(a.view, 900, 600)
	tt.SetScale(0.25)
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if err := tt.Click("听歌识曲"); err != nil {
		t.Fatal(err)
	}
	<-started
	if !a.songRecognition.open || a.recognized.open {
		t.Fatalf("open=%v, records=%v", a.songRecognition.open, a.recognized.open)
	}
	a.closeSongRecognition()
}

// A found song joins the records as it is found.
func TestRecognizedSongRemembered(t *testing.T) {
	a := newTestApp()
	a.songRecognized(recognition.Microphone, []recognition.Result{{Track: netease.Track{ID: 19}}, {Track: netease.Track{ID: 20}}}, nil, false)
	if songs := a.recognized.songs; len(songs) != 1 || songs[0].Track.ID != 19 {
		t.Fatalf("songs=%+v", songs)
	}
}
