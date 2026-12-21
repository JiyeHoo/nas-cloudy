package app

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/recognition"
)

// Automation lets tools on this computer operate Cloudy as the listener
// would: Claude Code or Codex, through the cloudy-dev MCP server. They read
// what the app shows and does (automationState, ui_inspect), and act
// through its commands or its controls, with input the windows take as
// they take the mouse's and the keyboard's, out of sight too. It listens
// on a socket only the listener's account can reach (automation_server.go),
// always: there is no setting for it.

const automationProtocol = 4

// automationDriving counts the AI control requests being carried out:
// what they do happens in the window as it is, out of sight too, and
// brings no window to the front nor takes the keyboard (showMain), as a
// person's same press would (opening Settings shows the main window).
// The show and restore actions are how the AI brings one back.
var automationDriving atomic.Int32

// automationLast is when the last AI control request ended, in Unix
// nanoseconds: what it set going finishes after it (a window posted to
// show, an animation), still the AI's.
var automationLast atomic.Int64

// automationEnd ends a request automationDriving counted.
func automationEnd() {
	automationLast.Store(time.Now().UnixNano())
	automationDriving.Add(-1)
}

// automationQuiet reports whether what the app does now is the AI's, a
// request being carried out or one just ended: windows show behind what
// the listener works in, taking no keyboard, and the main window and
// the Mini window swap with no animation over the desktop.
func automationQuiet() bool {
	return automationDriving.Load() > 0 || time.Since(time.Unix(0, automationLast.Load())) < 2*time.Second
}

func init() {
	// Input sent here moves no cursor on the screen, yet Now Playing calms
	// while the screen's cursor stands still (np_calm.go): the pointer is
	// where automation left it, until the real cursor moves.
	screen := npCursor
	npCursor = func() mygo.Point {
		real := screen()
		automationCursor.Lock()
		defer automationCursor.Unlock()
		if real != automationCursor.real {
			automationCursor.real, automationCursor.set = real, false
		}
		if automationCursor.set {
			return automationCursor.at
		}
		return real
	}
}

// automationCursor is where automation input last left the pointer, on the
// screen, and where the screen's cursor was then.
var automationCursor struct {
	sync.Mutex
	at, real mygo.Point
	set      bool
}

// movedPointer records where input to w left the pointer.
func movedPointer(w *mygo.Window, p *mygo.AutomationPoint) {
	if p == nil {
		return
	}
	var cb mygo.Rectangle
	mygo.RunOnMain(func() { cb = w.ContentBounds() })
	automationCursor.Lock()
	automationCursor.at = mygo.Point{X: cb.X + int(math.Round(p.X)), Y: cb.Y + int(math.Round(p.Y))}
	automationCursor.set = true
	automationCursor.Unlock()
}

type automationRequest struct {
	Action     string               `json:"action"`
	Window     string               `json:"window,omitempty"`
	UI         mygo.AutomationInput `json:"ui,omitzero"`
	Page       string               `json:"page,omitempty"`
	ID         int64                `json:"id,omitempty"`
	Query      string               `json:"query,omitempty"`
	Paths      []string             `json:"paths,omitempty"`
	PositionMS *int64               `json:"position_ms,omitempty"`
	Volume     *float64             `json:"volume,omitempty"`
	Enabled    *bool                `json:"enabled,omitempty"`
	// Focus brings a window shown or restored to the front, with the
	// keyboard; without it, it shows behind what the listener works in.
	Focus  bool `json:"focus,omitempty"`
	Index  *int `json:"index,omitempty"`
	Width  int  `json:"width,omitempty"`
	Height int  `json:"height,omitempty"`
	// Args holds what a command added after these fields takes, as its
	// entry in automationActions says: the MCP server passes it on as is.
	Args map[string]any `json:"args,omitempty"`
}

type automationResponse struct {
	Error    string                 `json:"error,omitempty"`
	Protocol int                    `json:"protocol,omitempty"`
	App      *automationApp         `json:"app,omitempty"`
	State    *automationState       `json:"state,omitempty"`
	UI       *mygo.AutomationResult `json:"ui,omitempty"`
	PNG      []byte                 `json:"png,omitempty"`
}

// automationApp tells the MCP server which Cloudy it reached.
type automationApp struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	PID      int    `json:"pid"`
	Exe      string `json:"exe"`
	Isolated bool   `json:"isolated"`
	// Actions and Pages are the commands and pages this Cloudy offers, so
	// that a server built before them can still offer them.
	Actions []automationActionInfo `json:"actions"`
	Pages   []string               `json:"pages"`
}

type automationTrack struct {
	ID       int64  `json:"id,string"`
	Name     string `json:"name"`
	Artist   string `json:"artist,omitempty"`
	Duration int64  `json:"duration_ms"`
	Local    bool   `json:"local"`
}

type automationWindow struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Visible   bool   `json:"visible"`
	Minimized bool   `json:"minimized"`
}

type automationState struct {
	Page       string `json:"page"`
	PageID     int64  `json:"page_id,omitempty"`
	Search     string `json:"search,omitempty"`
	NowPlaying bool   `json:"now_playing"`
	// NowPlayingCalm is Now Playing faded to its calm view after the
	// pointer stood still: the first press only wakes it (np_calm.go).
	NowPlayingCalm bool `json:"now_playing_calm,omitempty"`
	Settings       bool `json:"settings"`
	QueueOpen      bool `json:"queue_open"`
	// SongRecognition is the 听歌识曲 dialog (Windows), Recognizing whether
	// it is capturing or matching now.
	SongRecognition bool               `json:"song_recognition"`
	Recognizing     bool               `json:"recognizing,omitempty"`
	SignedIn        bool               `json:"signed_in"`
	User            string             `json:"user,omitempty"`
	UserID          int64              `json:"user_id,omitempty"`
	Playing         bool               `json:"playing"`
	Loading         bool               `json:"loading"`
	Ready           bool               `json:"ready"`
	PositionMS      int64              `json:"position_ms"`
	DurationMS      int64              `json:"duration_ms"`
	Volume          float64            `json:"volume"`
	Track           *automationTrack   `json:"track,omitempty"`
	Queue           []automationTrack  `json:"queue"`
	QueueCount      int                `json:"queue_count"`
	PlaybackError   string             `json:"playback_error,omitempty"`
	Windows         []automationWindow `json:"windows"`
	// Output is the format the audio output plays in while it is open.
	Output *automationOutput `json:"output,omitempty"`
	// Together is the 一起听 room the listener is in, if any.
	Together *automationTogether `json:"together,omitempty"`
}

// automationTogether is a 一起听 room as app_state shows it.
type automationTogether struct {
	Room      string `json:"room"`
	Connected bool   `json:"connected"`
	Partner   string `json:"partner,omitempty"`
	Unstable  bool   `json:"unstable,omitempty"`
	PanelOpen bool   `json:"panel_open,omitempty"`
	// TheirSong and TheirMS are where the other member was last known
	// to be.
	TheirSong int64 `json:"their_song,omitempty"`
	TheirMS   int64 `json:"their_ms,omitempty"`
}

// automationOutput is the audio output's format: exclusive with the
// device to itself, else shared, with why where exclusive was asked for.
type automationOutput struct {
	Rate      int    `json:"rate"`
	Bits      int    `json:"bits"`
	Float     bool   `json:"float,omitempty"`
	Channels  int    `json:"channels"`
	Exclusive bool   `json:"exclusive"`
	Shared    string `json:"shared,omitempty"`
}

var automationPages = [...]string{
	pageHome: "home", pageDaily: "daily", pageCharts: "charts", pagePlaylist: "playlist",
	pageSearch: "search", pageFM: "fm", pageArtist: "artist", pageAlbum: "album", pageUser: "user",
	pagePodcast: "podcast", pagePodcasts: "podcasts", pageDownloads: "downloads", pageRecent: "recent",
	pageCloud: "cloud", pageStyle: "style", pageLocal: "local", pageWeek: "week", pageHistoryDaily: "history_daily",
}

// automate answers a request of the MCP server. It runs off the main
// thread: input waits between its presses and releases for frames to draw.
func (a *app) automate(req automationRequest) (resp automationResponse, err error) {
	var tracks []netease.Track
	if req.Action == "play_files" {
		if len(req.Paths) == 0 || len(req.Paths) > 32 {
			return resp, errors.New("provide 1 to 32 absolute paths to local audio files")
		}
		for _, path := range req.Paths {
			if !filepath.IsAbs(path) {
				return resp, errors.New("audio paths must be absolute")
			}
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				return resp, fmt.Errorf("audio file unavailable: %s", filepath.Base(path))
			}
		}
		var skipped int
		tracks, skipped = droppedTracks(req.Paths, "")
		if skipped != 0 || len(tracks) != len(req.Paths) {
			return resp, errors.New("one or more paths are not supported audio files")
		}
	}
	var capture, uiWin *mygo.Window
	err = errors.New("Cloudy event loop has stopped")
	mygo.RunOnMain(func() {
		switch req.Action {
		case "hello":
			resp.Protocol = automationProtocol
			exe, _ := os.Executable()
			resp.App = &automationApp{Name: mygo.App.Name(), Version: mygo.App.Version(), PID: os.Getpid(), Exe: exe, Isolated: isolatedProfile,
				Actions: automationActions, Pages: automationPageNames()}
			err = nil
		case "state":
			err = nil
		case "quit":
			if !isolatedProfile {
				err = errors.New("only an isolated profile quits through automation")
				return
			}
			err = nil
		case "capture":
			// Drawn off the main thread (below), out of sight too.
			capture, err = a.automationWindow(req.Window)
			return
		case "play_files":
			a.playList(tracks, false)
			err = nil
		case "ui":
			// The input itself goes off the main thread (below): it waits
			// between presses, moves and releases for frames to draw.
			uiWin, err = a.automationWindow(req.Window)
			return
		default:
			automationDriving.Add(1)
			err = a.automationAction(req)
			automationEnd()
		}
		if err == nil {
			state := a.automationState()
			resp.State = &state
		}
	})
	if uiWin != nil && err == nil {
		var result mygo.AutomationResult
		automationDriving.Add(1)
		result, err = uiWin.Automate(req.UI)
		automationEnd()
		resp.UI = &result
		if err == nil {
			movedPointer(uiWin, result.Pointer)
		}
		if err == nil && req.UI.Action != "inspect" {
			mygo.RunOnMain(func() {
				state := a.automationState()
				resp.State = &state
			})
		}
	}
	if capture != nil && err == nil {
		resp.PNG, err = capture.AutomationCapture()
	}
	return
}

func (a *app) automationWindow(name string) (*mygo.Window, error) {
	var w *mygo.Window
	switch name {
	case "", "main":
		w = a.win
	case "mini":
		w = a.miniWin
	case "lyrics":
		w = a.deskWin
	case "mini-panel":
		w = a.more.miniMore.win
	default:
		return nil, fmt.Errorf("unknown window %q", name)
	}
	if w == nil || w.IsDestroyed() {
		return nil, fmt.Errorf("window %q is not open", name)
	}
	return w, nil
}

func (a *app) automationAction(req automationRequest) error {
	switch req.Action {
	case "navigate":
		r, err := automationRoute(req.Page, req.ID, req.Query)
		if err != nil {
			return err
		}
		a.settingsView.open = false
		if r.page == pageSearch {
			a.search(r.query)
		} else {
			a.open(r)
		}
	case "back":
		a.back()
	case "forward":
		a.goForward()
	case "open_settings":
		a.openSettings()
	case "close_settings":
		a.settingsView.open = false
	case "open_now_playing", "open_queue":
		if a.pl.Current() == nil {
			return errors.New("load a track before opening Now Playing")
		}
		a.settingsView.open = false
		a.nowPlaying = true
		if req.Action == "open_queue" {
			a.npPane = paneQueue
		}
	case "open_song_recognition":
		if !recognition.Available {
			return errors.New("song recognition is only on Windows")
		}
		a.settingsView.open = false
		a.openSongRecognition()
	case "close_song_recognition":
		a.closeSongRecognition()
	case "close_now_playing":
		a.nowPlaying = false
	case "open_mini":
		if a.miniWin == nil || !a.miniWin.IsVisible() {
			a.showMini()
		}
	case "close_mini":
		if a.miniWin != nil {
			a.closeMini()
		}
	case "set_desktop_lyrics":
		if req.Enabled == nil {
			return errors.New("set_desktop_lyrics requires enabled")
		}
		if a.settings.DeskLyrics != *req.Enabled {
			a.toggleDeskLyrics()
		}
	case "pause", "resume":
		if a.pl.Current() == nil {
			return errors.New("there is no current track")
		}
		if a.pl.Playing() != (req.Action == "resume") {
			a.pl.TogglePlay()
		}
	case "next":
		a.pl.Next()
	case "previous":
		a.pl.Prev()
	case "play_queue_item":
		if req.Index == nil || *req.Index < 0 || *req.Index >= len(a.pl.Queue()) {
			return errors.New("queue index is outside the current queue")
		}
		a.pl.Jump(*req.Index)
	case "together_open":
		a.settingsView.open = false
		a.openTogether(a.pl.Current())
	case "together_create":
		if a.profile == nil || a.together.in {
			return errors.New("together_create needs a signed-in account in no room")
		}
		a.togetherCreate(a.pl.Current(), 0)
	case "together_join":
		link, _ := req.Args["link"].(string)
		if a.profile == nil || a.together.in || link == "" {
			return errors.New("together_join needs a signed-in account in no room, and args.link")
		}
		a.togetherJoin(link)
	case "together_leave":
		if !a.together.in {
			return errors.New("not in a 一起听 room")
		}
		a.togetherLeave()
	case "seek":
		if req.PositionMS == nil || *req.PositionMS < 0 || *req.PositionMS > a.pl.Duration().Milliseconds() || !a.pl.Ready() {
			return errors.New("seek requires a ready track and a position_ms inside it")
		}
		a.pl.Seek(time.Duration(*req.PositionMS) * time.Millisecond)
	case "set_volume":
		if req.Volume == nil || math.IsNaN(*req.Volume) || *req.Volume < 0 || *req.Volume > 1 {
			return errors.New("volume must be from 0 through 1")
		}
		a.nudgeVolume(*req.Volume - a.volume)
	case "show", "hide", "minimize", "restore", "resize":
		w, err := a.automationWindow(req.Window)
		if err != nil {
			return err
		}
		switch req.Action {
		case "show", "restore":
			if req.Focus {
				w.Restore()
				w.Show()
				w.Focus()
			} else {
				// Restored from the tray or the taskbar without taking the
				// listener's keyboard or coming to the front.
				w.ShowInactive()
			}
		case "hide":
			w.Hide()
		case "minimize":
			w.Minimize()
		case "resize":
			if req.Width < 1 || req.Width > 3840 || req.Height < 1 || req.Height > 2160 {
				return errors.New("resize requires width 1–3840 and height 1–2160 in DIPs")
			}
			w.SetContentSize(req.Width, req.Height)
		}
	default:
		return fmt.Errorf("unknown application action %q; this Cloudy has: %s", req.Action, automationActionNames())
	}
	a.syncThumbs()
	a.redraw()
	return nil
}

func automationRoute(page string, id int64, query string) (route, error) {
	for i, name := range automationPages {
		if name != page {
			continue
		}
		r := route{page: pageKind(i)}
		switch r.page {
		case pagePlaylist, pageAlbum, pageArtist, pageUser, pagePodcast:
			if id <= 0 {
				return route{}, errors.New("this page requires a positive ID")
			}
			r.id = id
		case pageSearch:
			if query = strings.TrimSpace(query); query == "" || len(query) > 512 {
				return route{}, errors.New("search requires a query up to 512 UTF-8 bytes")
			}
			r.query = query
		}
		return r, nil
	}
	return route{}, fmt.Errorf("unknown Cloudy page %q", page)
}

func (a *app) automationState() automationState {
	page := "unknown"
	if a.route.page >= 0 && int(a.route.page) < len(automationPages) {
		page = automationPages[a.route.page]
	}
	queue := a.pl.Queue()
	out := automationState{
		Page: page, PageID: a.route.id, Search: a.route.query, NowPlaying: a.nowPlaying,
		NowPlayingCalm: a.nowPlaying && a.more.npCalm.calm,
		Settings:       a.settingsView.open, QueueOpen: a.nowPlaying && a.npPane == paneQueue, SignedIn: a.profile != nil,
		SongRecognition: a.songRecognition.open, Recognizing: a.songRecognition.cancel != nil,
		Playing: a.pl.Playing(), Loading: a.pl.Loading(), Ready: a.pl.Ready(),
		PositionMS: a.pl.Position().Milliseconds(), DurationMS: a.pl.Duration().Milliseconds(),
		Volume: a.volume, PlaybackError: a.pl.Err(), QueueCount: len(queue), Queue: make([]automationTrack, 0, min(len(queue), 100)),
	}
	if a.profile != nil {
		out.User, out.UserID = a.profile.Nickname, a.profile.UserID
	}
	if f, open := audio.OutputFormat(); open {
		out.Output = &automationOutput{Rate: f.Rate, Bits: f.Bits, Float: f.Float, Channels: f.Channels, Exclusive: f.Exclusive}
		if f.Shared != nil {
			out.Output.Shared = f.Shared.Error()
		}
	}
	describe := func(tr netease.Track) automationTrack {
		var artists []string
		for _, artist := range tr.Artists {
			artists = append(artists, artist.Name)
		}
		return automationTrack{ID: tr.ID, Name: tr.Name, Artist: strings.Join(artists, " / "), Duration: tr.Duration, Local: tr.LocalPath != ""}
	}
	if track := a.pl.Current(); track != nil {
		current := describe(*track)
		out.Track = &current
	}
	for _, track := range queue[:min(len(queue), 100)] {
		out.Queue = append(out.Queue, describe(track))
	}
	if t := &a.together; t.in {
		out.Together = &automationTogether{Room: t.room.ID, Connected: t.room.Connected, Unstable: t.unstable, PanelOpen: t.open,
			TheirSong: t.them.song, TheirMS: t.them.posAt(time.Now()).Milliseconds()}
		if m, ok := a.togetherPartner(); ok {
			out.Together.Partner = m.Nickname
		}
	}
	for _, name := range []string{"main", "mini", "lyrics"} {
		if w, err := a.automationWindow(name); err == nil {
			x, y := w.AutomationSize()
			out.Windows = append(out.Windows, automationWindow{Name: name, Title: w.Title(), Width: x, Height: y, Visible: w.IsVisible(), Minimized: w.IsMinimized()})
		}
	}
	// The mini window's panel, while it is open (mini_more.go).
	if w, err := a.automationWindow("mini-panel"); err == nil {
		x, y := w.AutomationSize()
		out.Windows = append(out.Windows, automationWindow{Name: "mini-panel", Title: w.Title(), Width: x, Height: y, Visible: w.IsVisible(), Minimized: w.IsMinimized()})
	}
	return out
}
