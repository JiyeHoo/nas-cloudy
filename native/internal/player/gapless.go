package player

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// preloadLead is how long before a track's end the next one starts
// loading: its address, the first of its audio, its lyrics and cover, so
// that it plays the moment this one ends.
const preloadLead = 20 * time.Second

// A preload is the next track, loading while this one plays. Each of its
// parts closes its channel once in; whoever takes it from Player.pre owns
// its stream.
type preload struct {
	at     int
	id     int64
	track  netease.Track
	level  string
	cancel context.CancelFunc

	audio chan struct{}
	info  *netease.Stream
	s     stream
	err   error

	words *lyricsLoad

	art      chan struct{}
	cover    []byte
	coverErr error
}

// ready reports whether the preload's audio is in.
func (n *preload) ready() bool {
	select {
	case <-n.audio:
		return true
	default:
		return false
	}
}

// discard stops the preload, and closes its stream once it opened.
func (n *preload) discard() {
	n.cancel()
	go func() {
		<-n.audio
		if n.s != nil {
			n.s.Close()
		}
	}()
}

// startPreload loads the track at order[at] for what follows.
func (p *Player) startPreload(at int) {
	t := p.queue[p.order[at]]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	n := &preload{at: at, id: t.ID, track: t, level: p.level(), cancel: cancel,
		audio: make(chan struct{}), words: startLyrics(t), art: make(chan struct{})}
	p.pre = n
	go func() {
		defer close(n.audio)
		defer cancel()
		n.info, n.s, n.err = p.openContext(ctx, t, n.level)
	}()
	go func() {
		defer close(n.art)
		n.cover, n.coverErr = fetchCover(t)
	}()
}

// takePreload returns the preload of the track at order[at], as level,
// played from its start, and drops any other (or one whose background
// download already failed).
func (p *Player) takePreload(at int, level string, from time.Duration, retries int) *preload {
	n := p.pre
	p.pre = nil
	if n == nil {
		return nil
	}
	if n.at == at && at >= 0 && at < len(p.order) && p.queue[p.order[at]].ID == n.id &&
		n.level == level && from == 0 && retries == 0 {
		if n.ready() && n.err == nil && n.s != nil {
			if dl, _ := n.s.source(); dl != nil && dl.errSnapshot() != nil {
				n.discard()
				return nil
			}
		}
		return n
	}
	n.discard()
	return nil
}

func (p *Player) level() string {
	if p.Quality != nil {
		return p.Quality()
	}
	return "exhigh"
}

// A lyricsLoad is a track's lyrics on their way, in lines once done closes.
type lyricsLoad struct {
	done  chan struct{}
	lines []lyrics.Line
}

func startLyrics(t netease.Track) *lyricsLoad {
	l := &lyricsLoad{done: make(chan struct{})}
	go func() {
		defer close(l.done)
		l.lines = fetchLyrics(t)
	}()
	return l
}

// showLyrics shows the lyrics of t, what plays, as from has them, then ones
// sung word by word in their place if another source has them: unless t
// plays no more, or its lyrics are asked for again meanwhile.
func (p *Player) showLyrics(t netease.Track, from *lyricsLoad) {
	p.lyricsGen++
	gen, load := p.gen, p.lyricsGen
	show := func(lines []lyrics.Line, tell bool) {
		p.post(func() {
			if gen != p.gen || load != p.lyricsGen {
				return
			}
			p.lyrics, p.lyricsLoaded = lines, true
			if tell && p.Changed != nil {
				p.Changed()
			}
		})
	}
	again := p.lyricsLoaded
	shown := false
	select {
	case <-from.done:
		// What a preload has in already shows at once.
		p.lyrics, p.lyricsLoaded, shown = from.lines, true, true
	default:
	}
	go func() {
		<-from.done
		lines := from.lines
		if !shown {
			show(lines, again)
		}
		if wantsMoreWords(t, lines) || wantsFoundLyrics(t, lines) {
			// Lyrics found of another song or version are left out:
			// their words and NetEase's translations would not agree (#221).
			if more := MoreWords(t); len(more) > 0 && lyrics.Agrees(more, lines) {
				show(lyrics.KeepTranslations(more, lines), true)
			}
		}
	}()
}

// ReloadLyrics fetches again the lyrics of what plays, and of what is loaded
// to play next, if changed says so of them: the listener chose lyrics of
// their own for it or put them away.
func (p *Player) ReloadLyrics(changed func(netease.Track) bool) {
	if n := p.pre; n != nil && changed(n.track) {
		n.words = startLyrics(n.track)
	}
	if p.track != nil && changed(*p.track) {
		p.showLyrics(*p.track, startLyrics(*p.track))
	}
}

// fetchLyrics fetches a track's lyrics, or none.
func fetchLyrics(t netease.Track) []lyrics.Line {
	lines, _ := FetchLyrics(t, lyricsOf)
	return lines
}

// FetchLyrics fetches a track's lyrics, as they play and as they are saved:
// those the listener chose for it, before any other. A downloaded song is
// still NetEase's, whose lyrics of gives; a file put in the folder by hand
// has only the .lrc beside it, if any, or those written into it, which is
// also what a downloaded song falls back to offline, or when NetEase has
// none. The error is of's, where nothing else has any.
func FetchLyrics(t netease.Track, of func(id int64) (netease.LyricTexts, error)) ([]lyrics.Line, error) {
	if lines := ownLyrics(t); len(lines) > 0 {
		return lines, nil
	}
	var err error
	if t.ID > 0 {
		var got netease.LyricTexts
		if got, err = of(t.ID); err == nil {
			if lines := lyrics.AddRoman(lyrics.Build(got.LRC, got.Translation, got.YRC), got.Roman); len(lines) > 0 {
				return lines, nil
			}
		}
	}
	if rel, ok := strings.CutPrefix(t.LocalPath, "nas-file:"); ok {
		resp, e := http.Get(os.Getenv("CLOUDY_BASE") + "api/local/lyrics?path=" + url.QueryEscape(rel))
		if e == nil {
			defer resp.Body.Close()
			var doc struct{ Lyrics string }
			if resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&doc) == nil {
				if lines := lyrics.FromText(doc.Lyrics); len(lines) > 0 {
					return lines, nil
				}
			}
		}
		return nil, err
	}
	if t.LocalPath != "" {
		if b, e := os.ReadFile(strings.TrimSuffix(t.LocalPath, filepath.Ext(t.LocalPath)) + ".lrc"); e == nil {
			if lines := lyrics.FromText(string(b)); len(lines) > 0 {
				return lines, nil
			}
		}
		// Lyrics a tagging app wrote into the file itself.
		if lines := lyrics.FromText(local.LyricsOf(t.LocalPath)); len(lines) > 0 {
			return lines, nil
		}
	}
	return nil, err
}

// OwnLyrics, if set, returns the lyrics the listener chose for t, an .lrc
// file of their own (1.4.0): they go before any other, and are not swapped
// for words found elsewhere. None if none was chosen.
var OwnLyrics func(t netease.Track) []lyrics.Line

func ownLyrics(t netease.Track) []lyrics.Line {
	if OwnLyrics == nil {
		return nil
	}
	return OwnLyrics(t)
}

// MoreWords, if set, finds word-timed lyrics of t elsewhere, for songs
// NetEase has only line-timed lyrics of; none if it finds none.
var MoreWords func(t netease.Track) []lyrics.Line

// wantsMoreWords reports whether lines of t are timed only by line, their
// words running at one pace, and so worth looking for elsewhere.
func wantsMoreWords(t netease.Track, lines []lyrics.Line) bool {
	return MoreWords != nil && t.ID > 0 && t.ProgramID == 0 && len(lines) > 0 && !lyrics.IsPlain(lines) && !anyTimed(lines) && len(ownLyrics(t)) == 0
}

// wantsFoundLyrics reports whether t, a song of the listener's cloud drive
// with no lyrics on NetEase, neither in the catalog nor in the drive, is
// worth looking for elsewhere by its name, artists and length.
func wantsFoundLyrics(t netease.Track, lines []lyrics.Line) bool {
	return MoreWords != nil && t.ID > 0 && t.ProgramID == 0 && len(lines) == 0 && t.Privilege != nil && t.Privilege.Cs
}

func anyTimed(lines []lyrics.Line) bool {
	for _, l := range lines {
		if l.Timed {
			return true
		}
	}
	return false
}

// CoverSize is how many pixels across the cover the system's media
// controls get is (Windows' SMTC, and the wallpapers and widgets that read
// it): 0 as NetEase keeps it, which may be thousands across.
var CoverSize atomic.Int32

func init() { CoverSize.Store(600) }

// coverURL is where the cover of t for the media controls is, at CoverSize.
func coverURL(t netease.Track) string {
	pic := t.Album.PicURL
	if n := int(CoverSize.Load()); n > 0 {
		return netease.Sized(pic, n)
	}
	return strings.Replace(pic, "http://", "https://", 1)
}

// fetchCover fetches a track's cover; tests keep it off the network.
var fetchCover = func(t netease.Track) ([]byte, error) {
	return netease.Fetch(coverURL(t))
}

// watchEnd tells nearEnd, while out plays its last stretch, how much of it
// is left, until stop closes done.
func (p *Player) watchEnd(gen int, out *audio.Player, length time.Duration, done chan struct{}) {
	lead := preloadLead + p.crossfade()
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			if !out.Playing() {
				continue
			}
			total := out.Duration()
			if total <= 0 {
				total = length
			}
			if total <= 0 {
				continue
			}
			left := total - out.Position()
			if left > lead {
				continue
			}
			p.post(func() {
				if gen == p.gen {
					p.nearEnd(left)
				}
			})
		}
	}()
}

// crossfade is how long songs fade into each other, as the settings say:
// 0 for not at all.
func (p *Player) crossfade() time.Duration {
	if p.Crossfade == nil {
		return 0
	}
	return p.Crossfade()
}

// nearEnd readies what plays next, left before the track playing ends:
// loads it, and as the end comes, fades one into the other.
func (p *Player) nearEnd(left time.Duration) {
	if !p.playing || p.out == nil || p.seeking || p.track == nil {
		return
	}
	at := p.nextPosition()
	if at < 0 || p.repeat == RepeatOne || p.StopAfterSong || p.Again() {
		return
	}
	next := p.queue[p.order[at]]
	if n := p.pre; n == nil || n.at != at || n.id != next.ID || n.level != p.level() {
		if n != nil {
			n.discard()
		}
		p.startPreload(at)
	}
	d := p.crossfade()
	// Episodes play on as they are, and a track shorter than the fades
	// does not fade.
	if d <= 0 || p.track.ProgramID != 0 || next.ProgramID != 0 ||
		p.Duration() < 3*d || next.Length() < 3*d {
		return
	}
	if left > d || p.endFade == p.gen {
		return
	}
	p.endFade = p.gen
	if n := p.pre; n.ready() && n.err == nil {
		p.crossTo(at, d)
		return
	}
	// The next is not in yet: this one fades out as it ends, the next in
	// as it starts.
	p.fade.fade(0, left, nil)
	p.fadeInNext = d
}

// A tail is a track faded out on its own, under the next fading in.
type tail struct {
	fade fader
	out  *audio.Player
	s    stream
}

// close stops the tail's player and its download.
func (t *tail) close() {
	t.out.Pause()
	s, out := t.s, t.out
	time.AfterFunc(100*time.Millisecond, func() {
		if s != nil {
			dl, _ := s.source()
			dl.Close()
		}
		out.Close()
	})
}

// crossTo plays the track at order[at], loaded, fading in over d, while
// the one playing fades out under it.
func (p *Player) crossTo(at int, d time.Duration) {
	p.tellListened(true)
	out, s := p.out, p.stream
	level, gain := p.fade.detach()
	p.out, p.stream = nil, nil
	p.fadeInNext = d
	p.loadAttempt(at, 0, true, 0, 1, 0)
	t := &tail{out: out, s: s}
	t.fade.gain = gain
	t.fade.attach(out, level)
	p.tail = t
	t.fade.fade(0, d, func() {
		p.post(func() {
			if p.tail == t {
				p.tail = nil
			}
			t.close()
		})
	})
}

// cutTail fades out quickly what still fades out under the track playing.
func (p *Player) cutTail() {
	t := p.tail
	if t == nil {
		return
	}
	p.tail = nil
	t.fade.fade(0, fadeOut, func() { p.post(t.close) })
}
