package netease

import (
	"errors"
	"slices"
	"testing"
)

func TestMoveIDs(t *testing.T) {
	ids := []int64{1, 2, 3, 4, 5}
	for _, c := range []struct {
		moving []int64
		before int64
		want   []int64
	}{
		{[]int64{4}, 2, []int64{1, 4, 2, 3, 5}},
		{[]int64{1}, 4, []int64{2, 3, 1, 4, 5}},
		{[]int64{2, 4}, AtTop, []int64{2, 4, 1, 3, 5}},
		{[]int64{2, 4}, AtEnd, []int64{1, 3, 5, 2, 4}},
		{[]int64{2, 9, 2}, AtEnd, []int64{1, 3, 4, 5, 2}},
	} {
		got, ok := MoveIDs(ids, c.moving, c.before)
		if !ok || !slices.Equal(got, c.want) {
			t.Errorf("%v before %d: %v", c.moving, c.before, got)
		}
	}
	if _, ok := MoveIDs(ids, []int64{1}, 9); ok {
		t.Error("moved before a song not there")
	}
	if !slices.Equal(ids, []int64{1, 2, 3, 4, 5}) {
		t.Errorf("changed the order given: %v", ids)
	}
}

// fakeOrder is a playlist as NetEase keeps it, taking an order as take says.
func fakeOrder(t *testing.T, has []int64, take func(has, order []int64) []int64) (added *[]int64, sent *int) {
	t.Helper()
	ask, send, add, wait := askTrackIDs, sendOrder, addBack, orderWait
	t.Cleanup(func() { askTrackIDs, sendOrder, addBack, orderWait = ask, send, add, wait })
	added, sent = new([]int64), new(int)
	orderWait = 0
	askTrackIDs = func(int64) ([]int64, error) { return slices.Clone(has), nil }
	sendOrder = func(_ int64, ids []int64) error { *sent++; has = take(has, ids); return nil }
	addBack = func(_ int64, ids []int64) error { *added = ids; return nil }
	return added, sent
}

// Songs the app does not list keep their places.
func TestMovePlaylistSongs(t *testing.T) {
	_, sent := fakeOrder(t, []int64{1, 2, 3, 4}, func(_, order []int64) []int64 { return order })
	got, err := MovePlaylistSongs(7, []int64{4}, 2)
	if err != nil || !slices.Equal(got, []int64{1, 4, 2, 3}) {
		t.Fatalf("%v %v", got, err)
	}
	// Where it is already, nothing is sent.
	if _, err := MovePlaylistSongs(7, []int64{4}, 2); err != nil || *sent != 1 {
		t.Fatalf("sent %d times, %v", *sent, err)
	}
	if _, err := MovePlaylistSongs(7, []int64{4}, 99); err == nil || *sent != 1 {
		t.Fatalf("moved before a song not there: sent %d", *sent)
	}
}

func TestMoveNotKept(t *testing.T) {
	added, _ := fakeOrder(t, []int64{1, 2, 3}, func(has, _ []int64) []int64 { return has })
	if _, err := MovePlaylistSongs(7, []int64{3}, AtTop); !errors.Is(err, ErrPlaylistOrder) || *added != nil {
		t.Fatalf("%v, added %v", err, *added)
	}
}

// Songs lost on the way are added again.
func TestMoveLosesNothing(t *testing.T) {
	added, _ := fakeOrder(t, []int64{1, 2, 3}, func(_, order []int64) []int64 { return order[:1] })
	_, err := MovePlaylistSongs(7, []int64{3}, AtTop)
	if !errors.Is(err, ErrPlaylistOrder) || !slices.Equal(*added, []int64{1, 2}) {
		t.Fatalf("%v, added %v", err, *added)
	}
}
