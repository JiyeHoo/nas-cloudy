package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type settingsCategory int

const (
	settingsAccount settingsCategory = iota
	settingsPlayback
	settingsNowPlaying
	settingsLyrics
	settingsAppearance
	settingsHome
	settingsStorage
	settingsSystem
	settingsAbout
	settingsCategoryCount
)

// settingsCategories are the settings' destinations, in the order the
// sidebar lists them, the account first, as a card of its own: gap sets
// one apart from those above it.
var settingsCategories = [...]struct {
	label string
	gap   bool
	icon  *ui.SVG
}{
	{"账号", false, iconUser},
	{"播放", false, iconHeadset},
	{"播放页", false, iconSparkles},
	{"歌词", false, iconLyrics},
	{"外观", true, iconSun},
	{"首页与侧栏", false, iconHome},
	{"下载与硬盘", true, iconDownload},
	{"快捷键与窗口", false, iconKeyboard},
	{"关于", true, iconInfo},
}

var (
	iconSparkles = strokeIcon(`<path d="M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>`)
	iconKeyboard = strokeIcon(`<rect x="2.5" y="6" width="19" height="12" rx="2.5"/><path d="M6.5 10h.01M10 10h.01M14 10h.01M17.5 10h.01M8 14h8"/>`)
	iconExternal = strokeIcon(`<path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>`)
	iconWarn     = strokeIcon(`<path d="M12 4 2.5 20h19z"/><path d="M12 10v4.5M12 17.5h.01"/>`)
)

// warnColor is the color of a word of caution under a setting.
var warnColor = ui.Hex("#e0a84e")

// dangerColor is the color of a button that deletes what it names.
var dangerColor = ui.Hex("#e5484d")

// openSettings shows the settings over the main window, where its glass has
// the app to show through: a window of its own would have nothing under it.
func (a *app) openSettings() {
	a.closePrivateMessages()
	a.measureCache()
	a.measureOtherCache()
	a.nasSettings("GET", nil)
	a.settingsView.query = ""
	a.settingsView.open = true
	a.showMain()
	a.redraw()
}

// openSettingsAt shows the settings at a category.
func (a *app) openSettingsAt(category settingsCategory) {
	a.settingsView.tab = category
	a.openSettings()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	// Every window, the floating ones too, from their next frame.
	ui.SetIgnoreReduceMotion(a.settings.IgnoreSystemMotion)
	if a.win != nil {
		// The theme source reaches the app's loop, which a view built in a
		// test has none of.
		a.settings.applyAppearance()
		if material := a.settings.mainWindowMaterial(); material != a.windowMaterial {
			a.windowMaterial = material
			a.win.SetVibrancy(material)
		}
	}
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

// settingsPanel is the settings, a pane over the window while they are open.
func (a *app) settingsPanel(c *ui.Context) {
	w, h := c.Size()
	ink := a.inkOn(false)
	a.settingsView.drawn = a.dialogProgress(c, "settings", 0.3, &a.settingsView.open, func(panel ui.Element, _ float32, _ bool) {
		// It grows from the corner of who listens, whose row opens it.
		panel.Width(min(940, w-48)).Height(max(h-72, 320)).TextColor(ink.text).Label("设置")
		a.dialogPane(panel, 26, false)
		if compactBrowser(w) {
			panel.Width(w - 12).Height(h - 12)
		}
		panel.Children(func() {
			a.scalingBody(c, func() {
				if compactBrowser(w) {
					a.narrowSettingsHeader(c, ink)
					a.settingsBody(c)
					return
				}
				ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
					a.settingsSidebar(c)
					a.settingsBody(c)
				})
				ui.Box(c).Absolute().Top(16).Right(16).Children(func() {
					if iconButton(c.Key("close"), iconX, 14, ink.muted, "关闭").Background(ink.hover).Clicked() {
						a.settingsView.open = false
					}
				})
			})
		})
	})
}

func (a *app) globalGlassDialog(c *ui.Context) {
	sv := &a.settingsView
	if !sv.open {
		sv.confirmGlass = false
	}
	a.dialog(c, "confirm-global-glass", 0.25, &sv.confirmGlass, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(410).TextColor(ink.text).Label("全局液态玻璃确认")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "开启全局液态玻璃？", "", func() { sv.confirmGlass = false })
			ui.Row(c).PaddingX(28).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, iconWarn).Size(16, 16).Shrink(0).TextColor(warnColor)
				ui.Text(c, "实时折射会增加性能开销，部分背景下文字可能略难读。").
					FontSize(13).LineHeight(1.4).TextColor(ink.muted).Shrink(1).MinWidth(0)
			})
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					sv.confirmGlass = false
				}
				if primaryButton(c.Key("confirm"), "确认开启", nil, a.pal, false).Clicked() {
					sv.confirmGlass = false
					a.settings.GlobalGlass = true
					a.leavePowerSaver()
					a.changed()
				}
			})
		})
	})
}

// narrowSettingsHeader keeps section navigation, search and close above the page.
func (a *app) narrowSettingsHeader(c *ui.Context, ink paneInk) {
	sv := &a.settingsView
	ui.Row(c.Key("settings-header")).Height(54).Shrink(0).PaddingX(9).Gap(6).AlignItems(ui.Center).Children(func() {
		b := ui.ButtonBase(c.Key("categories")).Height(40).PaddingX(9).Gap(6).Radius(10).Background(ink.hover).AlignItems(ui.Center).Label("选择设置分类")
		b.Children(func() {
			ui.Icon(c, settingsCategories[sv.tab].icon).Size(16, 16)
			ui.Text(c, settingsCategories[sv.tab].label).FontSize(14).FontWeight(600).SingleLine()
			ui.Icon(c, iconDown).Size(12, 12)
		})
		if b.Clicked() {
			var actions []menuAction
			for i, cat := range settingsCategories {
				actions = append(actions, menuAction{label: cat.label, icon: cat.icon, do: func() { sv.tab = settingsCategory(i); sv.query = ""; a.support.page = false }})
			}
			a.menuBelow(b, false, [][]menuAction{actions}, nil)
		}
		ui.Row(c.Key("settings-search")).Grow(1).MinWidth(0).Height(38).PaddingX(8).Radius(8).Background(ink.hover).AlignItems(ui.Center).Children(func() {
			in := ui.TextInputBase(c.Key("settings-query"), &sv.query).Bind(&sv.searchBox).Grow(1).MinWidth(0).FontSize(13).Label("搜索设置").Placeholder("搜索设置")
			if in.Changed() {
				sv.searchScroll = ui.ScrollState{}
			}
			if sv.query != "" && iconButton(c.Key("clear-search"), iconX, 12, ink.muted, "清除搜索").Size(28, 32).Clicked() {
				sv.query = ""
			}
		})
		if iconButton(c.Key("close"), iconX, 17, ink.muted, "关闭设置").Size(40, 40).Clicked() {
			sv.open = false
		}
	})
}

// settingsSidebar keeps the destinations, and the search over all of them,
// visible while their contents scroll.
func (a *app) settingsSidebar(c *ui.Context) {
	ink := a.inkOn(false)
	searching := strings.TrimSpace(a.settingsView.query) != ""
	line := ink.line
	navWidth := float32(224)
	if width, _ := c.Size(); compactBrowser(width) {
		navWidth = 150
	}
	ui.Column(c.Key("settings-nav")).Width(navWidth).Shrink(0).Padding(22, 12, 16, 14).Gap(2).Label("设置分类").Draw(func(p *ui.Painter, r ui.Rect) {
		// A hairline between it and what it lists.
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
	}).Children(func() {
		field := ui.Row(c.Key("settings-search")).Height(34).PaddingX(10).Gap(8).Radius(8).AlignItems(ui.Center).
			Background(ink.hover).Margin(0, 0, 12, 0)
		field.Children(func() {
			ui.Icon(c, iconSearch).Size(15, 15).Shrink(0).TextColor(ink.muted)
			in := ui.TextInputBase(c.Key("settings-query"), &a.settingsView.query).Bind(&a.settingsView.searchBox).Grow(1).MinWidth(0).
				FontSize(13).Label("搜索设置").Placeholder("搜索")
			if in.Changed() {
				a.settingsView.searchScroll = ui.ScrollState{}
			}
			if a.settingsView.query != "" {
				if iconButton(c.Key("settings-clear"), iconX, 11, ink.muted, "清除搜索").Size(22, 22).Clicked() {
					a.settingsView.query = ""
				}
			}
		})
		ui.Scroll(c.Key("settings-nav-list")).Grow(1).MinHeight(0).Gap(2).Margin(0, -6, 0, -6).Padding(0, 6).Children(func() { a.settingsNavItems(c, ink, searching) })
	})
}

// settingsNavItems are the categories: who listens first, as a card,
// then the rest, each with its icon on a small square, the accent's
// where it is the one chosen.
func (a *app) settingsNavItems(c *ui.Context, ink paneInk, searching bool) {
	for i, category := range settingsCategories {
		if settingsCategory(i) == settingsSystem {
			continue
		}
		selected := a.settingsView.tab == settingsCategory(i) && !searching
		account := settingsCategory(i) == settingsAccount
		button := ui.ButtonBase(c.Key(category.label)).Gap(10).AlignItems(ui.Center).Justify(ui.Start).
			FocusRing(false).Label("设置分类：" + category.label).Selected(selected)
		if account {
			button.Padding(8, 10).Radius(14).Margin(0, 0, 12, 0)
		} else {
			button.Height(36).PaddingX(8).Radius(8)
			if category.gap {
				button.Margin(12, 0, 0, 0)
			}
		}
		bg, weight := ui.Transparent, 400
		if selected {
			bg, weight = ink.press, 600
		} else if button.Hovered() {
			bg = ink.hover.Alpha(0.6)
		}
		// At once, as the page it names changes at once.
		button.Background(bg).TextColor(ink.text)
		button.Children(func() {
			if account {
				name, sub := "未登录", "登录网易云账号"
				if a.profile != nil {
					name, sub = a.profile.Nickname, "网易云账号"
					a.avatar(c, a.profile.AvatarURL, 42, ink.press)
				} else {
					ui.Box(c).Size(42, 42).Radius(999).Center().Shrink(0).Background(ink.press).Children(func() {
						ui.Icon(c, iconUser).Size(20, 20).TextColor(ink.muted)
					})
				}
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, name).FontSize(15).FontWeight(600).SingleLine()
					ui.Text(c, sub).FontSize(12).TextColor(ink.muted).SingleLine()
				})
				return
			}
			// One color in the whole list: the accent, on the one chosen.
			tile, glyph := ink.hover, ink.muted
			if selected {
				tile, glyph = a.pal.accent, white
			}
			ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).Background(tile).Children(func() {
				ui.Icon(c, category.icon).Size(15, 15).TextColor(glyph)
			})
			ui.Text(c, category.label).FontSize(14).FontWeight(weight)
		})
		if button.Clicked() {
			a.settingsView.tab = settingsCategory(i)
			a.settingsView.query = ""
			a.support.page = false
		}
	}
}

// A settingsKit builds the rows of the settings: in groups, on cards, with
// hairlines between. While the listener searches, it builds only the rows
// whose words match, and the groups and categories that have one; to know
// which, a category is first run as a probe, which counts rows and builds
// nothing.
type settingsKit struct {
	a     *app
	c     *ui.Context
	ink   paneInk
	query string // what is searched, lowered; empty while not searching
	// searching is whether the listener searches, while a group whose
	// title matched shows all its rows, query emptied.
	searching bool
	probe     bool // counting the rows that match, building nothing
	// plain is the settings' own way with rows: a row is its name and
	// its control, on one line; what more there is to say of it is said
	// under its card (foot), or as the pointer rests on it, unless it
	// is a caution, or says how things stand (settingRow.keep).
	plain bool
	hits  int // rows that matched in a probe
	rows  int // rows on the card being built
}

// A settingRow is a row of a setting, as it says it.
type settingRow struct {
	label, desc string
	tip         string // said in full as the pointer is over the ⓘ
	warn        bool   // its desc is a word of caution
	badge       string // a word on a capsule beside its label, as 未开放
	sub         bool   // it belongs to the row above it
	keep        bool   // its desc says how things stand: shown whatever the kit
	opens       *rowOpens
}

// rowOpens is a row that opens what is under it, all of it a button, as
// a disclosure's row in System Settings: its chevron turns as it opens.
type rowOpens struct {
	key, name string // name is what it is called, as 管理台历内容
	open      bool
	toggle    func()
	hovered   bool     // whether the pointer is over it
	lit       ui.Color // its light under the pointer
	at        ui.Rect  // where it is in the window, for what it opens to grow out of
}

func (k *settingsKit) match(texts ...string) bool {
	if k.query == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), k.query) {
			return true
		}
	}
	return false
}

// count runs rows as a probe, saying how many match.
func (k *settingsKit) count(rows func()) int {
	probe, hits := k.probe, k.hits
	k.probe, k.hits = true, 0
	rows()
	n := k.hits
	k.probe, k.hits = probe, hits
	return n
}

// group is a titled card of rows. A search matching its title shows all of
// them.
func (k *settingsKit) group(title string, rows func()) {
	q := k.query
	defer func() { k.query = q }()
	if q != "" && k.match(title) {
		k.query = ""
	}
	if k.probe {
		if q != "" && k.query == "" {
			k.hits++
			return
		}
		rows()
		return
	}
	if k.query != "" && k.count(rows) == 0 {
		return
	}
	top := float32(18)
	if k.plain {
		top = 24
	}
	ui.Text(k.c, title).FontSize(12.5).FontWeight(600).TextColor(k.ink.muted).Margin(top, 0, 8, 16)
	k.card(rows)
}

// cardColors are the fill and edge of a card on the settings' pane.
func (a *app) cardColors() (fill, edge ui.Color) {
	if a.pal.dark {
		return white.Alpha(0.05), white.Alpha(0.09)
	}
	return white.Alpha(0.6), ui.RGBA(0, 0, 0, 0.07)
}

func (k *settingsKit) card(rows func()) {
	n := k.rows
	k.rows = 0
	fill, edge := k.a.cardColors()
	card := ui.Column(k.c).Background(fill)
	if k.plain {
		card.Radius(14)
	} else {
		card.Radius(20).Border(0.5, edge)
	}
	card.Children(rows)
	k.rows = n
}

// stateRow is a row whose desc says how things stand, not what it is.
func (k *settingsKit) stateRow(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc, keep: true}, control)
}

// row is a setting and its control.
func (k *settingsKit) row(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc}, control)
}

// sub is a setting of the one above it, shown while that one is on.
func (k *settingsKit) sub(label, desc string, on bool, control func()) {
	if !on && !k.searching {
		return
	}
	k.rowOf(settingRow{label: label, desc: desc, sub: true}, control)
}

func (k *settingsKit) rowOf(r settingRow, control func()) {
	if !k.match(r.label, r.desc, r.tip) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink := k.c, k.ink
	first := k.rows == 0
	k.rows++
	left := float32(20)
	if r.sub {
		left = 48
	}
	line := ink.line.Alpha(0.75)
	sub := r.sub
	if k.plain {
		k.plainRow(r, first, control)
		return
	}
	row := k.rowOpening(r.opens)
	row.Padding(11, 20, 11, left).Gap(20).AlignItems(ui.Center).MinHeight(62).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + 20, Y: b.Y, W: b.W - 40, H: 1}, line, 0)
			}
			if sub {
				p.Fill(ui.Rect{X: b.X + 30, Y: b.Y + 16, W: 2, H: b.H - 32}, line, 1)
			}
		}).
		Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, r.label).FontSize(14).FontWeight(500).Shrink(1).MinWidth(0)
					if r.badge != "" {
						ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Border(0.5, ink.line).Children(func() {
							ui.Text(c, r.badge).FontSize(11).FontWeight(600).TextColor(ink.muted)
						})
					}
					if r.tip != "" {
						infoTip(c, r.tip, ink)
					}
				})
				if r.desc != "" {
					if r.warn {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconWarn).Size(13, 13).Shrink(0).TextColor(warnColor)
							ui.Text(c, r.desc).FontSize(12.5).TextColor(warnColor).LineHeight(1.4).Shrink(1).MinWidth(0)
						})
					} else {
						ui.Text(c, r.desc).FontSize(12.5).TextColor(ink.muted).LineHeight(1.4)
					}
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(control)
		})
}

// plainRow is a row as the settings have them: its name, and its
// control at the end of the line; under its name what it has to say
// only if that is a caution or how things stand, or while searching,
// where it may be what was found.
func (k *settingsKit) plainRow(r settingRow, first bool, control func()) {
	c, ink := k.c, k.ink
	line := ink.line.Alpha(0.75)
	// Under its name only a caution, or anything while searching, where it
	// may be what was found. How things stand is its value, at its end
	// (keep); what it is, said as the pointer rests on its name.
	said := r.desc != "" && (r.warn || k.searching)
	state := r.keep && r.desc != "" && !said
	row := k.rowOpening(r.opens)
	row.Padding(4, 12, 4, 16).Gap(16).AlignItems(ui.Center).MinHeight(48)
	if phoneBrowser(c) {
		row.Column().Padding(10, 12).Gap(6).AlignItems(ui.Stretch)
	}
	row.Draw(func(p *ui.Painter, b ui.Rect) {
		rowLit(p, b, r.opens)
		if !first {
			p.Fill(ui.Rect{X: b.X + 16, Y: b.Y, W: b.W - 16, H: 1}, line, 0)
		}
	}).
		Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					label := ui.Text(c, r.label).FontSize(14).Shrink(1).MinWidth(0)
					if r.sub {
						label.TextColor(ink.muted)
					}
					// Said as the pointer rests on its name, not anywhere on
					// the row; its ⓘ's words too, which has no ⓘ any more.
					tip := r.tip
					if r.desc != "" && !said && !state {
						tip = strings.TrimSpace(r.desc + "\n" + r.tip)
					}
					if tip != "" {
						label.Tooltip(tip)
					}
					if r.badge != "" {
						ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Children(func() {
							ui.Text(c, r.badge).FontSize(11).FontWeight(600).TextColor(ink.muted)
						})
					}
				})
				if said {
					color := ink.muted
					if r.warn {
						color = warnColor
					}
					ui.Text(c, r.desc).FontSize(12).TextColor(color).LineHeight(1.4)
				}
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				if state {
					ui.Text(c, r.desc).FontSize(14).TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0).Margin(0, 6, 0, 0).Tooltip(r.desc)
				}
				control()
			})
		})
}

// infoTip is an ⓘ that says tip as the pointer is over it.
func infoTip(c *ui.Context, tip string, ink paneInk) {
	ui.Box(c.Key("tip")).Size(16, 16).Center().Shrink(0).Tooltip(tip).Label(tip).Children(func() {
		ui.Icon(c, iconInfo).Size(14, 14).TextColor(ink.faint)
	})
}

// block is a part of a card that is not a row, found by words.
func (k *settingsKit) block(words string, fn func()) {
	if !k.match(words) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	k.rows++
	fn()
}

// button is an action of the settings: its words, with no capsule round
// them, in the accent; grey, red under the pointer, for one that takes
// something away (danger). A row has one control: a switch, a value with
// its ⌄ (choose, menu) or this.
func (k *settingsKit) button(key any, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := settingAction(k.c.Key(key), k.ink, k.a.pal.accent, label, icon, disabled, danger)
	if b.Clicked() {
		k.a.pressedFrom(b, 14) // what it opens flies out of it
	}
	return b
}

// settingAction is an action of the settings' rows (settingsKit.button).
func settingAction(c *ui.Context, ink paneInk, accent ui.Color, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := ui.ButtonBase(c).Height(32).PaddingX(8).Gap(5).Radius(8).AlignItems(ui.Center).Shrink(0).
		FocusRing(false).Label(label).Disabled(disabled)
	hot := b.Hovered() && !disabled
	bg, fg := ui.Transparent, accent
	if danger {
		fg = ink.muted
		if hot {
			fg = dangerColor
		}
	}
	if hot {
		bg = ink.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).TextColor(b.AnimateColor("fg", fg, motionHover))
	if disabled {
		b.Opacity(0.4)
	}
	b.Children(func() {
		if icon == iconPlus {
			ui.Icon(c, icon).Size(13, 13)
		}
		ui.Text(c, label).FontSize(14).FontWeight(500).SingleLine()
	})
	return b
}

// pick is a segmented control, for a choice of two or three short words
// (four characters at most, no membership tag): the rest are a value and
// its ⌄ (choose). It reports a change.
func (k *settingsKit) pick(key, label string, i *int, labels ...string) bool {
	return k.a.segmentedControl(k.c.Key(key), i, labels, true, nil)
}

// pickTips is pick with each of labels explained, as the pointer rests on
// it, by its tip.
func (k *settingsKit) pickTips(key string, i *int, tips []string, labels ...string) bool {
	return k.a.segmentedTips(k.c.Key(key), i, labels, tips)
}

// pickIcons is pick of icons, named by labels, as 外观's sun, moon and
// screen.
func (k *settingsKit) pickIcons(key string, i *int, icons []*ui.SVG, labels ...string) bool {
	return k.a.segmentedIcons(k.c.Key(key), i, icons, labels, nil)
}

// menu is a value with what can be done with it, as a folder's path: its
// ⌄ opens the actions, run with the one chosen.
func (k *settingsKit) menu(key, label, value string, actions []string, run func(i int)) {
	shown := value
	changed := k.a.valueSelect(k.c.Key(key), label, &shown, actions)
	if !changed {
		return
	}
	for i, act := range actions {
		if act == shown {
			run(i)
		}
	}
}

// confirm is an action that takes something away for good, as 清除: asked
// once, it asks again, red, for a few seconds, and does it only then.
func (k *settingsKit) confirm(key, label string, disabled bool, run func()) {
	v := &k.a.settingsView
	asking := v.confirming == key && time.Since(v.confirmAt) < 4*time.Second
	words, ink := label, k.ink
	if asking {
		words = "确认" + label
		ink.muted = dangerColor
	}
	b := settingAction(k.c.Key(key), ink, k.a.pal.accent, words, nil, disabled, true)
	if !b.Clicked() {
		return
	}
	if asking {
		v.confirming = ""
		run()
		return
	}
	v.confirming, v.confirmAt = key, time.Now()
	a := k.a
	time.AfterFunc(4*time.Second, func() { a.post(a.redraw) })
}

// addRow is a row that adds to the list over it, all of it a button: a +
// and its words in the accent, at the start of the line.
func (k *settingsKit) addRow(key, label string, run func()) {
	if !k.match(label) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink, accent := k.c, k.ink, k.a.pal.accent
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	b := ui.ButtonBase(c.Key(key)).Padding(4, 12, 4, 16).Gap(8).MinHeight(48).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label)
	hot := b.Hovered()
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if hot {
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 2, W: r.W - 8, H: r.H - 4}, ink.hover, 8)
		}
		if !first {
			p.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 16, H: 1}, line, 0)
		}
	}).TextColor(accent).Children(func() {
		ui.Icon(c, iconPlus).Size(14, 14).Shrink(0)
		ui.Text(c, label).FontSize(14).FontWeight(500)
	})
	if b.Clicked() {
		run()
	}
}

func settingButton(c *ui.Context, ink paneInk, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := ui.ButtonBase(c).Height(32).PaddingX(16).Gap(6).Radius(999).AlignItems(ui.Center).Shrink(0).
		FocusRing(false).Label(label).Disabled(disabled)
	bg, fg := ink.hover, ink.text
	if danger {
		fg = dangerColor
	}
	if b.Hovered() && !disabled {
		bg = ink.press
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).Border(0.5, ink.line).TextColor(fg)
	if disabled {
		b.Opacity(0.45)
	}
	pose := ui.Pose{}
	if b.Pressed() && !disabled {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(500).SingleLine()
	})
	return b
}

// choose is a select of a setting among labels, calling pick with the one
// chosen.
func (k *settingsKit) choose(key, label, chosen string, labels []string, pick func(i int)) {
	changed := k.a.valueSelect(k.c.Key(key), label, &chosen, labels)
	if changed {
		for i, l := range labels {
			if l == chosen {
				pick(i)
			}
		}
	}
}

// toggle is the switch of a setting, calling then as it changes.
func (k *settingsKit) toggle(key, label string, on *bool, disabled bool, then func()) {
	if settingSwitch(k.c.Key(key), on).Label(label).Disabled(disabled).Changed() {
		if then != nil {
			then()
		}
		k.a.changed()
	}
}

// settingsBody shows one category, keeping its scroll position between
// visits, or while the listener searches, what matches in all of them.
func (a *app) settingsBody(c *ui.Context) {
	k := &settingsKit{a: a, c: c, ink: a.inkOn(false), plain: true, query: strings.ToLower(strings.TrimSpace(a.settingsView.query))}
	k.searching = k.query != ""
	key, scroll, label := any(a.settingsView.tab), &a.settingsView.scroll[a.settingsView.tab], settingsCategories[a.settingsView.tab].label
	if k.query != "" {
		key, scroll, label = "search", &a.settingsView.searchScroll, "搜索"
	}
	// Clear of the pane's round corners, above and below, where its
	// scroll bar would stand out past them.
	viewport := ui.Box(c.Key("settings-viewport")).Grow(1).Shrink(1).MinWidth(0).Margin(22, 0, 22, 0)
	w, _ := c.Size()
	if compactBrowser(w) {
		viewport.Margin(0, 0, 8, 0).MinHeight(0)
	}
	// Keep settings text on the final target. An edge Effect resamples the
	// entire viewport, softening even the text well outside its fade band.
	viewport.Children(func() {
		page := ui.Scroll(c.Key(key)).Label(label+"设置项").TrackScroll(scroll).Fill().Padding(4, 30, 12, 26)
		if compactBrowser(w) {
			page.Padding(4, 12, 12, 12)
		}
		if a.motion != motionOff {
			// The category before goes at once, nearly: the next comes in
			// over where it was.
			page.Transition(ui.ElementTransition{Animation: &settingsLeave, Exit: &ui.Motion{}})
		}
		// Not as the settings open: they come in whole.
		swap := a.motion != motionOff && !a.dialogScaling
		if swap {
			// The scroll only fades, its clip where it is: moved, a clip
			// is drawn on the CPU, and the whole page with it.
			a.enterAfterPaint(page, ui.Pose{Fade: 1}, motionSwap)
		}
		page.Children(func() {
			if k.query == "" {
				cat := settingsCategories[a.settingsView.tab]
				if a.settingsView.tab == settingsAbout && a.support.page {
					// 支持 Cloudy, in place of 关于's page, which it goes back to.
					col := ui.Column(c.Key("support"))
					if swap {
						a.enterAfterPaint(col, ui.Pose{Y: 8}, motionSwap)
					}
					col.Children(func() { a.supportPage(k) })
					return
				}
				col := ui.Column(c.Key(a.settingsView.tab))
				if swap {
					// What it holds rises, only moved: a move the renderer
					// folds into where it draws.
					a.enterAfterPaint(col, ui.Pose{Y: 8}, motionSwap)
				}
				col.Children(func() {
					ui.Text(c, cat.label).FontSize(26).FontWeight(700).Margin(0, 40, 0, 4)
					a.settingsPage(k, a.settingsView.tab)
				})
				return
			}
			ui.Text(c, "搜索结果").FontSize(26).FontWeight(700).Margin(0, 40, 0, 4)
			found := false
			for cat := settingsCategory(0); cat < settingsCategoryCount; cat++ {
				if k.count(func() { a.settingsPage(k, cat) }) == 0 {
					continue
				}
				found = true
				ui.Column(c.Key(cat)).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(22, 0, -10, 4).Children(func() {
						ui.Box(c).Size(22, 22).Radius(8).Center().Shrink(0).Background(k.ink.hover).Children(func() {
							ui.Icon(c, settingsCategories[cat].icon).Size(14, 14).TextColor(k.ink.muted)
						})
						ui.Text(c, settingsCategories[cat].label).FontSize(16).FontWeight(700)
					})
					a.settingsPage(k, cat)
				})
			}
			if !found {
				ui.Column(c).Padding(80, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSearch).Size(28, 28).TextColor(k.ink.faint)
					ui.Text(c, "没有找到「"+strings.TrimSpace(a.settingsView.query)+"」相关的设置").FontSize(14).TextColor(k.ink.muted)
				})
			}
		})
	})
}

// settingsPage is the groups of a category.
func (a *app) settingsPage(k *settingsKit, category settingsCategory) {
	switch category {
	case settingsAccount:
		a.settingsAccountPage(k)
	case settingsPlayback:
		a.settingsPlaybackPage(k)
	case settingsNowPlaying:
		a.settingsNowPlayingPage(k)
	case settingsLyrics:
		a.settingsLyricsPage(k)
	case settingsAppearance:
		a.settingsAppearancePage(k)
	case settingsHome:
		a.settingsHomePage(k)
	case settingsStorage:
		a.settingsStoragePage(k)
	case settingsSystem:
		return
	case settingsAbout:
		a.settingsAboutPage(k)
	}
}

func (a *app) settingsAccountPage(k *settingsKit) {
	c, ink := k.c, k.ink
	// The account and what it is told of the plays: one card.
	title := "网易云账号"
	if runtime.GOOS == "js" {
		title = "网易云账号 · 此 NAS 共享"
	}
	k.group(title, func() {
		defer a.scrobbleRow(k)
		if a.profile == nil {
			k.row("未登录", "登录后，每日推荐与歌单将根据你的口味生成", func() {
				if ui.PrimaryButton(c.Key("login"), "扫码登录").Clicked() {
					a.settingsView.open = false
					a.openLogin()
				}
			})
			return
		}
		prof := a.profile
		k.block("账号 登录 头像 昵称 退出登录 "+prof.Nickname, func() {
			ui.Row(c).Padding(16, 20).Gap(14).AlignItems(ui.Center).Children(func() {
				a.avatar(c, prof.AvatarURL, 52, ink.press)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, prof.Nickname).FontSize(16).FontWeight(700).SingleLine()
					if len(a.vip) == 0 {
						ui.Text(c, "已登录网易云音乐").FontSize(12.5).TextColor(ink.muted)
					}
					for i, m := range a.vip {
						ui.Row(c.Key(i)).Gap(8).AlignItems(ui.Center).Children(func() {
							memberTag(c, m, false)
							ui.Text(c, m.Expires.Format("2006.01.02")+" 到期").FontSize(12).TextColor(ink.muted).SingleLine()
						})
					}
				})
				if b := k.button("logout", "退出登录", iconSignOut, false, true); b.Clicked() {
					a.growFrom("sign-out", b, 14)
					a.askSignOut()
				}
			})
		})
	})
}

// scrobbleRow is whether the plays count on NetEase, under the account.
func (a *app) scrobbleRow(k *settingsKit) {
	c, s := k.c, &a.settings
	if !scrobbleWorks {
		// Shown, but not to be turned on, while NetEase counts none of
		// the plays told it: off whatever 1.2.0 kept.
		k.rowOf(settingRow{label: "计入网易云听歌记录", badge: "未开放", desc: "网易云目前不会计入第三方客户端发来的听歌记录，修好后再开放",
			tip: "把听完或听满 30 秒的歌计入账号的听歌时长和排行"}, func() {
			off := false
			settingSwitch(c.Key("scrobble"), &off).Label("计入网易云听歌记录（未开放）").Disabled(true)
		})
		return
	}
	k.rowOf(settingRow{label: "计入网易云听歌记录", desc: "以网易云 Mac 客户端的身份上报，理论上有账号风险，社区暂无封号案例",
		tip: "听完或听满 30 秒的歌会计入最近播放、听歌排行和累计听歌，网易云几分钟后才显示。这是网易云未公开的接口，以官方 Mac 客户端的身份发送：理论上存在账号风险，目前社区里还没有因此被封号的案例；网易云也可能随时不再计入。默认关闭", warn: true}, func() {
		k.toggle("scrobble", "计入网易云听歌记录", &s.Scrobble, a.profile == nil, nil)
	})
}

func (a *app) settingsPlaybackPage(k *settingsKit) {
	c, s := k.c, &a.settings
	k.group("音质与声音", func() {
		k.rowOf(settingRow{label: "播放音质", desc: "无损与 Hi-Res 需要黑胶 VIP，超清母带需要黑胶 SVIP，切换后立即生效",
			tip: "会员不够时，播放所能播放的最高音质"}, func() {
			labels := make([]string, len(qualityLevels))
			chosen := qualityLevels[2].label
			for i, q := range qualityLevels {
				labels[i] = q.label
				if q.level == s.Quality {
					chosen = q.label
				}
			}
			k.choose("quality", "播放音质", chosen, labels, func(i int) {
				if why := a.levelLocked(qualityLevels[i].level); why != "" {
					a.toast = why
					return
				}
				a.setQuality(qualityLevels[i].level)
			})
		})
		k.row("音量均衡", "按网易云测得的响度调整音量，让每首歌听起来一样响", func() {
			k.toggle("normalize", "音量均衡", &s.Normalize, false, func() { a.pl.SetVolume(a.volume) })
		})
		k.row("淡入淡出", "每首歌快结束时渐渐变轻，下一首渐渐响起，两首歌衔接在一起", func() {
			k.toggle("crossfade", "淡入淡出", &s.Crossfade, false, nil)
		})
		if s.Crossfade {
			k.row("淡入淡出时长", "两首歌重叠的时间", func() {
				labels := make([]string, len(crossfadeChoices))
				chosen := ""
				for i, n := range crossfadeChoices {
					labels[i] = fmt.Sprintf("%d 秒", n)
					if n == a.crossfadeSec() {
						chosen = labels[i]
					}
				}
				k.choose("crossfade-sec", "淡入淡出时长", chosen, labels, func(i int) {
					s.CrossfadeSec = crossfadeChoices[i]
					a.changed()
				})
			})
		}
		// On, the preset is the row's value; off, what it is, its tooltip.
		effectsRow, desc := k.row, "均衡器与预设音效，对所有歌曲生效"
		if s.Effects.On {
			effectsRow, desc = k.stateRow, a.presetLabel()
		}
		effectsRow("音效", desc, func() {
			if settingSwitch(c.Key("effects-on"), &s.Effects.On).Label("开启音效").Changed() {
				a.effectsChanged()
			}
		})
		k.sub("均衡器与预设", "", true, func() {
			if b := k.button("effects-open", "调节…", nil, false, false); b.Clicked() {
				a.growFrom("effects", b, 14)
				a.openEffects()
			}
		})

		a.exclusiveRow(k)
	})
	k.group("播放方式", func() {
		k.row("单击歌曲时", "替换列表：播放这首歌所在的整个列表；插播：这首歌插到正在播放的歌后面马上播放，原来的列表不变。搜索结果里的歌总是插播，页头的「播放全部」总是替换列表", func() {
			i := int(b2f(s.ClickAdds))
			if k.pick("click-adds", "单击歌曲时", &i, "替换列表", "插播") {
				s.ClickAdds = i == 1
				a.changed()
			}
		})
		// How long is left is the row's value; set none, what it does is
		// its description.
		sleepRow := k.row
		if a.sleep.minutes != 0 || !a.sleep.at.IsZero() {
			sleepRow = k.stateRow
		}
		a.sleepRow(c, sleepRow)
		a.podcastSpeedRow(c, k.row)
		k.row("标出副歌", "在进度条上用浅色标出副歌，鼠标停在上面显示时间。网易云没有标的歌，按歌词里重复的段落推测", func() {
			k.toggle("chorus-marks", "在进度条上标出副歌", &s.ChorusMarks, false, nil)
		})
	})
	if a.captionsShown() {
		k.group("播客字幕", func() { a.captionSettings(k) })
	}
}

// scaleChoices are sizes of lyrics, from small to large, in tenths.
func scaleChoices(from, to int) (labels []string, values []float64) {
	for v := from; v <= to; v += 10 {
		labels = append(labels, fmt.Sprintf("%d%%", v))
		values = append(values, float64(v)/100)
	}
	return labels, values
}

// scaleLabel names a size of scaleChoices, 0 being 1.
func scaleLabel(v float64) string {
	if v <= 0 {
		v = 1
	}
	return fmt.Sprintf("%d%%", int(math.Round(v*10))*10)
}

// settingsThemeGroup chooses the theme and its colors.
func (a *app) settingsThemeGroup(k *settingsKit) {
	c, ink, s := k.c, k.ink, &a.settings
	k.group("主题", func() {
		k.row("外观", "浅色、深色，或跟着系统切换", func() {
			modes := []string{"light", "dark", "system"}
			i := 0
			for k, m := range modes {
				if m == s.Appearance {
					i = k
				}
			}
			if k.pickIcons("appearance", &i, []*ui.SVG{iconSun, iconMoon, iconMonitor}, "浅色", "深色", "跟随系统") {
				// The new theme grows out of the segment chosen: the choice
				// is the setting's at once, the theme the window's once the
				// window as it was is kept (applyAppearance, in changed).
				s.Appearance = modes[i]
				a.revealTheme(a.mk.segAt, a.changed)
			}
		})
		// One row for where the accent comes from: a color of ours, the
		// desktop's, the cover's or one of the listener's own, a swatch
		// each, the one chosen ringed.
		k.row("主题色", "窗口和侧栏的底色、按钮与高亮都跟着它；也可以"+onSystem("跟随", "主题色")+"、当前歌曲的封面，或自己调一个颜色", func() {
			dark := c.Theme().Dark
			base := paletteFor(c.Theme())
			cover := s.AccentCover
			ui.Row(c.Key("accents")).Gap(2).AlignItems(ui.Center).Children(func() {
				for _, ac := range accentColors {
					fill := base.accent
					if ac.hex != "" {
						fill = accentFor(ui.Hex(ac.hex), dark)
					}
					if a.accentSwatch(c.Key("accent-"+ac.id), ink, "主题色："+ac.label, !cover && s.Accent == ac.hex, func(b ui.Element) { b.Background(fill) }) {
						s.Accent, s.AccentCover = ac.hex, false
						a.changed()
					}
				}
				ui.Box(c.Key("accent-rule")).Size(1, 16).Margin(0, 6).Background(ink.line)
				if a.sysAccent != "" || s.Accent == accentSystem {
					sys := base.accent
					if a.sysAccent != "" {
						sys = accentFor(ui.Hex(a.sysAccent), dark)
					}
					if a.accentSwatch(c.Key("accent-system"), ink, onSystem("跟随", "主题色"), !cover && s.Accent == accentSystem, func(b ui.Element) {
						b.Background(sys).Center().Children(func() { ui.Icon(c, iconMonitor).Size(11, 11).TextColor(white) })
					}) {
						s.Accent, s.AccentCover = accentSystem, false
						a.changed()
					}
				}
				art := ""
				if tr := a.pl.Current(); tr != nil {
					art = tr.Album.PicURL
				}
				if a.accentSwatch(c.Key("accent-cover"), ink, "跟随当前歌曲的封面", cover, func(b ui.Element) {
					if art == "" {
						b.Background(ink.hover).Center().Children(func() { ui.Icon(c, iconDisc).Size(12, 12).TextColor(ink.muted) })
						return
					}
					b.Children(func() { a.coverFill(c, art, 60, 11) })
				}) {
					s.AccentCover = !cover
					a.changed()
				}
				own := s.Accent != "" && s.Accent != accentSystem
				for _, ac := range accentColors {
					if ac.hex == s.Accent {
						own = false
					}
				}
				var at ui.Rect
				if a.accentSwatch(c.Key("accent-custom"), ink, "自定义主题色", !cover && own, func(b ui.Element) {
					at = b.Bounds()
					b.Draw(func(pt *ui.Painter, r ui.Rect) { colorWheel(pt, r) })
				}) {
					a.growFromRect("accent", at, at.H/2) // the picker flies out of the wheel
					draft := base.accent
					if hex := a.chosenAccent(); hex != "" {
						draft = ui.Hex(hex)
					}
					a.settingsView.accentDraft = accentPick{open: true, color: draft}
					a.redraw()
				}
			})
		})
	})
}

// accentSwatch is a swatch of the accent row: a round of 22, filled by
// fill, ringed 3 out while it is chosen and lifting a little under the
// pointer. It reports a click.
func (a *app) accentSwatch(c *ui.Context, ink paneInk, label string, on bool, fill func(dot ui.Element)) bool {
	// The ring is the swatch's outline, 2 wide, leaving 2 between it and
	// the round: both laid out in the swatch and moved by its pose, so
	// they stay on one center at any scale.
	const box, dot = 30, 22
	b := ui.ButtonBase(c).Size(box, box).Radius(999).Center().FocusRing(false).Label(label).Tooltip(label)
	ring := b.AnimateTo("ring", b2f(on), motionHover)
	pose := ui.Pose{}
	if b.Hovered() && !on {
		pose.Scale = 1.08
	}
	b.AnimatePose(a.pressedLift(b, pose), motionHover)
	b.Children(func() {
		if ring > 0.01 {
			ui.Box(c.Key("ring")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(999).Border(2, ink.text.Alpha(ring)).PassThrough()
		}
		d := ui.Box(c.Key("dot")).Size(dot, dot).Radius(999).Border(0.5, ink.line)
		fill(d)
	})
	return b.Clicked()
}

func (a *app) settingsStoragePage(k *settingsKit) {
	s := &a.settings
	k.group("下载", func() {
		k.row("下载音质", "可以和播放音质不同；无损、Hi-Res 与超清母带占用的空间大得多", func() {
			labels := make([]string, len(downloadLevels))
			chosen := downloadLevels[0].label
			for i, d := range downloadLevels {
				labels[i] = d.label
				if d.level == s.DownloadQuality {
					chosen = d.label
				}
			}
			k.choose("download-quality", "下载音质", chosen, labels, func(i int) {
				s.DownloadQuality = downloadLevels[i].level
				a.changed()
			})
		})
		a.nasFolderRow(k)
		a.downloadLayoutRows(k)
	})
}

// shortPath is a folder as a row's value says it: its last two names, the
// whole of it in the row's tooltip and its menu.
func shortPath(dir string) string {
	var parts []string
	for _, p := range strings.FieldsFunc(filepath.Clean(dir), func(r rune) bool { return r == '\\' || r == '/' }) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if n := len(parts); n > 2 {
		parts = parts[n-2:]
	}
	return strings.Join(parts, " › ")
}

// cacheMeter is a cache's row: how much of its room it takes, lit as the
// segments of a level meter, what that comes to, and 清除, which asks again.
func (k *settingsKit) cacheMeter(key, label string, used int64, limitMB int, lit ui.Color, clear func()) {
	if !k.match(label+"缓存", "已用", "清除") {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink := k.c, k.ink
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	words := cacheAmount(used) + " / " + cacheAmount(int64(limitMB)<<20)
	switch {
	case used < 0:
		words = "正在计算…"
	case limitMB == 0:
		words = cacheAmount(used) + "，已关闭"
	}
	ui.Row(c.Key(key)).Padding(4, 12, 4, 16).Gap(16).MinHeight(52).AlignItems(ui.Center).
		Draw(func(p *ui.Painter, b ui.Rect) {
			if !first {
				p.Fill(ui.Rect{X: b.X + 16, Y: b.Y, W: b.W - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Text(c, label).FontSize(14).Width(44).Shrink(0)
			ui.Box(c.Key("meter")).Grow(1).Shrink(1).MinWidth(96).Height(14).Label(label + "缓存 " + words).
				Draw(func(p *ui.Painter, r ui.Rect) {
					const n, gap = 48, 2
					w := (r.W - gap*(n-1)) / n
					on := 0
					if used > 0 && limitMB > 0 {
						on = int(math.Ceil(float64(used) / float64(int64(limitMB)<<20) * n))
						on = max(1, min(on, n))
					}
					for i := range n {
						col := ink.press
						if i < on {
							col = lit
						}
						p.Fill(ui.Rect{X: r.X + float32(i)*(w+gap), Y: r.Y, W: w, H: r.H}, col, w/2)
					}
				})
			// As wide in each row, for the meters to be as long.
			ui.Row(c).Width(128).Shrink(0).Justify(ui.End).Children(func() {
				ui.Text(c, words).FontSize(13).FontFeatures("tnum").TextColor(ink.muted).SingleLine()
			})
			k.confirm(key+"-clear", "清除", used <= 0, clear)
		})
}

// cacheAmount says n bytes as the cache rows do: 76 MB, 1.2 GB, 2 GB.
func cacheAmount(n int64) string {
	if n >= 1<<30 {
		if g := float64(n) / (1 << 30); g == math.Trunc(g) {
			return fmt.Sprintf("%d GB", int(g))
		} else {
			return fmt.Sprintf("%.1f GB", g)
		}
	}
	return fmt.Sprintf("%d MB", max(n, 0)>>20)
}

func (a *app) settingsSystemPage(k *settingsKit) {
	s := &a.settings
	k.group("快捷键", func() {
		// Some taken by other programs is how it stands: the row's value.
		keysRow, keys := k.row, "在其他软件里也能用"
		if s.GlobalKeys && a.keys.taken > 0 {
			keysRow, keys = k.stateRow, fmt.Sprintf("有 %d 组被其他软件占用", a.keys.taken)
		}
		keysRow("全局快捷键", keys, func() {
			k.toggle("global-keys", "全局快捷键", &s.GlobalKeys, false, a.applyGlobalKeys)
		})
		k.sub("自定义快捷键", "", s.GlobalKeys, func() {
			if b := k.button("shortcut-custom", "自定义…", nil, false, false); b.Clicked() {
				a.growFrom("shortcut-editor", b, 14)
				a.openShortcutEditor()
			}
		})
	})
	k.group("启动", func() {
		login := a.openAtLogin()
		k.row("开机时启动", onSystem("登录", "后自动打开 Cloudy"), func() {
			on := login
			if settingSwitch(k.c.Key("open-at-login"), &on).Label("开机时启动").Changed() {
				a.setOpenAtLogin(on)
			}
		})
		k.sub("隐藏到托盘", "开机自动打开时不弹出窗口，从托盘图标打开", login, func() {
			k.toggle("start-hidden", "开机启动时隐藏到托盘", &s.StartHidden, false, nil)
		})
	})
	k.group("窗口", func() {
		k.row("点击关闭按钮时", "隐藏到托盘时音乐继续播放，从托盘图标打开", func() {
			i := int(b2f(s.CloseQuits))
			if k.pick("close-action", "点击关闭按钮时", &i, "隐藏到托盘", "退出") {
				s.CloseQuits = i == 1
				a.changed()
			}
		})
		k.row("迷你窗口", "用一个置顶的小窗口代替主窗口；托盘菜单里也能打开", func() {
			if k.button("mini", "打开", nil, false, false).Clicked() {
				a.settingsView.open = false
				a.showMini()
			}
		})
		k.row("重置窗口位置", "桌面歌词和迷你窗口回到主屏幕的默认位置，找不到它们时用", func() {
			if k.button("reset-spots", "重置", nil, false, false).Clicked() {
				a.resetFloatSpots()
				a.say("reset-spots", "桌面歌词和迷你窗口已回到默认位置")
			}
		})
	})
	k.group("任务栏与系统媒体", func() {
		k.row("任务栏播放进度", "在任务栏图标上显示当前歌曲播放到哪里，暂停时显示为黄色", func() {
			k.toggle("taskbar-progress", "任务栏播放进度", &s.TaskbarProgress, false, a.syncProgress)
		})
		choices := []string{"标准", "高清", "原图"}
		sizes := []int{600, 1080, -1}
		chosen := choices[0]
		for i, n := range sizes {
			if s.MediaCover == n {
				chosen = choices[i]
			}
		}
		k.row("系统媒体封面", "系统媒体控件和读取它的壁纸、小组件拿到的封面：标准 600 像素，高清 1080 像素；原图最清晰，但每首歌要多下载几 MB", func() {
			k.choose("media-cover", "系统媒体封面清晰度", chosen, choices, func(i int) {
				s.MediaCover = sizes[i]
				a.changed()
				a.useMediaCover(true)
			})
		})
	})
}

func (a *app) settingsAboutPage(k *settingsKit) {

	k.group("软件信息", func() {
		k.block("软件信息 版本 源码 原项目 开源 "+mygo.App.Version(), func() { a.aboutCard(k) })
	})
	k.group("支持作者", func() {
		k.block(supportWords, func() { a.supportCard(k) })
	})
	k.group("NAS 版本", func() {
		k.row("源代码", "包含此版本的源代码、构建脚本和 AGPL 许可证", func() {
			if k.button("nas-source", "下载源码", iconDownload, false, false).Clicked() {
				mygo.Shell.OpenExternal(os.Getenv("CLOUDY_BASE") + "source.tar.gz")
			}
		})
	})
}

// settingSlider is a slider of a setting, from 0 to 1, with how far it is
// said beside it. It keeps the settings as the pointer lets go, rather than
// at each step of a drag.
func (a *app) settingSlider(c *ui.Context, label string, v *float64, on bool, ink paneInk) {
	opacity := float32(1)
	if !on {
		opacity = 0.4
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Opacity(opacity).Children(func() {
		s := ui.SliderBase(c.Key("slider"), v, 0, 1).Width(200).Height(22).Step(0.01).FocusRing(false).Label(label).Disabled(!on).Cursor(ui.CursorPointer)
		if s.Changed() {
			a.settingsView.dirty = true
			a.redraw()
		}
		held := s.Pressed()
		if a.settingsView.dirty && !held {
			a.settingsView.dirty = false
			a.settings.save()
		}
		thick := float32(4)
		if s.Hovered() || held {
			thick = 5
		}
		thick = s.AnimateTo("thick", thick, ui.Snappy)
		at, accent := float32(*v), a.pal.accent
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, ink.press, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*at), H: thick}, accent, thick/2)
			const knob = 18
			k := ui.Rect{X: r.X + (r.W-knob)*at, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}
			p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(k, white, knob/2)
		})
		ui.Text(c, fmt.Sprintf("%d%%", int(*v*100+0.5))).FontSize(12).FontFeatures("tnum").TextColor(ink.muted).Width(36).TextAlign(ui.End)
	})
}
