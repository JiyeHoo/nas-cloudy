package app

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Expanding the sidebar keeps the page in place and the left button still opens the full page.
func TestSidebarPlaylistExpand(t *testing.T) {
	a := mineApp(t, 12)
	a.motion = motionOff
	tt := ui.NewTester(a.view, 1200, 1200)
	tt.Frame()
	before := a.route
	left, leftOK := tt.Find("查看全部 12 个")
	right, rightOK := tt.Find("向下展开 12 个")
	if !leftOK || !rightOK || left.Y != right.Y || left.X+left.W > right.X || left.W != right.W {
		t.Fatalf("expected two equal buttons on one row, got %v and %v", left, right)
	}
	if err := tt.Click("向下展开 12 个"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != before || !tt.HasText("歌单 12") {
		t.Fatal("expanding the sidebar changed the page or left playlists hidden")
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != before || tt.HasText("歌单 12") {
		t.Fatal("collapsing the sidebar changed the page or left extra playlists visible")
	}
	if err := tt.Click("查看全部 12 个"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageUser, id: 1}) || !a.mineView.open[mineMade] {
		t.Fatalf("left button opened %+v, want the complete playlist page", a.route)
	}
}

// A drag can bring a formerly hidden playlist to the top without disturbing liked songs or the main page order.
func TestSidebarPlaylistDragKeepsOrder(t *testing.T) {
	a := mineApp(t, 12)
	a.motion = motionOff
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.view, 1200, 1200)
	if err := tt.Click("向下展开 12 个"); err != nil {
		t.Fatal(err)
	}
	from, found := tt.Find("拖动排序 歌单 10")
	liked, pinned := tt.Find("我喜欢的音乐")
	if !found || !pinned {
		t.Fatalf("playlist grip or liked songs unavailable: %v, %v", found, pinned)
	}
	before := a.route
	x, startY, endY := from.X+from.W/2, from.Y+from.H/2, liked.Y+liked.H/2
	tt.Press(x, startY)
	tt.Move(x, endY)
	tt.Frame()
	tt.Release(x, endY)
	tt.Frame()
	want := []int64{100, 109, 101, 102, 103, 104, 105, 106, 107, 108, 110, 111}
	if got := playlistIDs(a.orderedMine(a.mine)); !slices.Equal(got, want) || a.route != before {
		t.Fatalf("drag left order %v and route %+v", got, a.route)
	}
	if !slices.Equal(playlistIDs(a.mine), playlistIDs(madePlaylists(12))) {
		t.Fatal("the drag changed the main page's source order")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := defaultSettings()
	if err := json.Unmarshal(b, &reloaded); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reloaded.SidebarPlaylistOrder[a.profile.UserID], want) {
		t.Fatal("the new order was not saved for this account")
	}
	a.profile = &netease.Profile{UserID: 2}
	if !slices.Equal(playlistIDs(a.orderedMine(a.mine)), playlistIDs(a.mine)) {
		t.Fatal("another account inherited the playlist order")
	}
}

// Holding a drag at the bottom edge scrolls far enough to reach playlists initially off screen.
func TestSidebarPlaylistDragScrolls(t *testing.T) {
	a := mineApp(t, 28)
	a.settings.SidebarAll = true
	a.motion = motionOff
	var viewport ui.Rect
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		viewport = a.navScroll.Bounds(c)
	}, 1100, 760)
	tt.Frame()
	handle, ok := tt.Find("拖动排序 歌单 2")
	if !ok || handle.Y+handle.H > viewport.Y+viewport.H {
		t.Fatalf("first movable playlist is outside %v: %v", viewport, handle)
	}
	x, start, edge := handle.X+handle.W/2, handle.Y+handle.H/2, viewport.Y+viewport.H-5
	tt.Press(x, start)
	tt.Move(x, edge)
	tt.Frame()
	for range 100 {
		tt.Advance(16 * time.Millisecond)
		last, found := tt.Find("拖动排序 歌单 28")
		if found && last.Y+last.H/2 <= edge {
			break
		}
	}
	tt.Release(x, edge)
	tt.Frame()
	if got := playlistIDs(a.orderedMine(a.mine)); got[0] != 100 || got[len(got)-1] != 101 {
		t.Fatalf("drag did not reach the end of the list, order %v, scroll %v", got, a.navScroll.Y)
	}
}

// With NM_FRAMES set, saves the two footer states in light and dark mode.
func TestSidebarPlaylistFooterFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			a := mineApp(t, 10)
			a.settings.SidebarGlass = false
			a.settings.SidebarWidth = 275
			if theme == "dark" {
				a.settings.SidebarWidth = sidebarWidth
			}
			a.motion = motionOff
			tt := ui.NewTester(a.view, 1100, 1150)
			tt.SetDark(theme == "dark")
			save := func(state string) {
				t.Helper()
				tt.Advance(time.Second)
				tt.Frame()
				img := tt.Image()
				crop := img.SubImage(image.Rect(0, 0, a.settings.SidebarWidth, img.Bounds().Dy()))
				f, err := os.Create(filepath.Join(dir, "sidebar-playlists-"+theme+"-"+state+".png"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err := png.Encode(f, crop); err != nil {
					t.Fatal(err)
				}
			}
			save("collapsed")
			if err := tt.Click("向下展开 10 个"); err != nil {
				t.Fatal(err)
			}
			save("expanded")
		})
	}
}

// Each playlist header hides only its own rows without changing the page
// or queue, and Enter restores their navigation.
func TestSidebarPlaylistCollapse(t *testing.T) {
	for _, tc := range []struct {
		name, header, row, other string
		playlist                 int64
	}{
		{"mine", "我的歌单", "睡前", "飙升榜", 11},
		{"saved", "收藏的歌单", "飙升榜", "睡前", 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := editTestApp()
			a.playlists[tc.playlist] = &netease.Playlist{ID: tc.playlist, Name: tc.row}
			a.pl.Cue(a.playlists[10].Tracks)
			before := a.route
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()

			if err := tt.Click(tc.header); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if _, ok := tt.Find(tc.row); ok {
				t.Error("the collapsed section still builds its playlist rows")
			}
			if _, ok := tt.Find(tc.other); !ok {
				t.Error("collapsing one section hid the other section's rows")
			}
			if a.route != before || len(a.pl.Queue()) != 2 || len(a.mine) != 3 || len(a.saved) != 1 {
				t.Error("collapsing the section changed the page, queue or playlists")
			}

			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if err := tt.Click(tc.row); err != nil {
				t.Fatalf("the restored playlist cannot be opened: %v", err)
			}
			tt.Frame()
			if a.route != (route{page: pagePlaylist, id: tc.playlist}) {
				t.Errorf("opened %+v, want playlist %d", a.route, tc.playlist)
			}
		})
	}
}

// The plus still opens the naming dialog with both sections collapsed, without expanding either one.
func TestNewPlaylistInCollapsedSidebar(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, header := range []string{"我的歌单", "收藏的歌单"} {
		if err := tt.Click(header); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if !a.mineCollapsed || !a.savedCollapsed {
		t.Fatal("the sections did not collapse independently")
	}
	if err := tt.Click("新建歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.naming.open {
		t.Error("the plus did not open the naming dialog")
	}
	if !a.mineCollapsed || !a.savedCollapsed {
		t.Error("the plus also toggled a playlist section")
	}
}

// Set to, the sidebar lists the listener's playlists by when each was last
// played here, the one playing first, 我喜欢的音乐 still at the top, those
// never played after in their order; and they are not dragged (#195).
func TestSidebarPlaylistsByRecentPlay(t *testing.T) {
	a := mineApp(t, 6)
	a.motion = motionOff
	a.settings.SidebarRecent = true
	a.settings.SidebarPlaylistOrder = map[int64][]int64{1: {105, 104, 103, 102, 101}}
	now := time.Now().Unix()
	a.resume = resumeState{loaded: true, from: 103, spots: map[int64]listSpot{
		102: {When: now - 60}, 104: {When: now - 3600}, 103: {When: now - 7200},
	}}
	want := []int64{100, 103, 102, 104, 101, 105}
	if got := playlistIDs(a.orderedMine(a.mine)); !slices.Equal(got, want) {
		t.Fatalf("listed %v, want %v", got, want)
	}
	tt := ui.NewTester(a.view, 1200, 1000)
	tt.Frame()
	if tt.HasText("拖动排序 歌单 2") {
		t.Error("playlists listed by when they played can be dragged")
	}
	// Off, the order dragged comes back.
	a.settings.SidebarRecent = false
	if got := playlistIDs(a.orderedMine(a.mine)); !slices.Equal(got, []int64{100, 105, 104, 103, 102, 101}) {
		t.Errorf("off, listed %v", got)
	}
}

// With NM_FRAMES set, saves the sidebar as a playlist is dragged three rows
// down and let go, frame by frame: it lifts, those it passes make room, and
// it settles into its place.
func TestSidebarPlaylistDragFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	os.MkdirAll(dir, 0o755)
	a := mineApp(t, 10)
	a.settings.SidebarAll = true
	a.motion = motionFull
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.view, 1100, 1000)
	tt.Frame()
	from, ok := tt.Find("拖动排序 歌单 3")
	if !ok {
		t.Fatal("no grip")
	}
	n := 0
	save := func() {
		img := tt.Image()
		crop := img.SubImage(image.Rect(0, 380, int(a.sideWidth(1100)), 900))
		f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("drag-%02d.png", n)))
		png.Encode(f, crop)
		f.Close()
		n++
	}
	x, y := from.X+from.W/2, from.Y+from.H/2
	step := a.side().row + sidePlaylistGap
	tt.Press(x, y)
	for i := 1; i <= 6; i++ {
		tt.Move(x, y+float32(i)*step/2)
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
		save()
	}
	tt.Release(x, y+3*step)
	for range 6 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
		save()
	}
}
