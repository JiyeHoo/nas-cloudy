//go:build !windows

package discord

import (
	"cmp"
	"fmt"
	"net"
	"os"
	"path/filepath"
)

// dial opens the socket of the Discord app running, also one installed from
// Flathub or as a snap.
func dial() (conn, error) {
	dir := cmp.Or(os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("TMPDIR"), os.Getenv("TMP"), os.Getenv("TEMP"), "/tmp")
	var last error
	for _, sub := range []string{"", "app/com.discordapp.Discord", "snap.discord"} {
		for i := range 10 {
			c, err := net.Dial("unix", filepath.Join(dir, sub, fmt.Sprintf("discord-ipc-%d", i)))
			if err == nil {
				return c, nil
			}
			last = err
		}
	}
	return nil, last
}
