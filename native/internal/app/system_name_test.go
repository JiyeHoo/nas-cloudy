package app

import "testing"

// The settings name the system the app runs on: on Linux the desktop, not
// Windows (#254).
func TestSystemName(t *testing.T) {
	for _, c := range []struct{ goos, desktop, want string }{
		{"windows", "", "Windows"},
		{"darwin", "", "macOS"},
		{"linux", "KDE", "KDE Plasma"},
		{"linux", "ubuntu:GNOME", "GNOME"},
		{"linux", "X-Cinnamon", "Cinnamon"},
		{"linux", "Hyprland", "系统"},
		{"linux", "", "系统"},
	} {
		if got := systemNameOf(c.goos, c.desktop); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.goos, c.desktop, got, c.want)
		}
	}
}
