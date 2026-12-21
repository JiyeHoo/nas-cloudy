package netease

import (
	"context"
	"net/url"
)

// The NAS keeps one shared provider jar behind Relay authentication.
var nas interface {
	call(context.Context, string, string, url.Values, map[string]any, int64, any, bool) error
	upload(context.Context, string, int64, string, func(int64, int64)) error
	restore() bool
	watchAccount(func(*Profile))
	mark(bool)
	clear() error
	importCookie(string) (*Profile, error)
}

// LogoutNAS waits for the gateway to forget its private session.
func LogoutNAS() error { return nas.clear() }

func WatchNASAccount(changed func(*Profile)) {
	if nas != nil {
		nas.watchAccount(changed)
	}
}
