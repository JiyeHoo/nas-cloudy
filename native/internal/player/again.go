package player

// 再听一遍: the song playing plays once more as it ends, and then the
// queue goes on. It belongs to this load of the song, so moving to another
// song, or to this one again, lets it go.

// Again says whether the song playing is to play once more as it ends.
func (p *Player) Again() bool { return p.track != nil && p.again == p.gen+1 }

// SetAgain asks for the song playing to play once more as it ends, or no
// longer. Its end, already fading into the next song, comes back up.
func (p *Player) SetAgain(on bool) {
	if p.track == nil || p.Again() == on {
		return
	}
	p.again = 0
	if on {
		p.again = p.gen + 1 // 0 is none, whatever the load
		if p.endFade == p.gen {
			p.endFade, p.fadeInNext = 0, 0
			if p.playing {
				p.fade.fade(1, fadeIn, nil)
			}
		}
		// What was loading to come next waits for its turn.
		if n := p.pre; n != nil {
			p.pre = nil
			n.discard()
		}
	}
	p.sync()
}

// playAgain starts the song that ended over, once, if asked to.
func (p *Player) playAgain() bool {
	if !p.Again() || p.out == nil {
		return false
	}
	p.again = 0
	p.heardGen = 0
	p.out.Seek(0)
	p.out.Play()
	p.fade.fade(1, fadeIn, nil)
	p.sync()
	return true
}
