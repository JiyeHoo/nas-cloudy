package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Cloudy comes out on two channels: releases (1.4.5), and previews of the
// next one (1.4.5-preview.7), which preview.yml makes of main. The version
// they lead to is in NEXT_VERSION, left far enough that a fix of the
// release before (1.4.3) comes before it.

// channelPreview is settings.UpdateChannel's value for the previews; empty
// is the releases.
const channelPreview = "preview"

// previewTag is the release that holds the manifests of the newest preview,
// put over those before: its address stays, so mirrors carry it.
const previewTag = "preview"

// channelChoice is a channel as the listener chooses it.
type channelChoice struct{ channel, label, about string }

// updateChannels are the channels, in the order they are offered.
func updateChannels() []channelChoice {
	return []channelChoice{
		{"", "稳定版", "先在预览版里试过再发布，更新较慢，适合大多数人"},
		{channelPreview, "预览版", "最先用上新功能和修复，更新频繁，偶尔会遇到 bug"},
	}
}

// previewsHere reports whether previews are made for this system; tests
// swap it. Elsewhere there is no channel to choose.
var previewsHere = runtime.GOOS == "windows"

// updatesEnabled reports whether this copy can update itself; tests swap it.
var updatesEnabled = func() bool { return mygo.Updater.Enabled() }

// appVersion is the version running; tests swap it.
var appVersion = func() string { return mygo.App.Version() }

// isPreview reports whether version is one of the previews.
func isPreview(version string) bool { return strings.Contains(version, "-preview.") }

// releaseTag is the tag of the release on GitHub of version.
func releaseTag(version string) string {
	version = strings.TrimPrefix(version, "v")
	if isPreview(version) {
		return "preview-" + version
	}
	return "v" + version
}

// takesPreviews reports whether the listener chose the previews.
func (s *settings) takesPreviews() bool { return previewsHere && s.UpdateChannel == channelPreview }

// applyUpdateChannel has the updater look on the channel chosen.
func (a *app) applyUpdateChannel() {
	mygo.Updater.SetPrereleaseTag(previewTag)
	mygo.Updater.SetPrereleases(a.settings.takesPreviews())
}

// setUpdateChannel chooses a channel. What a check found on the other one
// is dropped; the next check looks on this.
func (a *app) setUpdateChannel(channel string) {
	if a.settings.UpdateChannel == channel {
		return
	}
	a.settings.UpdateChannel = channel
	a.applyUpdateChannel()
	if u := &a.update; !u.downloading && !u.ready {
		u.up, u.err, u.checked = nil, "", false
	}
	a.changed()
}

// backupSettings keeps a copy of the settings before an older version takes
// over, which drops what it doesn't know of them as it saves: beside them,
// named by the version that wrote them.
func (a *app) backupSettings(version string) error {
	path := a.settings.path
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(filepath.Dir(path), "settings-"+version+".json"), b, 0o600)
}

// channelAsk is the pane that asks once, after the update that brought the
// channels, which of them the listener takes.
type channelAsk struct {
	open   bool
	asking bool   // until they answer, or close it
	chosen string // the channel picked in it
	check  bool   // it was answered with a channel to look on at once
}

// askChannel opens that pane, unless it was answered or there is nothing to
// choose. A first install isn't asked: it keeps to the channel it came
// from. The pane before an answer leaves the channel as it is.
func (a *app) askChannel(version string, updated bool) {
	s := &a.settings
	if s.ChannelAsked || !previewsHere || !a.updates {
		return
	}
	channel := ""
	if isPreview(version) {
		channel = channelPreview // a preview they installed by hand
	}
	if !updated {
		s.UpdateChannel, s.ChannelAsked = channel, true
		a.applyUpdateChannel()
		s.save()
		return
	}
	if !updatesEnabled() {
		return
	}
	a.channel = channelAsk{open: true, asking: true, chosen: channel}
}

// answerChannel takes what the pane was answered with; closed without one,
// it is the channel of the version running.
func (a *app) answerChannel(channel string) {
	ask := &a.channel
	ask.open, ask.asking = false, false
	a.settings.ChannelAsked = true
	// Not a channel they are on already: there is nothing to get yet.
	ask.check = channel == channelPreview && !isPreview(appVersion())
	a.setUpdateChannel(channel)
	a.settings.save()
}

// channelSettled follows the pane: closed any way, it is answered; then
// comes the check it asked for, and then what the update brought, which
// waited for both.
func (a *app) channelSettled() {
	ask := &a.channel
	if ask.asking && !ask.open {
		channel := ""
		if isPreview(appVersion()) {
			channel = channelPreview
		}
		a.answerChannel(channel)
	}
	if ask.asking {
		return
	}
	if ask.check {
		ask.check = false
		a.checkForUpdates()
	}
	if w := &a.whatsNew; w.held && !a.update.open {
		w.held, w.open = false, true
	}
}

// channelDialog is that pane: the two channels, each with what it is.
func (a *app) channelDialog(c *ui.Context) {
	ask := &a.channel
	a.channelSettled()
	ink := a.inkOn(false)
	a.dialog(c, "channel", 0.35, &ask.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(440).TextColor(ink.text).Label("选择发布渠道")
		dialogHeader(c, ink, "选择发布渠道", "以后 Cloudy 会分两个渠道更新，选一个适合你的", func() { ask.open = false })
		ui.Column(c).Padding(0, 20).Gap(4).Children(func() {
			for _, ch := range updateChannels() {
				on := ch.channel == ask.chosen
				row := ui.ButtonBase(c.Key(ch.label)).Height(60).PaddingX(12).Gap(10).Radius(14).AlignItems(ui.Center).
					Justify(ui.Start).FocusRing(false).Label(ch.label).Selected(on)
				bg := ui.Transparent
				switch {
				case on:
					bg = a.pal.accent.Alpha(0.12)
				case row.Pressed():
					bg = ink.press
				case row.Hovered() || row.FocusVisible():
					bg = ink.hover
				}
				row.Background(row.AnimateColor("bg", bg, motionHover))
				row.Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, ch.label).FontSize(14).FontWeight(600).TextColor(ink.text).SingleLine()
						ui.Text(c, ch.about).FontSize(12.5).TextColor(ink.muted).SingleLine()
					})
					if on {
						ui.Icon(c, iconCheck).Size(16, 16).Shrink(0).TextColor(a.pal.accent)
					}
				})
				if row.Clicked() {
					ask.chosen = ch.channel
				}
			}
			ui.Text(c, "之后可以在「设置 → 关于 → 更新」里更改").FontSize(12).TextColor(ink.muted).Margin(8, 0, 0, 12)
		})
		dialogFooter(c, func() {
			if primaryButton(c.Key("ok"), "确定", nil, a.pal, false).Clicked() {
				a.answerChannel(ask.chosen)
			}
		})
	})
}

// channelRow is the settings' choice of a channel, each said as the pointer
// rests on it. It takes effect at the next check.
func (a *app) channelRow(k *settingsKit) {
	if !previewsHere {
		return
	}
	k.row("发布渠道", "切换后点「检查更新」，就会更新到那个渠道的版本；从预览版也可以回到稳定版", func() {
		channels := updateChannels()
		labels, tips, chosen := make([]string, len(channels)), make([]string, len(channels)), 0
		for i, ch := range channels {
			labels[i], tips[i] = ch.label, ch.about
			if ch.channel == a.settings.UpdateChannel {
				chosen = i
			}
		}
		if k.pickTips("update-channel", &chosen, tips, labels...) {
			a.setUpdateChannel(channels[chosen].channel)
		}
	})
}
