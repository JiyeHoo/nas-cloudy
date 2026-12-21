package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPrivateHomeHasOneRunningInstance(t *testing.T) {
	home := t.TempDir()
	alias := filepath.Join(t.TempDir(), "same-home")
	if err := os.Symlink(home, alias); err != nil {
		t.Fatal(err)
	}
	first, err := lockInstance(home)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate, err := lockInstance(alias); err == nil {
		duplicate.Close()
		first.Close()
		t.Fatal("opened the same private home twice")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := lockInstance(alias)
	if err != nil {
		t.Fatalf("restart after releasing home: %v", err)
	}
	restarted.Close()
}

func TestNASServiceSlotIsExclusive(t *testing.T) {
	t.Chdir(t.TempDir())
	// Linux uses the kernel's abstract namespace. Use a disposable
	// filesystem address to exercise the socket bind on the preview host.
	name := "service.sock"
	if runtime.GOOS == "linux" {
		name = fmt.Sprintf("@nas-cloudy.test-%d", os.Getpid())
	}
	first, err := lockNASService(name)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate, err := lockNASService(name); err == nil {
		duplicate.Close()
		first.Close()
		t.Fatal("two services claimed the same NAS slot")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "linux" {
		restarted, err := lockNASService(name)
		if err != nil {
			t.Fatalf("NAS service slot remained reserved after exit: %v", err)
		}
		restarted.Close()
	}
}
