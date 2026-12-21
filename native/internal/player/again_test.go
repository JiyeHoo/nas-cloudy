package player

import (
	"testing"
	"time"
)

// 再听一遍 plays the song once more as it ends, loading nothing next in the
// meantime, and then the queue goes on.
func TestAgainPlaysOnceMore(t *testing.T) {
	p, ch := gaplessPlayer(t)
	p.SetAgain(true)
	if !p.Again() {
		t.Fatal("not asked to play again")
	}
	p.nearEnd(10 * time.Second)
	if p.pre != nil {
		t.Fatal("the next song preloads though this one plays again")
	}
	p.ended()
	if p.Current().ID != 1 || p.Again() || !p.Playing() {
		t.Fatalf("after its end: id=%d again=%v playing=%v", p.Current().ID, p.Again(), p.Playing())
	}
	p.ended()
	finishNavigation(t, p, ch)
	if p.Current().ID != 2 {
		t.Fatalf("the second time round went on to %d", p.Current().ID)
	}
}

// Asked as the end already fades into the next song, the song comes back
// up; moving to another song lets it go.
func TestAgainUndoesTheEndFade(t *testing.T) {
	p, ch := gaplessPlayer(t)
	p.Crossfade = func() time.Duration { return 3 * time.Second }
	p.nearEnd(2 * time.Second)
	if p.endFade != p.gen {
		t.Fatal("the end does not fade")
	}
	p.SetAgain(true)
	if p.endFade == p.gen || p.fadeInNext != 0 || p.fade.to != 1 {
		t.Fatal("playing again kept the end's fade")
	}
	p.Next()
	finishNavigation(t, p, ch)
	if p.Again() {
		t.Fatal("the next song is to play again")
	}
}
