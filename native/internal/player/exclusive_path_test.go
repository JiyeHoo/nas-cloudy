package player

import (
	"errors"
	"io"
	"math"
	"os"
	"sync/atomic"
	"testing"
)

// readAll reads d to its end.
func readAll(t *testing.T, d interface{ Read([]float32) (int, error) }) []float32 {
	t.Helper()
	var all []float32
	buf := make([]float32, 4096)
	for {
		n, err := d.Read(buf)
		all = append(all, buf[:n]...)
		if errors.Is(err, io.EOF) {
			return all
		}
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Fatal("no progress")
		}
	}
}

// With the effects off and at speed 1, a track reaches the output as
// decoded, every sample a whole step of its bits: an output with the
// device to itself then hands the device the file's samples (#66).
func TestTrackReachesOutputAsDecoded(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		open func() stream
		bits int
	}{
		"FLAC": {func() stream {
			s, err := openFLACStream(downloaded(b))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			return s
		}, 0},
		"WAV 24-bit": {func() stream { return openWAVFile(t, wavFile(2, 24, false, true, 96000)) }, 24},
		"WAV 16-bit": {func() stream { return openWAVFile(t, wavFile(2, 16, false, false, 44100)) }, 16},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			raw := c.open()
			bits := c.bits
			if f, ok := raw.(*flacStream); ok {
				bits = int(f.info.BitsPerSample)
			}
			want := readAll(t, raw)
			var fx atomic.Pointer[Effects]
			fx.Store(&Effects{}) // off
			played := c.open()
			got := readAll(t, newShaper(newStretch(&checkedStream{stream: played}, 1), &fx, nil))
			if len(got) != len(want) || len(want) == 0 {
				t.Fatalf("%d samples through the effects, %d decoded", len(got), len(want))
			}
			step := math.Ldexp(1, bits-1)
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("sample %d = %v, decoded %v", i, got[i], want[i])
				}
				if q := float64(want[i]) * step; q != math.Trunc(q) {
					t.Fatalf("sample %d = %v is no whole step of %d bits", i, want[i], bits)
				}
			}
		})
	}
}

// A volume shown as 100% plays at a gain of 1 exactly.
func TestFullVolumeIsUnity(t *testing.T) {
	for _, v := range []float64{FullVolume, 0.999, 0.9999999999999999, 1} {
		p := &Player{}
		p.SetVolume(v)
		if g := p.fade.gain; g != 1 {
			t.Errorf("volume %v: gain %v, want 1", v, g)
		}
	}
	p := &Player{}
	p.SetVolume(0.99)
	if g := p.fade.gain; g == 1 {
		t.Error("volume 0.99 at full gain")
	}
}
