//go:build !js

package app

import (
	"github.com/egoist/mygo"
	"slices"
)

// applyUpdateSource has the updater fetch from the source the listener
// chose. A mirror no longer in updateMirrors, kept from an older version,
// counts as the automatic choice.
func (a *app) applyUpdateSource() {
	switch src := a.settings.UpdateSource; {
	case src == "github":
		mygo.Updater.SetMirrors()
		mygo.Updater.SetMirrorsOnly(false)
	case src != "" && slices.Contains(updateMirrors, src):
		mygo.Updater.SetMirrors(src)
		mygo.Updater.SetMirrorsOnly(true)
	default:
		mygo.Updater.SetMirrors(updateMirrors...)
		mygo.Updater.SetMirrorsOnly(false)
	}
}
