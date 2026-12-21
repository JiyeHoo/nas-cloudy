package recognition

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Source is what is listened to.
type Source int

const (
	System     Source = iota // what the default playback device plays
	Microphone               // the default recording device
)

var (
	// ErrNoAudio says the source stayed silent.
	ErrNoAudio = errors.New("no audio from the source")
	// ErrNoDevice and ErrDenied say the source cannot be opened: there is
	// none, or Windows's privacy settings keep the app from it.
	ErrNoDevice = errors.New("no such audio device")
	ErrDenied   = errors.New("the audio device may not be used")
	// ErrCapture says the source could not be captured otherwise, or
	// stopped being captured.
	ErrCapture = errors.New("cannot capture audio")
	// ErrMatch says NetEase could not be asked.
	ErrMatch = errors.New("cannot ask for a match")
)

// asks is how much is heard before NetEase is asked, in seconds: the sooner
// for what is clear, the more for what is not. Of 14 songs under noise at
// -8 dB, 6 s found 3, 9 s 9 and 12 s 13 (2026-11-28). They are lengths its
// endpoint takes; it takes no more than 16.
var asks = []time.Duration{6 * time.Second, 9 * time.Second, 12 * time.Second, 15 * time.Second}

var (
	// noAudioAfter is how long a source may stay silent.
	noAudioAfter = 8 * time.Second
	// stalledAfter is how long what is heard may stop for: past it, the
	// source is taken to have ended. Loopback gives nothing while nothing
	// plays.
	stalledAfter = 4 * time.Second
)

const (
	// leastHeard is the least worth asking about.
	leastHeard = 2 * time.Second
	// answerAfter is how long one ask may take.
	answerAfter = 8 * time.Second
	// silence is the level at which the start of what is heard is left out.
	silence = 0.0005
)

// Progress is how a recognition goes.
type Progress struct {
	Heard  time.Duration // how much was heard, the silence before it left out
	Level  float32       // how loud it is, 0 to 1
	Missed int           // how many times NetEase did not know it
}

// hearing is what was heard so far.
type hearing struct {
	mu    sync.Mutex
	pcm   []float32
	rate  int
	began time.Time // when the first sample of pcm sounded
	last  time.Time // when the last came
	level float32
}

func (h *hearing) add(pcm []float32, rate int) {
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	var peak float32
	for _, s := range pcm {
		peak = max(peak, s, -s)
	}
	h.level = peak
	if len(h.pcm) == 0 {
		i := 0
		for i < len(pcm) && pcm[i] <= silence && pcm[i] >= -silence {
			i++
		}
		pcm = pcm[i:]
		if len(pcm) == 0 {
			return
		}
		h.rate = rate
		h.began = now.Add(-time.Duration(len(pcm)) * time.Second / time.Duration(rate))
	}
	if peak > silence {
		h.last = now
	}
	h.pcm = append(h.pcm, pcm...)
}

// state returns how much was heard, when sound last came and how loud it is.
func (h *hearing) state() (heard time.Duration, last time.Time, level float32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rate > 0 {
		heard = time.Duration(len(h.pcm)) * time.Second / time.Duration(h.rate)
	}
	return heard, h.last, h.level
}

// first returns the first d of what was heard, all of it if that is less.
func (h *hearing) first(d time.Duration) (pcm []float32, rate int, began time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := min(len(h.pcm), int(d*time.Duration(h.rate)/time.Second))
	return append([]float32(nil), h.pcm[:n]...), h.rate, h.began
}

// What Recognize listens through and asks; tests replace them.
var (
	capture = captureSource
	match   = Match
)

type answer struct {
	results []Result
	err     error
	last    bool
}

// Recognize listens to source, asking NetEase what plays as more is heard
// (asks), until it knows or 15 seconds were heard. The results are none when
// it does not know. report, if set, hears of progress about twenty times a
// second.
func Recognize(ctx context.Context, source Source, report func(Progress)) ([]Result, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	hearCtx, stopHearing := context.WithCancel(ctx)
	defer stopHearing()
	h := &hearing{}
	captured := make(chan error, 1)
	go func() { captured <- capture(hearCtx, source, h.add) }()

	answers := make(chan answer, 1)
	asking := false
	ask := func(d time.Duration, last bool) {
		asking = true
		if last {
			stopHearing()
		}
		pcm, rate, began := h.first(d)
		go func() {
			ctx, cancel := context.WithTimeout(ctx, answerAfter)
			defer cancel()
			results, err := match(ctx, pcm, rate)
			if err != nil {
				err = errors.Join(ErrMatch, err)
			}
			for i := range results {
				results[i].HeardAt = began
			}
			answers <- answer{results, err, last}
		}()
	}

	opened := time.Now()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	next, missed := 0, 0
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case err := <-captured:
			if hearCtx.Err() != nil {
				captured = nil // stopped, enough heard
				continue
			}
			if !errors.Is(err, ErrNoDevice) && !errors.Is(err, ErrDenied) {
				err = errors.Join(ErrCapture, err)
			}
			return nil, err
		case ans := <-answers:
			asking = false
			if len(ans.results) > 0 || ans.last {
				return ans.results, ans.err
			}
			missed++
		case <-tick.C:
			heard, last, level := h.state()
			if report != nil {
				report(Progress{Heard: heard, Level: level, Missed: missed})
			}
			if asking {
				continue
			}
			now := time.Now()
			switch {
			case heard == 0:
				if now.Sub(opened) > noAudioAfter {
					return nil, ErrNoAudio
				}
			case heard >= asks[next]:
				for next+1 < len(asks) && heard >= asks[next+1] {
					next++
				}
				at := asks[next]
				next++
				ask(at, next == len(asks))
			case now.Sub(last) > stalledAfter:
				if heard < leastHeard {
					return nil, ErrNoAudio
				}
				ask(heard, true)
			}
		}
	}
}
