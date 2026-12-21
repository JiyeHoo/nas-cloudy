package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The home page's sections keep the order chosen, unknown ids dropped and
// those added since where they come by default; one shows at least, and
// they go back as they were (#228).
func TestHomeSectionsSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	s := &a.settings
	if got := s.homeOrder(); !slices.Equal(got, []string{"daily", "radar", "charts", "playlists"}) || !s.homeDefault() {
		t.Fatalf("default order %v", got)
	}
	s.HomeOrder = []string{"playlists", "gone", "charts", "playlists"}
	if got := s.homeOrder(); !slices.Equal(got, []string{"daily", "radar", "playlists", "charts"}) {
		t.Errorf("order %v: want those unknown dropped, those not named where they come", got)
	}
	for _, id := range []string{"daily", "radar", "charts"} {
		a.setHomeShown(id, false)
	}
	a.setHomeShown("playlists", false)
	if !s.homeOn("playlists") || s.homeShown() != 1 {
		t.Errorf("the last section hid: %d shown", s.homeShown())
	}
	// Settings saying all hide, as by hand, show all.
	s.HomeHidden = []string{"daily", "radar", "charts", "playlists"}
	if s.homeShown() != 4 {
		t.Errorf("all hidden by hand: %d shown", s.homeShown())
	}
	a.homeReorder([]string{"charts", "daily", "radar", "playlists"})
	if s.homeDefault() {
		t.Error("reordered, still as at first")
	}
	a.resetHome()
	if !s.homeDefault() {
		t.Errorf("back as at first: order %v, hidden %v", s.homeOrder(), s.HomeHidden)
	}
}

// The home page lists its sections in the order chosen, without those
// hidden.
func TestHomePageOrdersSections(t *testing.T) {
	a := newTestApp()
	accentHome(a)
	a.featured = []netease.Playlist{{ID: 50, Name: "精选一"}}
	a.settings.HomeOrder = []string{"playlists", "charts", "daily", "radar"}
	a.settings.HomeHidden = []string{"daily"}
	tt := ui.NewTester(a.view, 1280, 1600)
	tt.Advance(time.Second)
	tt.Frame()
	charts, ok1 := tt.Find("官方榜单")
	lists, ok2 := tt.Find("推荐歌单")
	if !ok1 || !ok2 {
		t.Fatalf("sections missing: %q", tt.Texts())
	}
	if lists.Y > charts.Y {
		t.Errorf("推荐歌单 at %v under 官方榜单 at %v", lists.Y, charts.Y)
	}
	if tt.HasText("今日为你推荐") {
		t.Error("a hidden section shows")
	}
}

// With NM_FRAMES set, saves the settings' list of the home page's sections,
// changed, in both themes.
func TestHomeSectionsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := newTestApp()
		accentHome(a)
		a.settings.HomeOrder = []string{"charts", "daily", "radar", "playlists"}
		a.settings.HomeHidden = []string{"radar"}
		a.homeDrawer = true
		a.openSettingsAt(settingsHome)
		tt := ui.NewTester(a.view, 1280, 900)
		tt.SetDark(dark)
		for range 20 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, "home-sections-"+theme+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
