package app

import (
	"runtime"
	"strings"
	"time"

	"netease-music-mygo/internal/discord"
	"netease-music-mygo/internal/netease"
)

// discordAppID is the application Cloudy is registered as with Discord,
// whose name and icon it shows; with none, nothing is told Discord. There is
// no setting: whoever wants nothing shown turns activities off in Discord, or
// goes invisible there.
const discordAppID = "1576680857245192485"

// startPresence tells the Discord app, as it runs, what plays from now on.
func (a *app) startPresence() {
	if runtime.GOOS != "js" && discordAppID != "" && !isolatedProfile {
		a.presence = discord.New(discordAppID)
	}
}

// syncPresence shows on Discord what plays, or nothing while paused.
func (a *app) syncPresence() {
	if a.presence == nil {
		return
	}
	tr := a.pl.Current()
	if tr == nil || !a.pl.Playing() {
		a.presence.Set(nil)
		return
	}
	if !a.pl.Ready() {
		// Loading: what is shown stays until it plays.
		return
	}
	a.presence.Set(presenceOf(tr, a.pl.Position(), a.pl.Speed(), time.Now()))
}

// presenceOf is what Discord shows of tr, at pos at now, played at speed.
func presenceOf(tr *netease.Track, pos time.Duration, speed float64, now time.Time) *discord.Activity {
	act := &discord.Activity{Title: tr.Name, Artists: tr.ArtistNames(), Album: tr.Album.Name}
	if act.Album == act.Title {
		// A single: its name is there already.
		act.Album = ""
	}
	if pic := netease.Sized(tr.Album.PicURL, 512); strings.HasPrefix(pic, "https://") {
		act.Cover = pic
	}
	if speed <= 0 {
		speed = 1
	}
	heard := func(d time.Duration) time.Duration { return time.Duration(float64(d) / speed) }
	act.Start = now.Add(-heard(pos))
	if length := tr.Length(); length > pos {
		act.End = now.Add(heard(length - pos))
	}
	return act
}
