package player

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"netease-music-mygo/internal/netease"
)

// A room's list takes the queue's place in the room's order and mode, and
// the song it names plays from where the room is, paused if the room is.
func TestShareTakesTheRoomsList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		quietNavigation(t)
		songURL = func(context.Context, int64, string) (*netease.Stream, error) { return nil, context.DeadlineExceeded }
		p, ch := navigationPlayer(t, []netease.Track{{ID: 1}, {ID: 2}})
		p.at, p.track = 0, &p.queue[0]

		room := []netease.Track{{ID: 7}, {ID: 8}, {ID: 9}}
		p.Share(room, []int{2, 0, 1}, ModeShuffle, 0, 42*time.Second, false)
		settleRetries(ch)
		if got := playOrder(p); !slices.Equal(got, []int64{9, 7, 8}) {
			t.Fatalf("order %v, want the room's 9 7 8", got)
		}
		if p.Current().ID != 7 || p.Mode() != ModeShuffle || p.Playing() {
			t.Fatalf("playing %d in %v (playing %v), want 7 shuffled, paused", p.Current().ID, p.Mode(), p.Playing())
		}
	})
}

// A room changing only its list leaves the song playing where it is: the
// track does not load again.
func TestShareKeepsTheSongPlaying(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		quietNavigation(t)
		songURL = func(context.Context, int64, string) (*netease.Stream, error) { return nil, context.DeadlineExceeded }
		p, ch := navigationPlayer(t, []netease.Track{{ID: 1}, {ID: 2}})
		p.at, p.track = 1, &p.queue[1]
		gen := p.gen

		p.Share([]netease.Track{{ID: 5}, {ID: 2}, {ID: 6}}, nil, ModeLoop, 1, 0, true)
		settleRetries(ch)
		if p.gen != gen {
			t.Fatal("the song playing loaded again for a change of list")
		}
		if got := playOrder(p); !slices.Equal(got, []int64{5, 2, 6}) || p.at != 1 || p.Mode() != ModeLoop {
			t.Fatalf("order %v at %d in %v, want 5 2 6 at 1, round and round", got, p.at, p.Mode())
		}
	})
}

// An order that is not the list's, all of it, is not taken: the list plays
// as listed.
func TestShareIgnoresABrokenOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		quietNavigation(t)
		songURL = func(context.Context, int64, string) (*netease.Stream, error) { return nil, context.DeadlineExceeded }
		p, ch := navigationPlayer(t, []netease.Track{{ID: 1}})
		p.Share([]netease.Track{{ID: 7}, {ID: 8}, {ID: 9}}, []int{2, 2}, ModeShuffle, 1, 0, true)
		settleRetries(ch)
		if got := playOrder(p); !slices.Equal(got, []int64{7, 8, 9}) || p.Current().ID != 8 {
			t.Fatalf("order %v playing %d, want 7 8 9 playing 8", got, p.Current().ID)
		}
	})
}
