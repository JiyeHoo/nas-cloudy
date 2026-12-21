package player

import (
	"math"
	"os"
	"testing"
)

// A variable bit rate MP3 seeks by its Xing table of contents, not by
// bytes in proportion to time (#124). In testdata/vbr.mp3 second k is a
// sine at 400+50k Hz, and from second 4 on noise makes the encoder spend
// far more bytes on each second than before.
func TestVBRSeekLandsOnTime(t *testing.T) {
	b, err := os.ReadFile("testdata/vbr.mp3")
	if err != nil {
		t.Fatal(err)
	}
	s, err := openMP3Stream(downloaded(b), 8000)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.toc == nil {
		t.Fatal("no table of contents read")
	}
	buf := make([]float32, 2*8192)
	for sec := 1; sec < 8; sec++ {
		if err := s.SetPosition(int64(sec)*44100 + 22050); err != nil {
			t.Fatal(err)
		}
		n := 0
		for n < len(buf) {
			k, err := s.Read(buf[n:])
			n += k
			if err != nil || k == 0 {
				break
			}
		}
		if got := loudestSecond(buf[:n], 8); got != sec {
			t.Errorf("seek to %d.5 s plays second %d", sec, got)
		}
	}
}

// A constant bit rate MP3 with LAME's Info header keeps seeking by bytes.
func TestCBRInfoHeaderHasNoTOC(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if toc := vbrTOC(downloaded(b), 0); toc != nil {
		t.Errorf("Info header read as a table of contents: %d points", len(toc))
	}
}

func TestTOCOffsetInterpolates(t *testing.T) {
	toc := []seekPoint{{0, 100}, {0.5, 200}, {1, 1000}}
	for _, c := range []struct {
		at   float64
		want int64
	}{{0, 100}, {0.25, 150}, {0.5, 200}, {0.75, 600}, {1, 1000}, {1.2, 1000}} {
		if got := tocOffset(toc, c.at); got != c.want {
			t.Errorf("tocOffset(%v) = %d, want %d", c.at, got, c.want)
		}
	}
}

// loudestSecond returns which second's tone, 400+50k Hz, is loudest in
// interleaved stereo samples at 44.1 kHz.
func loudestSecond(x []float32, seconds int) int {
	best, bp := -1, 0.0
	for sec := range seconds {
		f := 400 + 50*float64(sec)
		var re, im float64
		for i := 0; i+1 < len(x); i += 2 {
			p := 2 * math.Pi * f * float64(i/2) / 44100
			re += float64(x[i]) * math.Cos(p)
			im += float64(x[i]) * math.Sin(p)
		}
		if p := re*re + im*im; p > bp {
			best, bp = sec, p
		}
	}
	return best
}
