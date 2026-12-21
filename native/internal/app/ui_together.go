package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// togetherDialog is the panel of 一起听, flown out of the row of the song
// menu, or the avatars of the bar and Now Playing, that opened it: to
// start, waiting for the other member, or listening together.
func (a *app) togetherDialog(c *ui.Context) {
	t := &a.together
	a.dialog(c, "together", 0.2, &t.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Width(340).TextColor(ink.text)
		switch {
		case !t.in:
			a.togetherStartView(c, ink)
		case !t.room.Connected:
			a.togetherWaitView(c, ink)
		default:
			a.togetherRoomView(c, ink)
		}
	})
	a.togetherEndDialog(c)
}

// togetherStartView offers the ways in: an invitation found on the
// clipboard, the friends to invite, a link to send or one to paste.
func (a *app) togetherStartView(c *ui.Context, ink paneInk) {
	t := &a.together
	name := ""
	if t.song != nil {
		name = t.song.Name
	} else if tr := a.pl.Current(); tr != nil {
		name = tr.Name
	}
	sub := "和一位好友同时听，谁都能切歌"
	if name != "" {
		sub = "从《" + name + "》开始，" + sub
	}
	dialogHeader(c, ink, "一起听", sub, func() { t.open = false })
	ui.Column(c.Key("start")).Padding(0, 14, 16, 14).Gap(2).Children(func() {
		if t.clip != "" {
			card := ui.Row(c.Key("clip")).Padding(10, 10, 10, 12).Gap(10).Radius(14).AlignItems(ui.Center).
				Background(a.pal.accent.Alpha(0.1)).Margin(0, 0, 6, 0)
			card.Children(func() {
				ui.Icon(c, iconTogether).Size(16, 16).Shrink(0).TextColor(a.pal.accent)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, "剪贴板里有一起听邀请").FontSize(13).FontWeight(600)
					ui.Text(c, "加入后，列表换成房间里的").FontSize(11.5).TextColor(ink.muted)
				})
				if settingAction(c.Key("join-clip"), ink, a.pal.accent, "加入", nil, t.busy != "", false).Clicked() {
					a.togetherJoin(t.clip)
				}
			})
		}
		a.togetherFriends(c, ink)
		menuLine(c.Key("line"), ink)
		if row := a.menuRow(c, menuAction{label: "复制邀请链接", icon: iconLink}, false, true, ink); row.Clicked() && t.busy == "" {
			a.togetherCreate(t.song, 0)
		}
		if t.pasting {
			field := ui.Row(c.Key("link-row")).Height(36).Margin(4, 0, 0, 0).Padding(0, 4, 0, 14).Gap(6).Radius(999).
				AlignItems(ui.Center).Background(ink.hover)
			field.Children(func() {
				in := ui.TextInputBase(c.Key("link"), &t.link).AutoFocus().Grow(1).MinWidth(0).
					Placeholder("粘贴一起听链接").FontSize(12.5).Label("一起听链接")
				ready := strings.Contains(t.link, "http") && t.busy == ""
				if settingAction(c.Key("join-link"), ink, a.pal.accent, "加入", nil, !ready, false).Clicked() || in.Submitted() && ready {
					a.togetherJoin(t.link)
				}
			})
		} else if row := a.menuRow(c, menuAction{label: "粘贴链接加入…", icon: iconClipboard}, false, true, ink); row.Clicked() {
			t.pasting = true
		}
		switch t.busy {
		case "create":
			togetherBusy(c, ink, "正在建房间…")
		case "join":
			togetherBusy(c, ink, "正在加入…")
		}
	})
}

// togetherBusy says what is on its way.
func togetherBusy(c *ui.Context, ink paneInk, msg string) {
	ui.Text(c.Key("busy"), msg).FontSize(12).TextColor(ink.muted).Padding(8, 10, 0, 10)
}

// togetherFriends lists those the listener talks to in private messages,
// to invite: NetEase sends them the invitation.
func (a *app) togetherFriends(c *ui.Context, ink paneInk) {
	t := &a.together
	if len(t.friends) == 0 {
		return
	}
	ui.Text(c.Key("friends"), "邀请好友").FontSize(12.5).FontWeight(600).TextColor(ink.muted).Padding(6, 10, 4, 10)
	for _, u := range t.friends {
		row := ui.Row(c.Key(u.UserID)).Height(44).PaddingX(10).Gap(10).Radius(14).AlignItems(ui.Center)
		row.Children(func() {
			a.avatar(c, u.AvatarURL, 28, ink.hover)
			ui.Text(c, u.Nickname).FontSize(13).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			label, done := "邀请", t.invited[u.UserID]
			if done {
				label = "已邀请"
			}
			if settingAction(c.Key("invite"), ink, a.pal.accent, label, nil, done || t.busy != "", false).Clicked() {
				a.togetherInvite(u.UserID)
			}
		})
	}
}

// togetherSeats is the two of a room, side by side, or one by the other's
// empty seat; met draws them together.
func (a *app) togetherSeats(c *ui.Context, ink paneInk, other *netease.TogetherUser) {
	me := ""
	if a.profile != nil {
		me = a.profile.AvatarURL
	}
	gap := float32(16)
	if other != nil {
		gap = 0
	}
	ui.Row(c.Key("seats")).Padding(26, 0, 12, 0).Gap(gap).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		a.avatar(c, me, 46, ink.hover)
		if other == nil {
			seat := ui.Box(c.Key("empty")).Size(46, 46).Radius(999).Border(1.5, ink.faint).Center().Shrink(0)
			seat.Children(func() { ui.Icon(c, iconPlus).Size(18, 18).TextColor(ink.faint) })
			return
		}
		ui.Box(c.Key("other")).Margin(0, 0, 0, -12).Shrink(0).Children(func() {
			a.avatar(c, other.Avatar, 46, ink.hover)
		})
	})
}

// togetherWaitView waits for the other member: the link again, to send,
// the friends to invite, and a way out.
func (a *app) togetherWaitView(c *ui.Context, ink paneInk) {
	a.togetherSeats(c, ink, nil)
	ui.Column(c.Key("wait")).Padding(0, 14, 16, 14).Gap(2).Children(func() {
		ui.Text(c, "等对方加入").FontSize(15).FontWeight(700).TextAlign(ui.Center)
		ui.Text(c, "对方打开链接就能进来，手机和电脑都行").FontSize(12.5).TextColor(ink.muted).TextAlign(ui.Center).Margin(0, 0, 12, 0)
		link := ui.Row(c.Key("link")).Height(36).Padding(0, 4, 0, 14).Gap(8).Radius(999).AlignItems(ui.Center).Background(ink.hover)
		link.Children(func() {
			ui.Text(c, strings.TrimPrefix(a.togetherLink(), "https://")).FontSize(12).TextColor(ink.muted).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			if settingAction(c.Key("copy"), ink, a.pal.accent, "复制", nil, false, false).Clicked() {
				a.togetherCopyLink()
			}
		})
		ui.Box(c).Height(8)
		a.togetherFriends(c, ink)
		menuLine(c.Key("line"), ink)
		if row := a.menuRow(c, menuAction{label: "取消", icon: iconX, danger: true}, false, true, ink); row.Clicked() {
			a.togetherLeave()
		}
	})
}

// togetherRoomView is the two listening: whether the two are in step, how
// long they have listened, their list, and the way out.
func (a *app) togetherRoomView(c *ui.Context, ink paneInk) {
	t := &a.together
	other, _ := a.togetherPartner()
	a.togetherSeats(c, ink, &other)
	ui.Column(c.Key("room")).Padding(0, 14, 16, 14).Gap(2).Children(func() {
		ui.Text(c, "和 "+a.togetherPartnerName()+" 一起听").FontSize(15).FontWeight(700).TextAlign(ui.Center).SingleLine()
		status := "已同步"
		if t.unstable {
			status = "连接不稳，正在重连"
		}
		ui.Text(c, status).FontSize(12.5).TextColor(ink.muted).TextAlign(ui.Center)
		ui.Text(c, togetherSoFar(time.Since(t.since), t.songs)).FontSize(12.5).TextColor(ink.muted).TextAlign(ui.Center).Margin(0, 0, 12, 0)
		list := menuAction{label: "共享列表", icon: iconQueue, note: fmt.Sprintf("%d 首", len(a.pl.Queue()))}
		if row := a.menuRow(c, list, false, true, ink); row.Clicked() {
			t.open = false
			if a.pl.Current() != nil {
				a.settingsView.open = false
				a.nowPlaying = true
				a.npPane = paneQueue
			}
		}
		menuLine(c.Key("line"), ink)
		if row := a.menuRow(c, menuAction{label: "退出一起听", icon: iconSignOut, danger: true}, false, true, ink); row.Clicked() {
			a.togetherLeave()
		}
	})
}

// togetherSoFar says how long the two have listened, and to how many songs.
func togetherSoFar(d time.Duration, songs int) string {
	if d < time.Minute {
		return "刚刚开始"
	}
	return fmt.Sprintf("一起听了 %s，%d 首", togetherLength(d), max(songs, 1))
}

// togetherLength says d in hours and minutes: 1 小时 12 分钟.
func togetherLength(d time.Duration) string {
	m := int(d / time.Minute)
	switch {
	case m < 1:
		return "不到 1 分钟"
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	case m%60 == 0:
		return fmt.Sprintf("%d 小时", m/60)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// togetherEndDialog says the room ended, and how long the two listened.
func (a *app) togetherEndDialog(c *ui.Context) {
	t := &a.together
	a.dialog(c, "together-end", 0.35, &t.endOpen, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		e := t.end
		panel.Width(340).TextColor(ink.text)
		title := "一起听结束了"
		if e.left {
			title = e.partner + " 离开了"
		}
		ui.Column(c.Key("end")).Padding(26, 24, 0, 24).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconTogether).Size(30, 30).TextColor(ink.muted).Margin(0, 0, 10, 0)
			ui.Text(c, title).FontSize(20).FontWeight(700).TextAlign(ui.Center)
			ui.Text(c, togetherHeard(e.songs, e.length)).FontSize(13.5).LineHeight(1.6).TextAlign(ui.Center).Margin(6, 0, 0, 0)
			if e.total > e.length {
				ui.Text(c, "算上以前，一共一起听了 "+togetherLength(e.total)).FontSize(12.5).TextColor(ink.muted).TextAlign(ui.Center)
			}
		})
		dialogFooter(c, func() {
			if primaryButton(c.Key("ok"), "好", nil, a.pal, false).AutoFocus().Clicked() {
				t.endOpen = false
			}
		})
	})
}

// togetherHeard says what the two heard together this time.
func togetherHeard(songs int64, d time.Duration) string {
	if songs > 0 {
		return fmt.Sprintf("这次你们一起听了 %d 首，%s", songs, togetherLength(d))
	}
	return "这次你们一起听了 " + togetherLength(d)
}

// togetherAvatarsWidth is how wide togetherAvatars of size is.
func togetherAvatarsWidth(size float32) float32 {
	return 10 + size + (size + 3) - size/3
}

// togetherAvatars is the two of a room, one over the other, for the bar and
// Now Playing while the listener is in one: pressed, it opens the panel.
// The other's seat is empty until they come in, and greyed while the room
// does not answer.
func (a *app) togetherAvatars(c *ui.Context, size float32, color ui.Color, ring ui.Color) ui.Element {
	t := &a.together
	label := "一起听：等对方加入"
	if t.room.Connected {
		label = "和 " + a.togetherPartnerName() + " 一起听"
	}
	b := ui.ButtonBase(c).Height(size + 10).PaddingX(5).Radius(999).AlignItems(ui.Center).Label(label).Tooltip(label).FocusRing(false)
	bg := ui.Transparent
	if b.Hovered() {
		bg = color.Alpha(0.1)
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	me := ""
	if a.profile != nil {
		me = a.profile.AvatarURL
	}
	b.Children(func() {
		a.avatar(c, me, size, color.Alpha(0.2))
		other, ok := a.togetherPartner()
		seat := ui.Box(c.Key("other")).Size(size+3, size+3).Radius(999).Margin(0, 0, 0, -size/3).Center().Shrink(0).Border(1.5, ring)
		if !ok {
			seat.Border(1.2, color.Alpha(0.45)).Size(size, size).Margin(0, 0, 0, -size/4)
			return
		}
		if t.unstable {
			seat.Opacity(0.45)
		}
		seat.Children(func() { a.avatar(c, other.Avatar, size, color.Alpha(0.2)) })
	})
	if b.Clicked() {
		a.growFrom("together", b, 999)
		a.openTogether(nil)
	}
	return b
}
