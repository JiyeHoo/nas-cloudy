package app

import (
	"os"
	"runtime"
	"strings"
)

// systemName is what the settings call the system the app runs on, where
// they speak of its accent, its effects or its sign-in: Windows, macOS, or
// on Linux the desktop the listener uses, as XDG_CURRENT_DESKTOP names it,
// else 系统 (#254: the Linux build said "Windows").
func systemName() string {
	return systemNameOf(runtime.GOOS, os.Getenv("XDG_CURRENT_DESKTOP"))
}

func systemNameOf(goos, desktop string) string {
	switch goos {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	}
	// XDG_CURRENT_DESKTOP is a list, the desktop first: "KDE", "ubuntu:GNOME".
	for _, d := range strings.Split(desktop, ":") {
		switch strings.ToUpper(strings.TrimSpace(d)) {
		case "KDE":
			return "KDE Plasma"
		case "GNOME":
			return "GNOME"
		case "XFCE":
			return "Xfce"
		case "X-CINNAMON", "CINNAMON":
			return "Cinnamon"
		case "MATE":
			return "MATE"
		case "LXQT":
			return "LXQt"
		case "DEEPIN", "DDE":
			return "深度"
		case "BUDGIE":
			return "Budgie"
		case "COSMIC":
			return "COSMIC"
		}
	}
	return "系统"
}

// onSystem joins systemName into a phrase: 跟随 + Windows + 主题色 has spaces
// about the Latin name, 跟随 + 系统 + 主题色 none.
func onSystem(before, after string) string {
	name := systemName()
	if name == "系统" || name == "深度" {
		return before + name + after
	}
	return strings.TrimSpace(strings.TrimSpace(before) + " " + name + " " + strings.TrimSpace(after))
}
