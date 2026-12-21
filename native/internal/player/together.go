package player

import (
	"time"

	"netease-music-mygo/internal/netease"
)

// Share plays tracks as a 一起听 room has them: order is the queue's
// indices in play order (nil, or not all of them, for as listed), mode
// how it plays on, and the track at queue index start plays from from,
// playing or paused. The track playing, when it is that one, plays on
// where it is rather than loading again: the room changed only its list.
func (p *Player) Share(tracks []netease.Track, order []int, mode PlayMode, start int, from time.Duration, play bool) {
	if len(tracks) == 0 {
		return
	}
	start = min(max(start, 0), len(tracks)-1)
	if !fullOrder(order, len(tracks)) {
		order = make([]int, len(tracks))
		for i := range order {
			order[i] = i
		}
	}
	keep := p.track != nil && p.track.ID == tracks[start].ID && p.radio == ""
	if !keep {
		p.endRadio()
	}
	p.queue = append([]netease.Track(nil), tracks...)
	p.order = append([]int(nil), order...)
	p.shuffle = mode == ModeShuffle
	switch mode {
	case ModeOrder:
		p.repeat = RepeatOff
	case ModeOne:
		p.repeat = RepeatOne
	default:
		p.repeat = RepeatAll
	}
	at := 0
	for k, i := range p.order {
		if i == start {
			at = k
		}
	}
	if keep {
		p.at = at
		p.sync()
		return
	}
	p.choice++
	p.loadSkipping(at, 0, play, from, 1)
}

// Go plays the queue's track i from from, playing or paused, as a room
// asks: the queue stays as it is.
func (p *Player) Go(i int, from time.Duration, play bool) {
	for k, v := range p.order {
		if v == i {
			p.choice++
			p.loadSkipping(k, 0, play, from, 1)
			return
		}
	}
}

// SetPlaying plays or pauses, as asked, when it does not already.
func (p *Player) SetPlaying(play bool) {
	switch {
	case p.playing == play:
	case !play && p.out == nil && !p.loading:
		// Nothing loaded to pause: it stays put, not to play.
		p.playing = false
		p.sync()
	default:
		p.TogglePlay()
	}
}

// fullOrder reports whether order holds each of 0..n-1 once.
func fullOrder(order []int, n int) bool {
	if len(order) != n {
		return false
	}
	seen := make([]bool, n)
	for _, i := range order {
		if i < 0 || i >= n || seen[i] {
			return false
		}
		seen[i] = true
	}
	return true
}
