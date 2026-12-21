package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	query   string // what they are for
	items   []suggestion
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
}

// suggestion is a page a query may be after: a song's search, or an
// artist's, album's or playlist's page.
type suggestion struct {
	key          string // its option in the popup
	name, detail string
	kind         string
	route        route
}

// suggest asks for suggestions for q, once typing pauses.
func (a *app) suggest(q string) {
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query, s.loading = q, true
	s.timer = time.AfterFunc(suggestDelay, func() {
		res, err := searchSuggest(q)
		a.post(func() {
			// Typed on, or searched since.
			if q != s.query {
				return
			}
			s.timer, s.loading, s.failed = nil, false, err != nil
			s.items = suggestionList(res)
		})
	})
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{}
}

// suggestionList is the first ten suggestions, the kinds in the order
// NetEase ranks them.
func suggestionList(res netease.Suggestions) []suggestion {
	byKind := map[string][]suggestion{}
	for _, t := range res.Songs {
		byKind["songs"] = append(byKind["songs"], suggestion{fmt.Sprint("song:", t.ID), t.Name, t.ArtistNames(), "单曲",
			route{page: pageSearch, query: t.Name, kind: netease.SearchSongs}})
	}
	for _, ar := range res.Artists {
		byKind["artists"] = append(byKind["artists"], suggestion{fmt.Sprint("artist:", ar.ID), ar.Name, "", "歌手",
			route{page: pageArtist, id: ar.ID}})
	}
	for _, al := range res.Albums {
		byKind["albums"] = append(byKind["albums"], suggestion{fmt.Sprint("album:", al.ID), al.Name, al.ArtistNames(), "专辑",
			route{page: pageAlbum, id: al.ID}})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestion{fmt.Sprint("playlist:", pl.ID), pl.Name, pl.Creator.Nickname, "歌单",
			route{page: pagePlaylist, id: pl.ID}})
	}
	var out []suggestion
	for _, kind := range append(res.Order, "songs", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind) // listed once, if also in the order
	}
	return out[:min(len(out), 10)]
}

// searchButton is the magnifier of the search field, which searches as Enter
// does. Tab passes it by, for Enter is there in the field already; and with
// nothing to search for it is the plain icon of the field.
func searchButton(c *ui.Context, color ui.Color, on bool) ui.Element {
	b := ui.Row(c).Size(24, 28).Shrink(0).Margin(0, -5, 0, 0).Center().Radius(999).
		Role(ui.RoleButton).Label("提交搜索").TextColor(color).KeepFocus()
	bg, pose := ui.Transparent, ui.Pose{}
	if on && b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	if on && b.Pressed() {
		pose.Scale = 0.88
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconSearch).Size(14, 14) })
	return b
}

// searchField is the search field atop the sidebar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before.
func (a *app) searchField(c *ui.Context) {
	p := a.pal
	field := ui.Row(c).Height(34).Padding(0, 12, 0, 7).Gap(7).Radius(17).AlignItems(ui.Center).Margin(0, 0, 14, 0)
	if c.Focused(a.searchBox) {
		field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
	} else {
		field.Background(p.hover).Border(1, p.hairline)
	}
	field.Children(func() {
		submit := searchButton(c.Key("submit"), p.muted, strings.TrimSpace(a.query) != "")
		cb := ui.ComboboxBase(c.Key("search"), &a.query)
		in := cb.Input.Bind(&a.searchBox).Grow(1).MinWidth(0).
			Placeholder("搜索歌曲、歌手、播客").FontSize(13).Label("搜索")
		q := strings.TrimSpace(a.query)
		a.songRecognitionButton(c, field)
		s := &a.suggestions
		if in.Focused() && cb.Open() && q != "" {
			a.suggest(q)
		}
		// Empty, it lists the searches before, if any.
		if q == "" && len(a.settings.SearchHistory) == 0 {
			cb.SetOpen(false)
		}
		// It grows down out of the field's foot, as Spotlight's, from a
		// sliver under it as wide as it: over the field, it hid what is
		// typed. It goes back into it as rows built where it was, as it
		// last showed (growGhost): the combobox builds it no more.
		open := cb.Open()
		grown := a.growK(c, "suggest", open, growOpen)
		from := field.Bounds()
		from.Y, from.H = from.Y+from.H+8, 10
		w, _ := c.Size()
		popupWidth := min(float32(360), w-from.X-8)
		cb.Popup(func(panel ui.Element) {
			panel.AttachTo(field, ui.AnchorBottomStart, ui.AnchorTopStart).Width(popupWidth).Margin(8, 0, 0, 0)
			shown := suggestShown{q: q}
			if q == "" {
				panel.Label("搜索历史")
				shown.history = a.settings.SearchHistory
			} else {
				panel.Label("搜索建议")
				if s.query == q {
					shown.items = s.items
				}
			}
			a.suggestShown = shown
			a.growInside(c, panel, "suggest", grown, true, from, 8, 20, popupWidth, 0, a.suggestList(c, shown, func(key, label string) ui.Element {
				row := cb.Item(key).Label(label)
				if row.Highlighted() {
					row.Background(p.hover)
				}
				return row
			}, func() {
				iconButton(c.Key("clear"), iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(a.clearSearchHistory)
			}))
		})
		if !open {
			a.growGhost(c, "suggest", grown, from, 8, 20, popupWidth, 0, a.suggestList(c, a.suggestShown, func(key, _ string) ui.Element {
				return ui.Row(c.Key(key))
			}, func() {
				ui.Box(c).Size(30, 30)
			}))
		}
		// Enter on an option closes the combobox before Chosen reports it.
		// Keep the suggestions until the choice has been resolved.
		if key, ok := cb.Chosen(); ok {
			a.choose(key, q)
		} else if q != "" && (in.Submitted() || submit.Clicked()) {
			cb.SetOpen(false)
			a.search(q)
		}
		if s.query != "" && (!in.Focused() || !cb.Open() || q == "") {
			a.dismissSuggestions()
		}
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestions.items {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
		a.rememberSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}

// suggestShown is what the search field's popup showed: the searches
// before, with no query, or the suggestions for q.
type suggestShown struct {
	q       string
	history []string
	items   []suggestion
}

// suggestList fills the search field's popup with what shown holds, each
// option a row option makes, which the popup's items are, and clear the
// button clearing the searches before.
func (a *app) suggestList(c *ui.Context, shown suggestShown, option func(key, label string) ui.Element, clear func()) func(body ui.Element) {
	p := a.pal
	return func(body ui.Element) {
		body.Padding(6)
		body.Children(func() {
			row := func(key, label string) ui.Element {
				return option(key, label).MinHeight(36).Padding(6, 10).Gap(10).Radius(14).AlignItems(ui.Center)
			}
			if shown.q == "" {
				ui.Row(c).Padding(2, 4, 2, 10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "搜索历史").FontSize(12).TextColor(p.muted).Grow(1)
					clear()
				})
				for _, h := range shown.history {
					row("history:"+h, h).Children(func() {
						ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
						ui.Text(c, h).FontSize(13).SingleLine().Shrink(1).MinWidth(0)
					})
				}
				return
			}
			// The query first, which Enter searches as typed.
			q := shown.q
			row("query", "搜索“"+q+"”").Children(func() {
				ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
				ui.Text(c, "搜索“"+q+"”").FontSize(13).FontWeight(500).SingleLine().Shrink(1).MinWidth(0)
			})
			for _, sg := range shown.items {
				row(sg.key, sg.kind+"："+sg.name).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, sg.name).FontSize(13).SingleLine()
						if sg.detail != "" {
							ui.Text(c, sg.detail).FontSize(11.5).TextColor(p.muted).SingleLine()
						}
					})
					ui.Text(c, sg.kind).FontSize(11.5).TextColor(p.faint)
				})
			}
		})
	}
}
