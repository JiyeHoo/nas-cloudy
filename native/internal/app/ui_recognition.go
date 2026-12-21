package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/recognition"
)

var iconRecognition = strokeIcon(`<path d="M3 10v4m4-8v12m5-15v18m5-15v12m4-8v4"/>`)

type recognitionView struct {
	open    bool
	request context.Context
	cancel  context.CancelFunc

	// status is why nothing was found, note what to know of what was.
	status, note string
	results      []recognition.Result

	// How the listening under way goes: seconds heard and asks missed, as
	// they change, and the level, which the meter reads as it draws.
	heard, missed int
	level         *atomic.Uint32 // float32 bits
	meter         levelMeter
}

// recognizeSong listens and asks what plays; tests replace it.
var recognizeSong = recognition.Recognize

// recognitionLimit bounds a recognition: 15 seconds heard, the silence
// before them and the asks.
const recognitionLimit = 45 * time.Second

func (a *app) songRecognitionButton(c *ui.Context, field ui.Element) {
	if recognition.Available {
		// Its tip goes after the field, whose popup opens below it.
		iconButton(c.Key("song-recognition"), iconRecognition, 15, a.pal.muted, "听歌识曲").Size(24, 28).
			TooltipAt("听歌识曲", field, ui.AnchorEnd, ui.AnchorStart).OnClick(func() {
			a.openSongRecognition()
			a.startSongRecognition()
		})
	}
}

// openSongRecognition opens the dialog to listen, whatever it last showed:
// Escape closes it from its records too.
func (a *app) openSongRecognition() {
	a.recognized.open, a.recognized.sure = false, false
	a.songRecognition.open = true
}

func (a *app) closeSongRecognition() {
	a.songRecognition.open = false
	a.cancelSongRecognition()
}

func (a *app) cancelSongRecognition() {
	s := &a.songRecognition
	if s.cancel != nil {
		s.cancel()
		s.request, s.cancel = nil, nil
		s.status = ""
	}
}

// recognitionSource is what the listener has songs heard from.
func (a *app) recognitionSource() recognition.Source {
	if a.settings.RecognizeMic {
		return recognition.Microphone
	}
	return recognition.System
}

// setRecognitionSource hears songs from another source, at once.
func (a *app) setRecognitionSource(mic bool) {
	if a.settings.RecognizeMic == mic {
		return
	}
	a.settings.RecognizeMic = mic
	a.settings.save()
	a.cancelSongRecognition()
	a.startSongRecognition()
}

func (a *app) startSongRecognition() {
	s := &a.songRecognition
	if !s.open || s.cancel != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), recognitionLimit)
	s.request, s.cancel = ctx, cancel
	s.status, s.note, s.results = "", "", nil
	s.heard, s.missed = 0, 0
	level := &atomic.Uint32{}
	s.level = level
	source := a.recognitionSource()
	go func() {
		heard, missed := 0, 0
		results, err := recognizeSong(ctx, source, func(p recognition.Progress) {
			level.Store(math.Float32bits(p.Level))
			h, m := int(p.Heard/time.Second), p.Missed
			if h == heard && m == missed {
				return
			}
			heard, missed = h, m
			a.post(func() {
				if s := &a.songRecognition; s.request == ctx {
					s.heard, s.missed = h, m
				}
			})
		})
		// The match is asked without the account, which says nothing of what
		// this listener may play: every VIP song came greyed, and stayed so
		// for a member (1.4.1). Ask again as them.
		tracks := recognizedTracks(ctx, results)
		for i := range results {
			results[i].Track = tracks[i]
		}
		timedOut := ctx.Err() == context.DeadlineExceeded
		a.post(func() {
			if a.songRecognition.request == ctx {
				a.songRecognized(source, results, err, timedOut)
			}
		})
	}()
}

// songRecognized shows what a recognition from source came to.
func (a *app) songRecognized(source recognition.Source, results []recognition.Result, err error, timedOut bool) {
	s := &a.songRecognition
	a.cancelSongRecognition()
	s.results, s.status = results, recognitionStatus(source, len(results), err, timedOut)
	if len(results) > 0 {
		// The likeliest: the others are candidates for the same sound.
		a.rememberRecognized(results[0].Track, time.Now())
	}
	// What was heard may be Cloudy's own.
	t := a.pl.Current()
	if source == recognition.System && t != nil && a.pl.Playing() {
		for _, r := range results {
			if r.Track.ID == t.ID {
				s.note = "这就是 Cloudy 正在播放的歌。"
			}
		}
	}
}

// recognitionStatus is why a recognition found nothing, none if it did.
func recognitionStatus(source recognition.Source, found int, err error, timedOut bool) string {
	mic := source == recognition.Microphone
	switch {
	case found > 0:
		return ""
	case timedOut:
		return "识别超时，请重试。"
	case errors.Is(err, recognition.ErrNoAudio) && mic:
		return "麦克风没有收到声音，靠近一些再试。"
	case errors.Is(err, recognition.ErrNoAudio):
		return "没听到声音。请在 Windows 默认输出设备上播放音乐，再试一次。"
	case errors.Is(err, recognition.ErrDenied) && mic:
		return "无法使用麦克风。请在 Windows 设置的“隐私和安全性 → 麦克风”里允许桌面应用访问。"
	case errors.Is(err, recognition.ErrNoDevice) && mic:
		return "没有找到麦克风。"
	case errors.Is(err, recognition.ErrNoDevice):
		return "没有找到 Windows 的默认输出设备。"
	case errors.Is(err, recognition.ErrMatch):
		return "暂时无法匹配歌曲，请检查网络后重试。"
	case err != nil && mic:
		return "无法使用麦克风，请检查 Windows 的默认录音设备。"
	case err != nil:
		return "无法采集系统音频，请检查 Windows 的默认输出设备。"
	}
	return "没找到匹配的歌，可以换一段再试。"
}

// recognitionDetailWait bounds how long results wait for their details.
const recognitionDetailWait = 4 * time.Second

// recognizedTracks is the songs of results as the listener has them, with
// their privileges, or as the match gave them where NetEase does not answer
// in time.
func recognizedTracks(ctx context.Context, results []recognition.Result) []netease.Track {
	tracks := make([]netease.Track, len(results))
	ids := make([]int64, len(results))
	for i, r := range results {
		tracks[i], ids[i] = r.Track, r.Track.ID
	}
	if len(ids) == 0 {
		return tracks
	}
	got := make(chan []netease.Track, 1)
	go func() {
		songs, _ := privilegeDetails(ids) // as many as came
		got <- songs
	}()
	var songs []netease.Track
	select {
	case songs = <-got:
	case <-ctx.Done():
	case <-time.After(recognitionDetailWait):
	}
	for _, song := range songs {
		for i := range tracks {
			if tracks[i].ID == song.ID {
				tracks[i] = song
			}
		}
	}
	return tracks
}

// recognizedRow is a song found: its cover and name go to its album, its
// artists to theirs. when is when it was, for a record.
func (a *app) recognizedRow(c *ui.Context, order int, result recognition.Result, when string, ink paneInk) {
	track := result.Track
	playable := track.Playable()
	row := ui.Row(c.Key(track.ID)).AlignItems(ui.Center).Gap(10)
	anim := motionLand
	anim.Delay = time.Duration(min(order, 6)) * 40 * time.Millisecond
	a.enterAfterPaint(row, ui.Pose{Fade: 1, Y: 4}, anim)
	row.Children(func() {
		album := track.Album.ID != 0
		cover := ui.ButtonBase(c.Key("album-cover")).Size(40, 40).Radius(8).FocusRing(false).Label("查看专辑 " + track.Album.Name).Disabled(!album)
		cover.Children(func() { a.coverBox(c, "cover", track.Album.PicURL, 96, 40, 8) })
		if album {
			cover.Tooltip("查看专辑：" + track.Album.Name)
			a.pressPose(cover, 0.97)
			cover.OnClick(func() { a.openPage(route{page: pageAlbum, id: track.Album.ID}) })
		}
		words := ui.Column(c).Grow(1).MinWidth(0).Gap(2)
		if !playable {
			cover.Opacity(0.42)
			words.Opacity(0.42)
		}
		words.Children(func() {
			// In a row, the link is as wide as its words.
			ui.Row(c.Key("title")).MinWidth(0).Children(func() {
				ui.RichText(c).SingleLine().FontSize(14).FontWeight(600).Shrink(1).MinWidth(0).Children(func() {
					if album {
						a.link(c.Key("name"), track.Name, ink.text, a.pal.accent, route{page: pageAlbum, id: track.Album.ID})
					} else {
						ui.Text(c, track.Name)
					}
				})
			})
			ui.Row(c.Key("by")).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				if track.Explicit() {
					explicitBadge(c, ink.muted, a.pal.bg, 13)
				}
				if !playable {
					ui.Text(c, "VIP").FontSize(9).FontWeight(800).TextColor(a.pal.accent).Padding(0, 4).Radius(3).Border(1, a.pal.accent.Alpha(0.6))
				}
				a.artistLinks(c, &track, ink.muted, ink.text).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
			})
		})
		label := "播放 " + track.Name
		if when != "" {
			ui.Text(c.Key("when"), when).FontSize(12).FontFeatures("tnum").TextColor(ink.muted)
		}
		if pos, ok := result.Position(time.Now()); ok {
			// Where the song has got to since it was heard, counting on.
			at := clock(pos)
			ui.Text(c.Key("match-time"), at).FontSize(12).FontFeatures("tnum").TextColor(ink.muted)
			label = "从 " + at + " 播放 " + track.Name
			if !result.HeardAt.IsZero() {
				c.After(time.Second)
			}
		}
		color := ink.text
		if !playable {
			color = ink.muted
		}
		iconButton(c.Key("play"), iconPlay, 16, color, label).Tooltip(label).OnClick(func() { a.playRecognized(result) })
		more := iconButton(c.Key("more"), iconMore, 16, ink.muted, "更多操作 "+track.Name).Tooltip("更多")
		if more.Clicked() {
			a.menuBelow(more, false, a.songActions(&track, 0), a.songHead(&track))
		}
	})
}

// playRecognized plays a song found, from where it was heard: one that looks
// unplayable is asked about again first, as a greyed song of a list is.
func (a *app) playRecognized(result recognition.Result) {
	play := func(t netease.Track) {
		a.closeSongRecognition()
		if at, ok := result.Position(time.Now()); ok {
			a.pl.PlayNowAt(t, at)
		} else {
			a.pl.PlayNow(t)
		}
	}
	tracks := []netease.Track{result.Track}
	if tracks[0].Playable() {
		play(tracks[0])
		return
	}
	a.playGrey(tracks, 0, func() { play(tracks[0]) })
}

// easedHeight builds a part of a dialog that grows and shrinks to what build
// puts in it, rather than jumping.
func (a *app) easedHeight(c *ui.Context, key string, build func()) {
	box := ui.Column(c.Key(key)).Shrink(0).Clip()
	var inner ui.Element
	box.Children(func() {
		inner = ui.Column(c.Key("inner")).Shrink(0)
		inner.Children(build)
	})
	if h := inner.LayoutBounds().H; h > 0 && a.motion > motionOff {
		box.Height(box.AnimateTo("height", h, motionPane))
	}
}

// recognitionWords is the line under the meter, or over what was found.
func (a *app) recognitionWords() string {
	s := &a.songRecognition
	switch {
	case s.cancel != nil && s.heard == 0:
		return "正在等待声音…"
	case s.cancel != nil && s.missed > 0:
		return fmt.Sprintf("还没认出来，再听一会儿… 已听 %d 秒", s.heard)
	case s.cancel != nil:
		return fmt.Sprintf("正在听… 已听 %d 秒", s.heard)
	case s.status != "":
		return s.status
	case s.note != "":
		return s.note
	case len(s.results) == 0 && a.settings.RecognizeMic:
		return "让麦克风听到要找的歌，再点击开始识曲。"
	case len(s.results) == 0:
		return "先在电脑上播放要找的歌，再点击开始识曲。"
	}
	return ""
}

// meterBars is how many levels the meter shows, and meterStep how often it
// takes one.
const (
	meterBars = 48
	meterStep = 60 * time.Millisecond
)

// levelMeter is the last levels heard, the newest at the end.
type levelMeter struct {
	levels [meterBars]float32
	at     time.Time
}

// step takes level at now, as often as meterStep.
func (m *levelMeter) step(now time.Time, level float32) {
	if now.Sub(m.at) > time.Second {
		*m = levelMeter{at: now}
	}
	for now.Sub(m.at) >= meterStep {
		m.at = m.at.Add(meterStep)
		copy(m.levels[:], m.levels[1:])
		// Loudness is heard by its ratios: quiet music moves the bars too.
		m.levels[meterBars-1] = float32(math.Sqrt(float64(clamp01(level))))
	}
}

// recognitionMeter shows what is being heard moving past, for the listener
// to see that something is. With motion off the words alone say it.
func (a *app) recognitionMeter(c *ui.Context) {
	if a.motion == motionOff {
		return
	}
	s := &a.songRecognition
	color := a.pal.accent
	ui.Box(c.Key("meter")).Height(36).Draw(func(p *ui.Painter, r ui.Rect) {
		if s.level == nil {
			return
		}
		s.meter.step(p.Now(), math.Float32frombits(s.level.Load()))
		w := r.W / float32(meterBars*2-3)
		// On its way to the next level, for the bars to move rather than
		// step: the oldest fades out on the left, the newest grows.
		on := clamp01(float32(p.Now().Sub(s.meter.at)) / float32(meterStep))
		for i, v := range s.meter.levels {
			h := max(w, r.H*v)
			if i == meterBars-1 {
				h *= on
			}
			at := float32(i) - on
			if at < 0 {
				continue
			}
			p.Fill(ui.Rect{X: r.X + (at-0.5)*2*w + w, Y: r.Y + (r.H-h)/2, W: w, H: h}, color.Alpha(min(1, at/8)), w/2)
		}
		p.AnimationFrame()
	})
}

func (a *app) songRecognitionDialog(c *ui.Context) {
	if !recognition.Available {
		return
	}
	s := &a.songRecognition
	a.dialog(c, "recognition", 0.25, &s.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		width, _ := c.Size()
		a.dialogPane(panel.Width(min(460, width-32)).Clip().TextColor(ink.text).Label("听歌识曲"), 26, false)
		panel.Children(func() {
			if a.recognized.open {
				dialogHeader(c, ink, "识曲记录", "只保存在这台电脑上，最多 50 首。", a.closeSongRecognition)
				a.easedHeight(c, "recognition-body", func() { a.recognizedList(c, ink) })
				dialogFooter(c, func() { a.recognizedFooter(c, ink) })
				return
			}
			dialogHeader(c, ink, "听歌识曲", "边听边认，最多 15 秒。只发送音频指纹给网易云。", a.closeSongRecognition)
			a.easedHeight(c, "recognition-body", func() {
				ui.Row(c.Key("source")).Padding(0, 28, 12, 28).Children(func() {
					at := 0
					if a.settings.RecognizeMic {
						at = 1
					}
					a.segmentedControl(c.Key("recognition-source"), &at, []string{"系统声音", "麦克风"}, true, func(i int) { a.setRecognitionSource(i == 1) })
				})
				ui.Column(c.Key("results")).Padding(4, 28, 4, 28).Gap(8).MinHeight(72).Justify(ui.Center).Children(func() {
					if s.cancel != nil {
						a.recognitionMeter(c)
					}
					if status := a.recognitionWords(); status != "" {
						ui.Text(c.Key("status"), status).FontSize(13).TextColor(ink.muted).LineHeight(1.5)
					}
					for i, result := range s.results {
						a.recognizedRow(c, i, result, "", ink)
					}
				})
			})
			dialogFooter(c, func() {
				a.footText(c.Key("records"), "识曲记录", ink.muted, ink).OnClick(func() {
					a.cancelSongRecognition()
					a.recognized.open = true
				})
				ui.Spacer(c)
				if s.cancel != nil {
					fillButton(c.Key("cancel"), "取消识别", nil, ink.hover, ink.text, !s.open).OnClick(a.cancelSongRecognition)
				} else {
					label := "开始识曲"
					if s.status != "" || len(s.results) != 0 {
						label = "再识别一次"
					}
					primaryButton(c.Key("start"), label, iconRecognition, a.pal, !s.open).OnClick(a.startSongRecognition)
				}
			})
		})
	})
	if !s.open && s.cancel != nil {
		a.cancelSongRecognition()
	}
}
