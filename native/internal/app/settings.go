package app

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/player"
)

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type settings struct {
	// Notch shows the quick player around the notch: the listener turns
	// it on.
	Notch bool `json:"notch"`
	// NotchActivity shows the cover and the music's levels beside the
	// notch while music plays, which hides the menu bar there.
	NotchActivity bool `json:"notchActivity"`
	// NotchVirtual keeps a notch of the app's own showing at the top of a
	// display without one; else it shows only while the pointer asks.
	NotchVirtual bool `json:"notchVirtual"`
	// NotchGreeted says the notch showed itself, once, as the first song
	// played (greet).
	NotchGreeted bool `json:"notchGreeted"`
	// DeckHints is how many times the home page's calendar showed, by
	// itself, that its pages flip; once the listener flips one, no more.
	DeckHints int `json:"deckHints,omitempty"`
	// DeckOrder is the order of the calendar's pages, by deckID, those not
	// in it after; DeckOff the pages the listener took out of it.
	DeckOrder []string `json:"deckOrder,omitempty"`
	DeckOff   []string `json:"deckOff,omitempty"`
	// Quality is the level of the streams: standard, higher, exhigh,
	// lossless or hires.
	Quality string `json:"quality"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// Font is the font of the app's text (uiFonts): empty for the default.
	Font string `json:"font,omitempty"`
	// LyricFont is the font of the lyrics, in Now Playing and on the
	// desktop, the same ids as Font: empty follows Font.
	LyricFont string `json:"lyricFont,omitempty"`
	// AlbumGrid shows the albums of local music and downloads sorted by
	// album as a grid of covers rather than a list (ui_album_grid.go).
	AlbumGrid bool `json:"albumGrid,omitempty"`
	// LiquidGlass floats the player bar as a capsule of glass. Off is kept
	// too, without omitempty: left out, it would load as the default.
	LiquidGlass  bool `json:"liquidGlass"`
	GlobalGlass  bool `json:"globalGlass,omitempty"`
	SidebarGlass bool `json:"sidebarGlass"`
	MainGlass    bool `json:"mainGlass"`
	// TopVeil keeps a veil of the scroll edge over the top of a page with a
	// cover at rest, for the window's own buttons to read over the cover's
	// colors (#35, PR #40 by mengzi0771). Off, the top shows the cover clear.
	TopVeil bool `json:"topVeil,omitempty"`
	// NpLight gives the line sung, the progress bar and the volume a faint
	// glow in Now Playing (ui_light.go). As for LiquidGlass, off is kept too.
	NpLight bool `json:"npLight"`
	// GlowLevel is how strong that glow is, from 0 to 1.
	GlowLevel float64 `json:"glowLevel"`
	// GlassClear is how clear the glass of the player bar is, from 0 to 1,
	// and GlassBend how far it bends what shows through.
	GlassClear float64 `json:"glassClear"`
	GlassBend  float64 `json:"glassBend"`
	// GlassClearDark is GlassClear in dark mode, once set there: until
	// then dark mode takes the light one's (glassClear).
	GlassClearDark *float64 `json:"glassClearDark,omitempty"`
	// GlassPanels makes menus, popovers, dialogs and the settings panes of
	// glass, else plain, which takes less of the GPU. Off is kept too.
	GlassPanels bool `json:"glassPanels"`
	// BarFrost glazes the player bar (and the batch bar over it) in frosted
	// glass, the glass plugin's, rather than the liquid glass of the bar's
	// own shader (barGlass), as by default. MenuLiquid and DialogLiquid
	// glaze the menus and popovers, and the dialogs and the settings, in
	// liquid glass rather than frosted, as 1.3.6 had them and they stay by
	// default (the user, 1.3.7-test.4); unset, GlobalGlass makes them
	// liquid, as it did, but what the listener chose stands (#55).
	// AnalysisFrost frosts the analysis pane's cards, liquid by default.
	BarFrost      bool  `json:"barFrost,omitempty"`
	MenuLiquid    *bool `json:"menuLiquid,omitempty"`
	DialogLiquid  *bool `json:"dialogLiquid,omitempty"`
	AnalysisFrost bool  `json:"analysisFrost,omitempty"`
	// MenuPlain, DialogPlain and AnalysisPlain leave one place of the
	// panes' glass (GlassPanels) plain: each place is 默认, 液态玻璃 or 毛玻璃
	// on its own since 1.3.11, where one switch (界面玻璃) took all three.
	MenuPlain     bool `json:"menuPlain,omitempty"`
	DialogPlain   bool `json:"dialogPlain,omitempty"`
	AnalysisPlain bool `json:"analysisPlain,omitempty"`
	// BarDocked lays the player bar along the foot of the window, square,
	// rather than floating as a round capsule (by default), whatever its
	// material: glass, or plain where there is none (#69).
	BarDocked bool `json:"barDocked,omitempty"`
	// IgnoreSystemTransparency keeps the app's own glass while Windows's
	// transparency effects are off: the app draws it itself, and some turn
	// those off for the taskbar's look, not to keep apps opaque (#69).
	IgnoreSystemTransparency bool `json:"ignoreSystemTransparency,omitempty"`
	// PageImage is the main window's own background picture, a copy kept
	// in the app's data (page_image.go), "" for none; PageImageShow how
	// much of it shows through the window's color, 0 for the default, and
	// PageImageBlur softens it (#222).
	PageImage     string  `json:"pageImage,omitempty"`
	PageImageShow float64 `json:"pageImageShow,omitempty"`
	PageImageBlur bool    `json:"pageImageBlur,omitempty"`
	// PageImageLabel is the chosen picture's own file name, for the
	// settings to show.
	PageImageLabel string `json:"pageImageLabel,omitempty"`
	// PageImages are the pictures kept for the background, the gallery of
	// 自定义背景 (page_gallery.go), PageImage one of them.
	PageImages []pageImageItem `json:"pageImages,omitempty"`
	// GlassPreviewBg is the picture the glass preview lies over, by its
	// label in glassBackdrops: "" for the first.
	GlassPreviewBg string `json:"glassPreviewBg,omitempty"`
	// Motion is how much the app moves: full, lite or off.
	Motion string `json:"motion,omitempty"`
	// IgnoreSystemMotion keeps the app moving while the desktop asks for
	// less motion (Windows's animation effects off), as Motion says: some
	// turn those off for the desktop's speed, not to keep apps still (PR #28).
	IgnoreSystemMotion bool `json:"ignoreSystemMotion,omitempty"`
	// AccentCover takes the accent from the cover playing: else the app's red.
	AccentCover bool `json:"accentCover"`
	// Accent is the color the listener gave the app, #RRGGBB, or empty for
	// the app's red: the light and the dark take their own shade of it, and
	// the window and the sidebar a breath of it.
	Accent string `json:"accent,omitempty"`
	// UpdateChecks checks for new versions soon after launch and then once
	// a day; UpdateInstall installs them without asking. UpdateChecked is
	// when the app last asked for one, in Unix seconds.
	UpdateChecks  bool  `json:"updateChecks"`
	UpdateInstall bool  `json:"updateInstall"`
	UpdateChecked int64 `json:"updateChecked,omitempty"`
	// UpdateSource is where updates download from: empty for GitHub and
	// then its mirrors, "github" for GitHub alone, or the prefix of one of
	// updateMirrors for that mirror alone.
	UpdateSource string `json:"updateSource,omitempty"`
	// UpdateChannel is where updates come from, empty for the releases or
	// channelPreview; ChannelAsked is set once the listener was asked.
	UpdateChannel string `json:"updateChannel,omitempty"`
	ChannelAsked  bool   `json:"channelAsked,omitempty"`
	// LastVersion is the version that last ran, which tells the first
	// launch after an update; UpdateNotes are the notes of the update the
	// app installed, said at that launch. CoverNoticed is set once the
	// listener was told the cover backgrounds are on.
	LastVersion  string       `json:"lastVersion,omitempty"`
	UpdateNotes  *updateNotes `json:"updateNotes,omitempty"`
	CoverNoticed bool         `json:"coverNoticed,omitempty"`
	// TryNoticed is set once the listener was told, at the first launch
	// after an update, of the liquid glass to try and the analysis pane.
	TryNoticed bool `json:"tryNoticed,omitempty"`
	// AlbumSort is how the albums the listener saved are listed: by time,
	// name or artist; empty for the time.
	AlbumSort string `json:"albumSort,omitempty"`
	// BarSpin turns the cover in the bar as a record while music plays. Off
	// is kept too.
	BarSpin bool `json:"barSpin"`
	// GlobalKeys has the shortcuts work from any app.
	GlobalKeys bool `json:"globalKeys"`
	// Shortcuts are the listener's own global shortcuts, by action id; an
	// action absent here uses its defaults.
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
	// LyricScale is the size of lyrics, of their size as designed: 0 for 1.
	LyricScale float64 `json:"lyricScale,omitempty"`
	// LyricPerspective displays scrolling lyrics on an arc in Now Playing.
	LyricPerspective bool `json:"lyricPerspective,omitempty"`
	// LyricBlur blurs the lines of Now Playing's lyrics other than the one
	// sung, the more the farther, as the perspective lyrics always did.
	LyricBlur bool `json:"lyricBlur"`
	// NpCalm fades Now Playing's controls while it is left alone.
	NpCalm bool `json:"npCalm"`
	// LyricBlurLevel is how strongly those lines blur, 0 to 1; 0.5 is as
	// the perspective lyrics always blurred. Zero is meaningful.
	LyricBlurLevel float64 `json:"lyricBlurLevel"`
	// MoreWords looks for word-timed lyrics elsewhere (the AMLL TTML
	// database, Kugou) for songs NetEase times only by line.
	MoreWords bool `json:"moreWords"`
	// Zero is meaningful for both sliders, so keep it when saving.
	LyricTilt   float64 `json:"lyricTilt"`
	LyricBounce float64 `json:"lyricBounce"`
	// LyricShift is how many milliseconds a song's lyrics run early, by its
	// ID, where they don't keep time with it.
	LyricShift map[int64]int `json:"lyricShift,omitempty"`
	// DeskLyrics shows the lyrics in a window of their own, over the others,
	// at DeskX and DeskY, or at the foot of the screen, DeskScale of their
	// size as designed. DeskLock lets the pointer through them.
	DeskLyrics bool    `json:"deskLyrics"`
	DeskLock   bool    `json:"deskLock"`
	DeskStyle  string  `json:"deskStyle,omitempty"`
	DeskScale  float64 `json:"deskScale,omitempty"`
	DeskX      int     `json:"deskX,omitempty"`
	DeskY      int     `json:"deskY,omitempty"`
	// DeskWords lights the line sung word by word, as it is sung; off, the
	// whole line is lit at once.
	DeskWords bool `json:"deskWords"`
	// DeskOverFullscreen keeps the desktop lyrics showing while a game or
	// a video is full screen in front; off, they hide until it leaves, for
	// a window over a full-screen game costs it frames.
	DeskOverFullscreen bool `json:"deskOverFullscreen,omitempty"`
	// DeskVertical stands the desktop lyrics up, character under character,
	// the line sung on the right and the one under it to its left.
	DeskVertical bool `json:"deskVertical,omitempty"`
	// DeskHideStopped hides the desktop lyrics while nothing plays, paused
	// or stopped, and shows them again as it plays.
	DeskHideStopped bool `json:"deskHideStopped,omitempty"`
	// DeskTrans shows a line's translation under it on the desktop, and
	// DeskRoman how it reads in Latin letters (音译), both at once if both
	// are on.
	// DeskNext shows the line that follows when neither is shown.
	DeskTrans bool `json:"deskTrans"`
	DeskRoman bool `json:"deskRoman,omitempty"`
	DeskNext  bool `json:"deskNext"`
	// DeskColor is the color the desktop lyrics light in: "" for the
	// cover's, "accent" for the app's, else one of deskColors.
	DeskColor string `json:"deskColor,omitempty"`
	// ChorusMarks shows the choruses on the progress bars (#94): off
	// unless turned on, also for those updating.
	ChorusMarks bool `json:"chorusMarks,omitempty"`
	// DeskFont is the desktop lyrics' own font, "" for the lyrics'.
	DeskFont string `json:"deskFont,omitempty"`
	// DeskDown keeps the desktop lyrics down on the desktop, under the
	// other windows, as the mini window's 固定在桌面 does (#233).
	DeskDown bool `json:"deskDown,omitempty"`
	// DeskNoUnlock shows no unlock button over locked lyrics, for a pointer
	// passing over them in a game not to unlock them (#255): the tray's
	// menu, the shortcut or the settings unlock them.
	DeskNoUnlock bool `json:"deskNoUnlock,omitempty"`
	// DeskAlign is where lying lyrics' lines line up: "" in the middle,
	// "left" or "right", for lyrics by a screen's edge to grow away from it
	// (#173).
	DeskAlign string `json:"deskAlign,omitempty"`
	// DeskOpacity is how opaque the lyrics are, their tools not: 0 for
	// whole, else from deskOpacityMin to 1 (#173).
	DeskOpacity float64 `json:"deskOpacity,omitempty"`
	// DeskStill changes the line at once, rather than the new one rising in
	// as the one before goes (#173).
	DeskStill bool `json:"deskStill,omitempty"`
	// NpWholeLines lights the line sung in Now Playing whole, at once,
	// rather than word by word as it is sung.
	NpWholeLines bool `json:"npWholeLines,omitempty"`
	// HideCredits leaves the lines naming who made a song, as 作词 and
	// 作曲, out of the lyrics shown.
	HideCredits bool `json:"hideCredits,omitempty"`
	// UIZoom is how much larger than as designed the window shows
	// everything: 0 for 1.
	UIZoom float64 `json:"uiZoom,omitempty"`
	// TaskbarProgress shows how far the song has played on the window's
	// taskbar button.
	TaskbarProgress bool `json:"taskbarProgress,omitempty"`
	// MediaCover is how large a cover the system's media controls get:
	// 0 or 600 standard, 1080, or -1 the cover as NetEase keeps it.
	MediaCover int `json:"mediaCover,omitempty"`
	// MiniX and MiniY are where the mini window was left.
	MiniX int `json:"miniX,omitempty"`
	MiniY int `json:"miniY,omitempty"`
	// MiniW and MiniH are how large the mini window was left, 0 for as it
	// was at first.
	MiniW int `json:"miniW,omitempty"`
	MiniH int `json:"miniH,omitempty"`
	// MiniDesk keeps the mini window down on the desktop, under the other
	// windows, rather than over them.
	MiniDesk bool `json:"miniDesk,omitempty"`
	// MiniLocked holds the mini window where it is, at its size: no drag
	// moves it, no edge resizes it (#196).
	MiniLocked bool `json:"miniLocked,omitempty"`
	// MiniStill keeps the mini window's record from turning (#204).
	MiniStill bool `json:"miniStill,omitempty"`
	// Smoke makes the progress bars comets trailing smoke as music plays,
	// for a few percent of a core: the listener turns it on.
	Smoke bool `json:"smoke"`
	// LyricsStage shows lyrics on the stage, Folia's style, in Now
	// Playing, rather than scrolling.
	LyricsStage bool `json:"lyricsStage"`
	// StageStyle is how the stage sets its lyrics (stageStyles): empty for
	// Folia's classic, or the id of another of its visualizers.
	StageStyle string `json:"stageStyle,omitempty"`
	// StageSparks throws sparks off each word on the stage as it is sung,
	// whatever its style.
	StageSparks bool `json:"stageSparks,omitempty"`
	StageHiRes  bool `json:"stageHiRes,omitempty"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// Normalize evens out the loudness of tracks, by what NetEase
	// measured of each.
	Normalize bool `json:"normalize"`
	// Crossfade fades each song out as it ends into the next fading in,
	// over CrossfadeSec seconds (0 for 3).
	Crossfade    bool `json:"crossfade,omitempty"`
	CrossfadeSec int  `json:"crossfadeSec,omitempty"`
	// ClickAdds plays a song clicked in a list after the one playing, the
	// queue left as it was, instead of the list becoming the queue. Search
	// always adds, whatever this says.
	ClickAdds bool `json:"clickAdds,omitempty"`
	// HotComments shows a song's hot comments in its quiet parts, in
	// place of the lyrics (quietComment): the listener turns it on.
	HotComments bool `json:"hotComments"`
	// HotAll shows the hot comments all through the song, in place of
	// the lyrics, as NetEase’s 心动乐评 does, not only in its quiet parts.
	HotAll bool `json:"hotAll,omitempty"`
	// Fog fills Now Playing's backdrop with fog of the cover's color,
	// rising and swelling with the bass: an experiment the listener turns
	// on.
	Fog bool `json:"fog"`
	// FogStyle is the scene of that backdrop (backdropScenes): the fog
	// itself when empty, "bokeh", "aurora" or "stars".
	FogStyle string `json:"fogStyle,omitempty"`
	// SceneCover are the scenes of the backdrop, by id, that paint in the
	// cover's color in place of their own (sceneTints): a pool's
	// blue-green, an aurora's green. Each is set by itself.
	SceneCover map[string]bool `json:"sceneCover,omitempty"`
	// AppIcon is where the app's icon shows on macOS (appIcons); elsewhere
	// it is always in the notification area.
	AppIcon string `json:"appIcon"`
	// Captions writes down episodes as they play, for their captions,
	// once the listener has downloaded the model.
	Captions bool `json:"captions"`
	// CacheMB is how many megabytes the songs kept on disk may take; 0
	// keeps none.
	CacheMB int `json:"cacheMB"`
	// DownloadFolder is where the songs they download are kept; empty for
	// the Cloudy Downloads folder among their music.
	DownloadFolder string `json:"downloadFolder,omitempty"`
	// CacheFolder is the folder the songs played are kept in, in a folder of
	// their own; empty for the app's cache directory.
	CacheFolder string `json:"cacheFolder,omitempty"`
	// OtherCacheMB is how many megabytes the pictures kept on disk may
	// take, the covers and avatars (art_disk.go), apart from the songs'.
	OtherCacheMB int `json:"otherCacheMB"`
	// SideOrder is the order of the sidebar's entries and groups, by
	// sideItem id; SideHidden those it does not show, and SideFolded the
	// groups that start folded (side_custom.go).
	SideOrder  []string `json:"sideOrder,omitempty"`
	SideHidden []string `json:"sideHidden,omitempty"`
	SideFolded []string `json:"sideFolded,omitempty"`
	// HomeOrder is the order of the home page's sections, by homeSection
	// id; HomeHidden those it does not show (#228).
	HomeOrder  []string `json:"homeOrder,omitempty"`
	HomeHidden []string `json:"homeHidden,omitempty"`
	// LocalFolders are the folders of the listener's own music, which the
	// 本地音乐 page lists and watches.
	LocalFolders []string `json:"localFolders,omitempty"`
	// SearchHistory keeps submitted keywords, most recent first.
	SearchHistory []string `json:"searchHistory,omitempty"`
	// RecognizeMic has songs recognized (听歌识曲) from the microphone rather
	// than from what the computer plays.
	RecognizeMic bool `json:"recognizeMic,omitempty"`
	// LyricTrans shows the translation under each line of lyrics. Off is
	// kept too.
	LyricTrans bool `json:"lyricTrans"`
	// LyricRoman shows over each line how it reads in Latin letters (音译),
	// as the desktop lyrics do (DeskRoman), for the lyrics that have it.
	LyricRoman bool `json:"lyricRoman,omitempty"`
	// DownloadQuality is the level songs download at; empty for Quality.
	DownloadQuality string `json:"downloadQuality,omitempty"`
	// DownloadDirs and DownloadName lay downloads out in DownloadFolder:
	// the folders a song goes in, and its file's name, templates of
	// download.Layout (#83). Empty, in the folder itself, as
	// "{artist} - {title}".
	DownloadDirs string `json:"downloadDirs,omitempty"`
	DownloadName string `json:"downloadName,omitempty"`
	// PreferLocal plays a NetEase song from a file of the local music
	// folders or the download folder of the same title and artist, as long
	// within 2 s, rather than from the network (#84). Off by default: a
	// file of the same name may be another take.
	PreferLocal bool `json:"preferLocal,omitempty"`
	// StartHidden opens the app to the tray, its window hidden, when it
	// starts as the listener logs in.
	StartHidden bool `json:"startHidden,omitempty"`
	// CloseQuits quits the app as its window is closed, rather than hiding
	// it to the tray with the music playing on.
	CloseQuits bool `json:"closeQuits,omitempty"`
	// PodcastSpeed is how fast episodes play, their pitch kept: 0 for 1.
	PodcastSpeed float64 `json:"podcastSpeed,omitempty"`
	// OutputDevice is the endpoint ID of the output music plays through;
	// empty for the system's default, which it follows.
	OutputDevice string `json:"outputDevice,omitempty"`
	// Exclusive has music play through the output alone, at each track's
	// rate (WASAPI's exclusive mode), on Windows.
	Exclusive bool `json:"exclusive,omitempty"`
	// SidebarWidth is how wide the listener dragged the sidebar, 0 for its
	// own width; SidebarSize how large its rows are: "", large or huge.
	SidebarWidth int    `json:"sidebarWidth,omitempty"`
	SidebarSize  string `json:"sidebarSize,omitempty"`
	// SidebarAll lists every playlist and album in the sidebar, rather than
	// the first few with a way to the listener's page for the rest.
	SidebarAll bool `json:"sidebarAll,omitempty"`
	// SidebarPlaylistOrder keeps the order of created playlists by account.
	SidebarPlaylistOrder map[int64][]int64 `json:"sidebarPlaylistOrder,omitempty"`
	// SidebarRecent lists the listener's own playlists in the sidebar by
	// when they were last played on this computer, the latest first, 我喜欢的
	// 音乐 still at the top, rather than in SidebarPlaylistOrder (#195).
	SidebarRecent bool `json:"sidebarRecent,omitempty"`
	// PlaylistSort is how the listener's page lists playlists: empty for
	// NetEase's own order, name or songs.
	PlaylistSort string `json:"playlistSort,omitempty"`
	// Scrobble tells NetEase of the songs played, for them to count in the
	// listener's listening: off unless they turn it on, as NetEase does not
	// document it.
	Scrobble bool `json:"scrobble,omitempty"`
	// Effects shape the sound, from the preset EffectsPreset names, or
	// "custom" once a band moved.
	Effects       player.Effects `json:"effects"`
	EffectsPreset string         `json:"effectsPreset,omitempty"`
	// PowerSaver has the effects that cost power turned off, SaverBefore
	// keeping how they were, to put back as it is turned off again.
	PowerSaver  bool          `json:"powerSaver,omitempty"`
	SaverBefore *savedEffects `json:"saverBefore,omitempty"`

	path string // where they were loaded from, and are saved to
	// loaded is whether they came from a file: the app ran here before.
	loaded bool
	// opaque is the desktop asking for opaque surfaces (Windows's
	// transparency effects off): the glass the app draws itself, the player
	// bar's, the panes' and the lenses', is solid then. It is not saved:
	// view sets it from the desktop's preferences.
	opaque bool
}

func defaultSettings() settings {
	return settings{UpdateChecks: false, BarSpin: true, GlobalKeys: false, NotchActivity: true, Quality: "exhigh", Appearance: "system", LiquidGlass: true, SidebarGlass: true, MainGlass: true, NpLight: true, GlowLevel: 0.5, GlassClear: 0.6, GlassBend: 0.3, GlassPanels: true, Volume: 0.8, Normalize: true, AppIcon: "dock-and-menubar", CacheMB: 64, OtherCacheMB: 16, Captions: false, LyricTrans: true, LyricBlur: true, NpCalm: true, LyricBlurLevel: 0.5, MoreWords: true, LyricTilt: 0.5, LyricBounce: 0.5, DeskWords: true, DeskTrans: true, DeskNext: true}
}

func (s settings) playerGlass() bool {
	return !s.PowerSaver && !s.opaque && (s.GlobalGlass || s.LiquidGlass)
}

// panelGlass reports whether any place of the panes is glass.
func (s settings) panelGlass() bool {
	return !s.PowerSaver && !s.opaque && (s.GlobalGlass || s.GlassPanels)
}

// glassIn reports whether a place of the panes (menus, dialogs, the
// analysis cards) is glass: the panes' glass, unless that place is plain.
func (s settings) glassIn(scene glassScene) bool {
	if !s.panelGlass() {
		return false
	}
	if s.GlobalGlass {
		return true
	}
	switch scene {
	case sceneDialog:
		return !s.DialogPlain
	case sceneAnalysis:
		return !s.AnalysisPlain
	}
	return !s.MenuPlain
}

// barFloats reports whether the player bar floats as a capsule: by default,
// glass or not (#69), unless docked.
func (s settings) barFloats() bool { return !s.BarDocked }

// plainOf reports where a place of the panes is kept plain.
func (s *settings) plainOf(scene glassScene) *bool {
	switch scene {
	case sceneDialog:
		return &s.DialogPlain
	case sceneAnalysis:
		return &s.AnalysisPlain
	}
	return &s.MenuPlain
}

// tidyPanes keeps the panes' glass in one form: all three places plain is
// the panes' glass off, as presets and the power saver read it.
func (s *settings) tidyPanes() {
	if s.MenuPlain && s.DialogPlain && s.AnalysisPlain {
		s.GlassPanels = false
		s.MenuPlain, s.DialogPlain, s.AnalysisPlain = false, false, false
	}
}
func (s settings) sidebarGlass() bool { return !s.PowerSaver && (s.GlobalGlass || s.SidebarGlass) }
func (s settings) mainGlass() bool    { return !s.PowerSaver && (s.GlobalGlass || s.MainGlass) }

// glassScene is a place glazed one way or the other: liquid or frosted.
type glassScene uint8

const (
	sceneMenu     glassScene = iota // menus, popovers, toasts, the tray's menu, floating bars
	sceneDialog                     // dialogs and the settings
	sceneBar                        // the player bar and the batch bar over it
	sceneAnalysis                   // the analysis pane's cards
)

// frosted reports whether the scene is glazed in frosted glass rather than
// liquid.
func (s settings) frosted(scene glassScene) bool {
	switch scene {
	case sceneBar:
		return s.BarFrost
	case sceneAnalysis:
		return s.AnalysisFrost
	case sceneDialog:
		return !liquidChosen(s.DialogLiquid, s.GlobalGlass)
	}
	return !liquidChosen(s.MenuLiquid, s.GlobalGlass)
}

// liquidChosen is whether a place the listener chose for, or did not, is in
// liquid glass: what they chose, else liquid under the global glass only.
// The global glass made it liquid whatever they chose before (#55).
func liquidChosen(chosen *bool, global bool) bool {
	if chosen != nil {
		return *chosen
	}
	return global
}

// glassClear is how clear the glass is in dark mode or light: each keeps
// its own, dark mode the light one's until it was set there.
func (s settings) glassClear(dark bool) float32 {
	if dark && s.GlassClearDark != nil {
		return float32(*s.GlassClearDark)
	}
	return float32(s.GlassClear)
}

// mainWindowMaterial keeps the sidebar's material (Mica on Windows 11)
// under the cover-colored background: the clear one (Acrylic) shows the
// desktop through, costs more, and darkens the light appearance over a
// dark desktop. Only global glass, which asks first, takes the clear one.
func (s settings) mainWindowMaterial() mygo.Vibrancy {
	if s.PowerSaver {
		return mygo.VibrancyNone
	}
	if s.GlobalGlass {
		return mygo.VibrancyGlassClear
	}
	return mygo.VibrancySidebar
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// oldName is what the app was called before it took its bundle's name, and
// kept its data under.
const oldName = "网易云音乐"

// lastName is what the app was called before Cloudy. The identifier stayed
// as it was then, so the login, kept under it, goes on by itself.
const lastName = "Cloud-nya"

// moveOldData moves the user data and the song cache kept under an old name
// to the directories of the app's name, unless those hold something already:
// the login, settings and where playback was left go on. It must run before
// anything reads them.
func moveOldData() {
	for _, name := range []mygo.PathName{mygo.PathUserData, mygo.PathCache} {
		if dir, err := mygo.App.Path(name); err == nil {
			moveFromOldNames(dir)
		}
	}
}

// moveFromOldNames moves to dir what is kept beside it under the latest of
// the app's old names that has any: once one has moved, dir holds something
// and the older ones stay where they are.
func moveFromOldNames(dir string) {
	for _, old := range []string{lastName, oldName} {
		moveDir(filepath.Join(filepath.Dir(dir), old), dir)
	}
}

// formerName is what this fork's app was called before it had a name of its
// own, and kept its data under.
const formerName = "MyGo 云音乐"

// copyFormerData starts a new installation from the settings and the place
// in the queue of the app before the fork, which stays as it was, for it can
// still be opened. The login is the system's, under the app's identity: it
// asks for the QR code again.
func copyFormerData() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		return
	}
	for _, name := range []string{"settings.json", "session.json"} {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(dir), formerName, name)); err == nil {
			os.WriteFile(filepath.Join(dir, name), b, 0o600)
		}
	}
}

// moveDir moves the directory old to dir when dir is empty, as Path made
// it, and old exists.
func moveDir(old, dir string) {
	if old == dir {
		return
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		return
	}
	if _, err := os.Stat(old); err != nil {
		return
	}
	if os.Remove(dir) == nil {
		if err := os.Rename(old, dir); err != nil {
			os.MkdirAll(dir, 0o700)
		}
	}
}

// loadSettings reads the settings, or returns the defaults.
func loadSettings() settings {
	s := defaultSettings()
	if path, err := settingsPath(); err == nil {
		s = loadSettingsFrom(path)
	}
	return s
}

// loadSettingsFrom reads the settings at path, or returns the defaults. A
// file that does not parse is moved aside to settings.json.bad first, so
// the next save, of the defaults, does not lose what it held for good.
func loadSettingsFrom(path string) settings {
	s := defaultSettings()
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &s); err != nil {
			log.Println("settings:", err)
			os.Rename(path, path+".bad")
			s = defaultSettings()
		} else {
			s.loaded = true
		}
	}
	s.path = path
	return s
}

// save keeps the settings where they were loaded from; defaults that were
// never loaded, as in tests, are not saved.
func (s settings) save() error {
	path := s.path
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, b, 0o600); err != nil {
		log.Println("settings:", err)
		return err
	}
	return nil
}

// applyAppearance makes the windows light, dark, or follow the system.
func (s settings) applyAppearance() {
	switch s.Appearance {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// qualityLevel is the stream level NetEase names a quality by.
var qualityLevels = []struct{ level, label string }{
	{"standard", "标准（128k）"},
	{"higher", "较高（192k）"},
	{"exhigh", "极高（320k）"},
	{"lossless", "无损（FLAC）"},
	{"hires", "Hi-Res"},
	{"jymaster", "超清母带"},
}

// cacheLimits are the sizes the song cache may take, in megabytes.
var cacheLimits = []struct {
	mb    int
	label string
}{
	{0, "关闭"},
	{1024, "1 GB"},
	{2048, "2 GB"},
	{5120, "5 GB"},
	{10240, "10 GB"},
}
