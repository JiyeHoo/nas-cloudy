package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Settings saved go through a whole file: nothing is left beside them, and
// what was saved reads back.
func TestSettingsSaveAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := loadSettingsFrom(path)
	s.Volume = 0.37
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Fatal("left the .part file behind")
	}
	if got := loadSettingsFrom(path).Volume; got != 0.37 {
		t.Fatalf("volume read back as %v", got)
	}
}

// A settings.json written halfway, as by a crash, is kept aside as
// settings.json.bad, so saving the defaults over it loses nothing for good.
func TestSettingsHalfWrittenKeptAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	half := []byte(`{"volume": 0.37, "downloadDir": "D:\Mu`)
	if err := os.WriteFile(path, half, 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFrom(path)
	if s.Volume != defaultSettings().Volume {
		t.Fatalf("volume %v, not the default", s.Volume)
	}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path + ".bad")
	if err != nil || string(b) != string(half) {
		t.Fatalf("the broken file was not kept aside: %q, %v", b, err)
	}
}

// A file being read as it is written over is still written, once the reader
// lets go: on Windows the rename over a file open elsewhere fails at first
// (#320), as when the week report reads the ledger while a play is kept.
func TestWriteAtomicWhileRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "week.json")
	if err := writeFileAtomic(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(30 * time.Millisecond)
		f.Close()
	}()
	if err := writeFileAtomic(path, []byte("new"), 0o600); err != nil {
		t.Fatalf("written over while read: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("reads %q", b)
	}
}
