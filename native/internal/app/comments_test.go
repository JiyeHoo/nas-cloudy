package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The count over the comments' drawer holds the last song's while the
// next one's loads, for it to roll from one to the other, and goes once
// the next song turns out to have none.
func TestCommentCountHoldsWhileLoading(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.npComments = true
	a.comments = commentState{track: 2, loaded: true, total: 128}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	a.pl.Next()
	a.comments = commentState{track: 3, loading: true}
	tt.Frame()
	if _, ok := tt.Find("评论 128"); !ok {
		t.Fatal("the count went as the next song's loads")
	}
	a.comments.loading, a.comments.loaded, a.comments.total = false, true, 96
	tt.Frame()
	if _, ok := tt.Find("评论 96"); !ok {
		t.Error("the count did not change once loaded")
	}
	a.pl.Next()
	a.comments = commentState{track: 1, loaded: true}
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("评论"); !ok {
		t.Error("a song without comments shows a count")
	}
}

// Now Playing shows an episode's comments, the episode's and not its
// audio's, under a tab of their own beside what it is about, which stays
// chosen as the frames go.
func TestEpisodeComments(t *testing.T) {
	asked := make(chan string, 4)
	threadComments = func(thread string, offset, limit int) (*netease.Comments, error) {
		asked <- thread
		return &netease.Comments{}, nil
	}
	defer func() { threadComments = netease.ThreadComments }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 13, Name: "第一期", ProgramID: 3, PodcastID: 5, Duration: 600000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if thread := wait(t, asked, "the comments"); thread != "A_DJ_1_3" {
		t.Fatalf("asked for the comments of %s", thread)
	}
	if a.npPane != paneProgram {
		t.Fatalf("opened on pane %d", a.npPane)
	}
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.npComments || a.npPane != paneProgram {
		t.Errorf("comments out %v, on pane %d", a.npComments, a.npPane)
	}
}

// 赞 on a comment likes it at once, counting the listener in where it is
// hot and where it is latest, and asks NetEase to; again, it unlikes it.
func TestLikeComment(t *testing.T) {
	type call struct {
		thread string
		id     int64
		like   bool
	}
	calls := make(chan call, 4)
	likeComment = func(thread string, id int64, like bool) error { calls <- call{thread, id, like}; return nil }
	defer func() { likeComment = netease.LikeComment }()
	a, tt, _ := coverApp(t)
	a.profile = &netease.Profile{UserID: 1}
	cm := netease.Comment{ID: 9, Content: "好听", LikedCount: 41}
	a.comments = commentState{track: 2, thread: "R_SO_4_2", loaded: true, total: 1, hot: []netease.Comment{cm}, latest: []netease.Comment{cm}}
	a.npComments = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("赞"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the like"); c != (call{"R_SO_4_2", 9, true}) {
		t.Errorf("asked NetEase for %+v", c)
	}
	for _, cm := range []netease.Comment{a.comments.hot[0], a.comments.latest[0]} {
		if !cm.Liked || cm.LikedCount != 42 {
			t.Fatalf("liked %v by %d", cm.Liked, cm.LikedCount)
		}
	}
	tt.Frame()
	if err := tt.Click("取消赞"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the unlike"); c.like {
		t.Error("liked again")
	}
	for _, cm := range []netease.Comment{a.comments.hot[0], a.comments.latest[0]} {
		if cm.Liked || cm.LikedCount != 41 {
			t.Errorf("unliked: liked %v by %d", cm.Liked, cm.LikedCount)
		}
	}
}

// The comments' drawer comes out over the lyrics only: over another pane
// it goes, and it comes back with the lyrics; its button there brings the
// lyrics with it (the owner, 2026-12-01: it stayed out over the queue).
func TestCommentsDrawerOnlyOverLyrics(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.comments = commentState{track: 2, loaded: true, total: 3}
	a.npComments, a.npPane = true, paneLyrics
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("收起评论"); !ok {
		t.Fatal("the drawer is not out over the lyrics")
	}
	a.npPane = paneQueue
	tt.Advance(time.Second)
	tt.Frame()
	if a.npCommentsOut() || a.npDrawer > 0.01 {
		t.Errorf("over the queue the drawer is out (%.2f)", a.npDrawer)
	}
	a.npPane = paneLyrics
	if !a.npCommentsOut() {
		t.Error("back on the lyrics, the drawer stays away")
	}
	a.npComments, a.npPane = false, paneStage
	a.openNpComments()
	if a.npPane != paneLyrics || !a.npCommentsOut() {
		t.Errorf("opened from 律动: pane %d, out %v", a.npPane, a.npCommentsOut())
	}
	if a.settings.LyricsStage {
		t.Error("opening the comments chose the lyrics over 律动 for good")
	}
}

// The drawer shows the best comments, or, chosen, the latest; a thread
// with no best ones shows the latest without a choice, and a comment
// written shows among the latest.
func TestCommentsBestOrLatest(t *testing.T) {
	a, tt, _ := coverApp(t)
	best := netease.Comment{ID: 8, Content: "精彩的一条"}
	best.User.Nickname = "甲"
	late := netease.Comment{ID: 9, Content: "刚写的一条"}
	late.User.Nickname = "乙"
	a.comments = commentState{track: 2, thread: "R_SO_4_2", loaded: true, total: 2,
		hot: []netease.Comment{best}, latest: []netease.Comment{late}}
	a.npComments = true
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("精彩的一条"); !ok {
		t.Fatal("the best do not show first")
	}
	if _, ok := tt.Find("刚写的一条"); ok {
		t.Error("the latest show among the best")
	}
	if err := tt.Click("最新"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("刚写的一条"); !ok {
		t.Fatal("最新 does not show the latest")
	}
	if _, ok := tt.Find("精彩的一条"); ok {
		t.Error("the best show among the latest")
	}

	none := commentState{loaded: true, latest: []netease.Comment{late}}
	if !none.showsNewest() || none.choosable() {
		t.Error("a thread without best comments offers a choice")
	}
}
