package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/audio"
)

func TestExclusiveFormatLabel(t *testing.T) {
	for _, c := range []struct {
		f    audio.Format
		want string
	}{
		{audio.Format{Rate: 44100, Bits: 16}, "44.1 kHz · 16 bit"},
		{audio.Format{Rate: 96000, Bits: 24}, "96 kHz · 24 bit"},
		{audio.Format{Rate: 352800, Bits: 32, Float: true}, "352.8 kHz · 32 bit 浮点"},
	} {
		if got := formatLabel(c.f); got != c.want {
			t.Errorf("formatLabel(%+v) = %q, want %q", c.f, got, c.want)
		}
	}
}

func TestExclusivePathNote(t *testing.T) {
	f := audio.Format{Rate: 96000, Bits: 24, Exclusive: true}
	clean := signalPath{trackRate: 96000, volume: 1, speed: 1}
	if got := pathNote(f, clean); got != "原样输出" {
		t.Errorf("clean path: %q", got)
	}
	if got := pathNote(f, signalPath{trackRate: 0, volume: 0.996, speed: 0}); got != "原样输出" {
		t.Errorf("nothing loaded, volume shown as 100%%: %q", got)
	}
	got := pathNote(f, signalPath{trackRate: 192000, volume: 0.5, speed: 1.25, normalize: true, effects: true})
	for _, want := range []string{"192 kHz", "音量不是 100%", "音效", "音量均衡", "变速", "不是原样输出"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
}

// Each reason the output plays shared says so in its own words, wrapped
// or not.
func TestExclusiveSharedReasons(t *testing.T) {
	seen := map[string]bool{}
	for _, err := range []error{audio.ErrDeviceInUse, audio.ErrExclusiveNotAllowed, audio.ErrNoExclusiveFormat, fmt.Errorf("x: %w", audio.ErrDeviceInUse)} {
		s := sharedReason(err)
		if !strings.HasSuffix(s, "现在按共享模式播放") {
			t.Errorf("%v: %q", err, s)
		}
		seen[s] = true
	}
	if len(seen) != 3 {
		t.Errorf("%d distinct reasons, want 3", len(seen))
	}
}
