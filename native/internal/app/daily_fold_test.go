package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// 今日为你推荐 shows two rows of the day's playlists and unfolds to all
// NetEase picked, the radars left to their own section; it folds again.
func TestDailyRecommendUnfolds(t *testing.T) {
	a := newTestApp()
	accentHome(a)
	a.profile = &netease.Profile{UserID: 1, Nickname: "听众"}
	a.recPlaylists = []netease.Playlist{{ID: radars[0].id, Name: "私人雷达"}}
	for i := range 18 {
		a.recPlaylists = append(a.recPlaylists, netease.Playlist{ID: int64(1000 + i), Name: fmt.Sprintf("推荐歌单 %02d", i+1)})
	}
	a.settings.DeckOff = []string{"radar"}
	tt := ui.NewTester(a.view, 1200, 3000)
	tt.Advance(time.Second)
	cols := 0
	for i := range 18 {
		if tt.HasText(fmt.Sprintf("推荐歌单 %02d", i+1)) {
			cols++
		}
	}
	if cols == 0 || cols%2 != 0 || cols >= 18 || tt.HasText("推荐歌单 18") {
		t.Fatalf("folded: %d shown, want two rows", cols)
	}
	if err := tt.Click("展开全部 18"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !a.recOpen || !tt.HasText("推荐歌单 18") || !tt.HasText("收起") {
		t.Fatal("did not unfold to all 18")
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.recOpen || tt.HasText("推荐歌单 18") {
		t.Fatal("did not fold")
	}
}
