package discord

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// dial opens the pipe of the Discord app running.
func dial() (conn, error) {
	var last error
	for i := range 10 {
		f, err := openPipe(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i))
		if err == nil {
			return f, nil
		}
		last = err
	}
	return nil, last
}

// openPipe opens the pipe at path for overlapped input and output: on a
// plain handle, a write would wait for the read under way. Whoever serves it
// may know who the listener is, not act as them.
func openPipe(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
