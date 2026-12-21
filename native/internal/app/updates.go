package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

// The update check and the install, which tests swap: they need a build
// with updates, and the network.
var (
	checkUpdate = func(ctx context.Context) (*mygo.Update, error) { return mygo.Updater.Check(ctx) }
	// checkAnyUpdate also finds the version of the channel that is older
	// than the one running.
	checkAnyUpdate = func(ctx context.Context) (*mygo.Update, error) { return mygo.Updater.CheckAny(ctx) }
	installUpdate  = func(up *mygo.Update, progress func(got, total int64)) error {
		return up.Install(context.Background(), progress)
	}
	relaunchApp = mygo.App.Relaunch
)

// updateState is what the update pane shows: the check under way, the update
// it found, and the download of it.
type updateState struct {
	open        bool
	checking    bool
	auto        bool // the check is the app's own, not the listener's
	checked     bool // a check finished
	up          *mygo.Update
	err         string
	downloading bool
	got, total  int64
	ready       bool // installed, waiting for the restart
}

// useUpdater makes the app one that checks for its updates itself, and
// offers them in the update pane rather than in a window of the updater
// plugin, whose plain UI sat apart from the app's glass.
func (a *app) useUpdater() {
	if runtime.GOOS == "js" {
		return
	}
	a.updates = true
	a.applyUpdateSource()
	a.applyUpdateChannel()
}

// updateSources are the sources the listener may download updates from, in
// the settings, as UpdateSource holds them: the first tries GitHub and then
// each mirror, the others keep to one.
func updateSources() []struct{ source, label string } {
	sources := []struct{ source, label string }{
		{"", "自动"},
		{"github", "官方源"},
	}
	for i, m := range updateMirrors {
		sources = append(sources, struct{ source, label string }{m, fmt.Sprintf("镜像源 %d", i+1)})
	}
	return sources
}

// checkForUpdates checks for updates as the listener asked, and shows what
// it finds in the update pane.
func (a *app) checkForUpdates() {
	a.startCheck(false)
}

// startCheck checks for updates: auto for the app's own check, which tells
// the listener only when there is one, else for the listener, who sees the
// pane from the start.
func (a *app) startCheck(auto bool) {
	u := &a.update
	// Installed, the update waits for the restart: checking again would
	// find it once more, as this is still the version before, and installing
	// it again fails, its files in use. The pane says to restart.
	if u.checking || u.downloading || u.ready {
		if !auto {
			// The listener asking while the app's own check runs takes it
			// over: what it finds is offered, not installed unasked (#129).
			if u.checking {
				u.auto = false
			}
			u.open = true
			a.redraw()
		}
		return
	}
	u.checking, u.auto, u.err, u.ready = true, auto, "", false
	if !auto {
		u.open = true
		a.redraw()
	}
	// Only the listener goes back, from a preview to the release, when they
	// chose the releases and asked; the app's own check waits for the next.
	check, channel := checkUpdate, a.settings.UpdateChannel
	if !auto && !a.settings.takesPreviews() && isPreview(appVersion()) {
		check = checkAnyUpdate
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		up, err := check(ctx)
		a.post(func() {
			if a.settings.UpdateChannel != channel {
				// The listener changed the channel meanwhile: what came is
				// the other's. Waiting for it, they get the one they chose.
				a.update.checking = false
				if a.update.open {
					a.startCheck(false)
				}
				a.redraw()
				return
			}
			a.checkedUpdates(up, err)
		})
	}()
}

// checkedUpdates applies what a check found, or why it failed.
func (a *app) checkedUpdates(up *mygo.Update, err error) {
	u := &a.update
	u.checking, u.checked = false, true
	a.settings.UpdateChecked = time.Now().Unix()
	a.settings.save()
	switch {
	case err != nil:
		u.up, u.err = nil, updateError(err)
	case up == nil:
		u.up, u.err = nil, ""
	default:
		u.up, u.err = up, ""
	}
	switch {
	case u.up != nil && a.settings.UpdateInstall && u.auto:
		// The app's own check installs in the background, for the next
		// launch: nothing to ask. One the listener asked for offers the
		// update, for them to choose to install it now or not.
		a.installUpdate()
	case u.up != nil:
		u.open = true
	default:
		if u.auto {
			u.open = false
		}
	}
	a.redraw()
}

// installUpdate downloads the update found, and installs it.
func (a *app) installUpdate() {
	u := &a.update
	if u.up == nil || u.downloading || u.ready {
		return
	}
	u.downloading, u.err, u.got, u.total = true, "", 0, 0
	up := u.up
	if up.Older {
		if err := a.backupSettings(appVersion()); err != nil {
			u.downloading, u.err = false, "没能备份设置，所以没有安装："+err.Error()
			a.redraw()
			return
		}
	}
	a.redraw()
	go func() {
		err := installUpdate(up, func(got, total int64) {
			a.post(func() {
				a.update.got, a.update.total = got, total
				a.redraw()
			})
		})
		a.post(func() {
			u := &a.update
			u.downloading = false
			if err != nil {
				u.err = "安装失败：" + err.Error()
			} else {
				u.ready = true
				// Said at the first launch of it.
				a.settings.UpdateNotes = &updateNotes{Version: up.Version, Notes: up.Notes, Back: up.Older}
				a.settings.save()
				if !u.open {
					a.toast = "新版本已装好，下次打开软件时生效"
				}
			}
			a.redraw()
		})
	}()
}

// updateError says why a check failed, in the listener's words.
func updateError(err error) string {
	if errors.Is(err, mygo.ErrUpdatesDisabled) {
		return "这个版本不能自动更新：开发版、用 .deb 安装的版本，或安装位置不可写。请到 GitHub 下载新版本。"
	}
	return "检查更新失败，请检查网络，或到设置里换一个下载源后重试。"
}

// autoCheckUpdates looks for updates soon after launch, and then once a day,
// while the listener asked to be told of new versions.
func (a *app) autoCheckUpdates() {
	if !a.settings.UpdateChecks {
		return
	}
	if last := time.Unix(a.settings.UpdateChecked, 0); time.Since(last) < 20*time.Hour {
		return
	}
	// Let the app open, and the first page load, before asking GitHub.
	time.Sleep(12 * time.Second)
	a.post(func() {
		// Not while the listener is asked which channel to look on: the
		// next launch does.
		if !a.channel.asking {
			a.startCheck(true)
		}
	})
}
