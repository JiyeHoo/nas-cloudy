package discord

import (
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// A pipe as the app's takes a write while a read waits on it, and closing it
// ends that read.
func TestPipeReadsAndWritesAtOnce(t *testing.T) {
	path := fmt.Sprintf(`\\.\pipe\cloudy-discord-test-%d`, os.Getpid())
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_TYPE_BYTE, 1, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := os.NewFile(uintptr(h), path)
	defer server.Close()
	f, err := openPipe(path)
	if err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() {
		_, _, err := readFrame(f)
		read <- err
	}()
	time.Sleep(50 * time.Millisecond)
	if err := f.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("no deadline: %v", err)
	}
	if err := writeFrame(f, opFrame, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if op, b, err := readFrame(server); op != opFrame || string(b) != "{}" || err != nil {
		t.Fatalf("got %d %s %v", op, b, err)
	}
	f.Close()
	select {
	case err := <-read:
		if err == nil {
			t.Fatal("read something")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the read outlived its pipe")
	}
}
