package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// writeFileAtomic writes b to path through a file beside it, renamed over
// path once it is whole, so a crash or a power cut halfway through leaves
// the old file, never half of the new one.
func writeFileAtomic(path string, b []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	part := path + ".part"
	if err := os.WriteFile(part, b, perm); err != nil {
		os.Remove(part)
		return err
	}
	if err := renameRetrying(part, path); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

// renameRetrying renames from over to. On Windows a file open elsewhere,
// being read, cannot be replaced until it is let go, so for half a second
// it tries again, waiting longer each time (#320).
func renameRetrying(from, to string) error {
	err := os.Rename(from, to)
	for wait := time.Millisecond; err != nil && renameBusy(err) && wait < 512*time.Millisecond; wait *= 2 {
		time.Sleep(wait)
		err = os.Rename(from, to)
	}
	return err
}

// renameBusy is whether a rename failed only for another handle on the file:
// access denied or a sharing violation, on Windows.
func renameBusy(err error) bool {
	const sharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	return runtime.GOOS == "windows" && (errors.Is(err, fs.ErrPermission) || errors.Is(err, sharingViolation))
}
