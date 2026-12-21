package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// channelApp is an app whose settings are kept in a folder of the test's,
// running version, on a system previews are made for.
func channelApp(t *testing.T, version string) *app {
	t.Helper()
	here, enabled, running := previewsHere, updatesEnabled, appVersion
	previewsHere, updatesEnabled = true, func() bool { return true }
	appVersion = func() string { return version }
	t.Cleanup(func() { previewsHere, updatesEnabled, appVersion = here, enabled, running })
	notes := fetchReleaseNotes
	fetchReleaseNotes = func(context.Context, string) (string, error) { return "- 新功能", nil }
	t.Cleanup(func() { fetchReleaseNotes = notes })
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.loaded = true
	a.updates = true
	return a
}

func TestReleaseTag(t *testing.T) {
	for version, want := range map[string]string{
		"1.4.2": "v1.4.2", "v1.4.2": "v1.4.2", "1.4.2-test.1": "v1.4.2-test.1",
		"1.5.0-preview.7": "preview-1.5.0-preview.7",
	} {
		if got := releaseTag(version); got != want {
			t.Errorf("%s: %s, want %s", version, got, want)
		}
	}
}

// The first launch after the update asks for a channel, before it says what
// the update brought, and asks once: closed without an answer, the channel
// stays the releases.
func TestChannelAskedOnce(t *testing.T) {
	a := channelApp(t, "1.4.2")
	a.noteVersion("1.4.2")
	if !a.channel.open || a.whatsNew.open || !a.whatsNew.held {
		t.Fatalf("after the update: %+v, what's new open %v held %v", a.channel, a.whatsNew.open, a.whatsNew.held)
	}
	if loadSettingsFrom(a.settings.path).ChannelAsked {
		t.Error("asked before it was answered")
	}
	a.channelSettled()
	if a.whatsNew.open {
		t.Fatal("says what's new over the question")
	}
	a.channel.open = false // Escape, or a press beside it
	a.channelSettled()
	s := loadSettingsFrom(a.settings.path)
	if !s.ChannelAsked || s.UpdateChannel != "" {
		t.Errorf("closed: asked %v, channel %q", s.ChannelAsked, s.UpdateChannel)
	}
	if !a.whatsNew.open || a.whatsNew.held || a.update.checking {
		t.Errorf("after it: what's new %v, checking %v", a.whatsNew.open, a.update.checking)
	}
	// The next update doesn't ask.
	a.whatsNew.open = false
	a.noteVersion("1.4.3")
	if a.channel.open || !a.whatsNew.open {
		t.Errorf("the next update: asks %v, what's new %v", a.channel.open, a.whatsNew.open)
	}
}

// The previews, chosen in it, are looked for at once; what the update
// brought waits for that too.
func TestChannelChosenChecks(t *testing.T) {
	asked := make(chan struct{}, 1)
	defer fakeUpdateCheck(asked)()
	a := channelApp(t, "1.4.2")
	a.noteVersion("1.4.2")
	tt := ui.NewTester(func(c *ui.Context) { a.channelDialog(c) }, 1000, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("预览版"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确定"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("did not look for a preview")
	}
	if !a.settings.takesPreviews() || !a.settings.ChannelAsked || !mygo.Updater.Prereleases() {
		t.Errorf("channel %q, asked %v, updater %v", a.settings.UpdateChannel, a.settings.ChannelAsked, mygo.Updater.Prereleases())
	}
	if a.whatsNew.open {
		t.Error("says what's new over the check")
	}
	a.update.open = false
	a.channelSettled()
	if !a.whatsNew.open {
		t.Error("what's new never came")
	}
	mygo.Updater.SetPrereleases(false)
}

// A first install isn't asked, and keeps to the channel it came from;
// where there are no previews, or no updates, nobody is.
func TestChannelNotAsked(t *testing.T) {
	for _, tc := range []struct{ version, channel string }{{"1.4.2", ""}, {"1.5.0-preview.3", channelPreview}} {
		a := channelApp(t, tc.version)
		a.settings.loaded = false
		a.noteVersion(tc.version)
		if a.channel.open || a.whatsNew.open || !a.settings.ChannelAsked || a.settings.UpdateChannel != tc.channel {
			t.Errorf("a first install of %s: asks %v, channel %q", tc.version, a.channel.open, a.settings.UpdateChannel)
		}
	}
	a := channelApp(t, "1.4.2")
	previewsHere = false
	a.settings.UpdateChannel = channelPreview
	a.noteVersion("1.4.2")
	if a.channel.open || !a.whatsNew.open || a.settings.takesPreviews() {
		t.Error("asks where there are no previews")
	}
	a = channelApp(t, "1.4.2")
	updatesEnabled = func() bool { return false }
	a.noteVersion("1.4.2")
	if a.channel.open || !a.whatsNew.open {
		t.Error("asks where there are no updates")
	}
	mygo.Updater.SetPrereleases(false)
}

// Only a check the listener asked for, on the releases and from a preview,
// finds an older version.
func TestOnlyTheListenerGoesBack(t *testing.T) {
	for _, tc := range []struct {
		version, channel string
		auto, any        bool
	}{
		{"1.5.0-preview.3", "", false, true},
		{"1.5.0-preview.3", "", true, false},
		{"1.5.0-preview.3", channelPreview, false, false},
		{"1.4.2", "", false, false},
		{"1.4.2-test.1", "", false, false},
	} {
		a := channelApp(t, tc.version)
		a.settings.UpdateChannel = tc.channel
		asked := make(chan bool, 1)
		one, anyOne := checkUpdate, checkAnyUpdate
		checkUpdate = func(context.Context) (*mygo.Update, error) { asked <- false; return nil, nil }
		checkAnyUpdate = func(context.Context) (*mygo.Update, error) { asked <- true; return nil, nil }
		a.startCheck(tc.auto)
		select {
		case got := <-asked:
			if got != tc.any {
				t.Errorf("%+v: looked for any version %v", tc, got)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("%+v: did not check", tc)
		}
		checkUpdate, checkAnyUpdate = one, anyOne
	}
}

// Going back keeps a copy of the settings first, and says which it is at
// the next launch.
func TestGoingBackKeepsSettings(t *testing.T) {
	a := channelApp(t, "1.5.0-preview.3")
	a.settings.Accent = "#123456"
	a.settings.save()
	done := make(chan struct{})
	real := installUpdate
	installUpdate = func(*mygo.Update, func(int64, int64)) error { close(done); return nil }
	defer func() { installUpdate = real }()
	a.update.up = &mygo.Update{Version: "1.4.2", Notes: "- 稳", Older: true}
	a.installUpdate()
	<-done
	kept := loadSettingsFrom(filepath.Join(filepath.Dir(a.settings.path), "settings-1.5.0-preview.3.json"))
	if kept.Accent != "#123456" {
		t.Errorf("kept accent %q", kept.Accent)
	}

	a.settings.ChannelAsked = true
	a.settings.LastVersion = "1.5.0-preview.3"
	a.settings.UpdateNotes = &updateNotes{Version: "1.4.2", Notes: "- 稳", Back: true}
	a.noteVersion("1.4.2")
	if !a.whatsNew.open || !a.whatsNew.back {
		t.Errorf("back on the release: %+v", a.whatsNew)
	}

	// Settings that cannot be kept, as when the folder is gone, stop it.
	b := channelApp(t, "1.5.0-preview.3")
	b.settings.path = filepath.Join(t.TempDir(), "settings.json")
	if err := os.Mkdir(b.settings.path, 0o700); err != nil {
		t.Fatal(err)
	}
	b.update.up = &mygo.Update{Version: "1.4.2", Older: true}
	b.installUpdate()
	if b.update.downloading || b.update.err == "" {
		t.Errorf("went back without a copy: %+v", b.update)
	}
}

// The settings offer the channels, and a change drops what the other one
// had found.
func TestChannelSetting(t *testing.T) {
	a := channelApp(t, "1.4.2")
	a.settingsView.tab = settingsAbout
	a.update.up = &mygo.Update{Version: "1.4.3"}
	tt := ui.NewTester(a.settingsBody, 560, 3000)
	tt.Frame()
	if !tt.HasText("发布渠道") {
		t.Fatal("no channel in the settings")
	}
	if err := tt.Click("预览版"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.UpdateChannel != channelPreview || a.update.up != nil || a.update.checking {
		t.Errorf("channel %q, found %v, checking %v", a.settings.UpdateChannel, a.update.up, a.update.checking)
	}
	// Without the reminder too: a check the listener asks for needs it.
	a.settings.UpdateChecks = false
	tt.Frame()
	if !tt.HasText("发布渠道") {
		t.Error("gone with the reminder")
	}
	previewsHere = false
	tt.Frame()
	if tt.HasText("发布渠道") {
		t.Error("offered where there are no previews")
	}
	mygo.Updater.SetPrereleases(false)
}

// With NM_FRAMES set, saves the pane, going back, and the settings' row, in
// the light and the dark.
func TestChannelFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, dark := range []bool{false, true} {
		name := map[bool]string{false: "light", true: "dark"}[dark]
		save := func(shot string, opaque bool, set func(a *app)) {
			a := channelApp(t, "1.5.0-preview.3")
			accentHome(a)
			a.settings.opaque = opaque
			set(a)
			tt := ui.NewTester(a.view, 1280, 820)
			tt.SetDark(dark)
			for range 4 {
				tt.Advance(time.Second)
				tt.Frame()
			}
			f, err := os.Create(filepath.Join(dir, shot+"-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		ask := func(a *app) { a.channel = channelAsk{open: true, asking: true} }
		save("channel-ask", false, ask)
		save("channel-ask-opaque", true, ask)
		save("channel-back", false, func(a *app) {
			a.update = updateState{open: true, checked: true, up: &mygo.Update{Version: "1.4.2", Older: true,
				Date: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC), Notes: "- 听歌识曲可以用麦克风\n- 新增发布渠道"}}
		})
		save("channel-settings", false, func(a *app) {
			a.openSettingsAt(settingsAbout)
			a.settingsView.query = "更新"
		})
	}
}
