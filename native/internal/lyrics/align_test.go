package lyrics

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// song is a song's lines as NetEase has them, each with its translation,
// its chorus sung twice, each time translated its own way.
func song() []Line {
	var lines []Line
	for i := 0; i < 30; i++ {
		text, trans := fmt.Sprintf("第%d句的歌词", i), fmt.Sprintf("第%d句的翻译", i)
		if i == 10 || i == 20 {
			text = "副歌的歌词"
			trans = fmt.Sprintf("副歌的第%d次翻译", i/10)
		}
		lines = append(lines, Line{At: time.Duration(5*i+10) * time.Second, Text: text, Translation: trans})
	}
	return lines
}

// elsewhere is the song's lines as another source has them: later by
// shift, one line further off, written with other spaces and widths.
func elsewhere(from []Line, shift time.Duration) []Line {
	var more []Line
	for i, l := range from {
		at := l.At + shift
		if i == 15 {
			at += 2 * time.Second
		}
		more = append(more, Line{At: at, Text: strings.ReplaceAll(l.Text, "的", " 的 ") + "！", Translation: "机器翻译"})
	}
	return more
}

// Another source's lines take NetEase's translations whatever the offset
// between the two: at a second and a half most were lost, past it some
// went under the wrong lines (#221).
func TestKeepTranslationsThroughAnOffset(t *testing.T) {
	from := song()
	for _, shift := range []time.Duration{0, time.Second, 1500 * time.Millisecond, 2 * time.Second, 3 * time.Second, -2500 * time.Millisecond} {
		got := KeepTranslations(elsewhere(from, shift), from)
		for i, l := range got {
			if l.Translation != from[i].Translation {
				t.Errorf("%v later: line %d %q has %q, want %q", shift, i, l.Text, l.Translation, from[i].Translation)
			}
		}
		if !Agrees(elsewhere(from, shift), from) {
			t.Errorf("%v later: the same song taken for another", shift)
		}
	}
}

// Lines of no words in common keep the old pairing by time.
func TestKeepTranslationsByTimeWithoutWords(t *testing.T) {
	from := []Line{{At: time.Second, Translation: "一"}, {At: 6 * time.Second, Translation: "二"}}
	more := []Line{{At: 1200 * time.Millisecond}, {At: 4 * time.Second}, {At: 6100 * time.Millisecond}}
	got := KeepTranslations(more, from)
	if got[0].Translation != "一" || got[1].Translation != "" || got[2].Translation != "二" {
		t.Fatalf("%+v", got)
	}
}

// Lyrics of another song do not pass for the song's.
func TestAgreesTurnsDownAnotherSong(t *testing.T) {
	from := song()
	var other []Line
	for i := range from {
		other = append(other, Line{At: from[i].At, Text: fmt.Sprintf("别的歌第%d句", i)})
	}
	if Agrees(other, from) {
		t.Fatal("another song's lyrics taken")
	}
	if !Agrees(other, nil) || !Agrees(other, from[:3]) {
		t.Fatal("lyrics turned down with too little to go by")
	}
}

// Word-timed lines that start two seconds before the timed lines the
// translation follows still take it, through the timed line of their words.
func TestBuildTranslatesWordTimedLinesOffTheirTimes(t *testing.T) {
	var lrc, trans, yrc strings.Builder
	ts := func(d time.Duration) string {
		return fmt.Sprintf("[%02d:%02d.%03d]", int(d.Minutes()), int(d.Seconds())%60, d.Milliseconds()%1000)
	}
	for i := 0; i < 6; i++ {
		at := time.Duration(5*i+10) * time.Second
		fmt.Fprintf(&lrc, "%s第%d句\n", ts(at), i)
		fmt.Fprintf(&trans, "%s译%d\n", ts(at), i)
		w := at
		if i == 3 {
			w -= 2200 * time.Millisecond
		}
		fmt.Fprintf(&yrc, "[%d,2000](%d,1000,0)第%d(%d,1000,0)句\n", w.Milliseconds(), w.Milliseconds(), i, w.Milliseconds()+1000)
	}
	lines := Build(lrc.String(), trans.String(), yrc.String())
	if len(lines) != 6 {
		t.Fatalf("%d lines", len(lines))
	}
	for i, l := range lines {
		if want := fmt.Sprintf("译%d", i); l.Translation != want {
			t.Errorf("line %d %q has %q, want %q", i, l.Text, l.Translation, want)
		}
	}
}
