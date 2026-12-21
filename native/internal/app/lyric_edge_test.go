package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The frame the glide jumps to the next line, the offset moves a line on and
// the lag holds the lines back as far: each line shows where it was, and fades
// at the pane's edges as it did the frame before. A line gone out at the top,
// laid out over the pane's top, stays faded out: it faded as if a line lower,
// and showed for that frame, a flash at the lyrics' top (#202).
func TestLyricEdgeHoldsAsTheOffsetJumps(t *testing.T) {
	view := ui.Rect{X: 0, Y: 100, W: 600, H: 500}
	const line, step = float32(56), float32(70) // a line, and how far the next is
	for _, at := range []float32{-30, -10, 10, 40, 250, 470, 490} {
		// The line's middle at the pane's at, laid out with the offset where
		// it was, nothing held back.
		b := ui.Rect{X: 0, Y: view.Y + at - line/2, W: 400, H: line}
		before := lineEdge(b, view, 0, 0)
		// The next frame: the offset a line on, the lines held back by as much.
		jumped := lineEdge(b, view, step, -step)
		if diff := jumped - before; diff > 0.001 || diff < -0.001 {
			t.Errorf("a line %v from the pane's top fades to %.3f the frame the offset jumps, %.3f before", at, jumped, before)
		}
		// And once laid out at the new offset, still held back.
		moved := b
		moved.Y -= step
		if again := lineEdge(moved, view, 0, -step); again-before > 0.001 || again-before < -0.001 {
			t.Errorf("a line %v from the pane's top fades to %.3f laid out again, %.3f before", at, again, before)
		}
	}
	// Gone out at the top, it shows not at all.
	b := ui.Rect{Y: view.Y - 10 - line/2, H: line}
	if e := lineEdge(b, view, step, -step); e != 0 {
		t.Errorf("the line gone out at the top shows at %.3f as the offset jumps", e)
	}
}
