package system

import (
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// WriteWhole: `data` at `path`, whole or not at all -- written beside it under a name of its own and renamed. The name
// is this writer's alone: two processes that write the same file at once ( two pushes of one project, two runs reading
// one declaration ) each rename their own, and the last one wins, never "no such file".
func WriteWhole(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.part")
	if err != nil {
		return err
	}
	part := f.Name()
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Chmod(part, perm)
	}
	if err == nil {
		err = renameOver(part, path)
	}
	if err != nil {
		_ = os.Remove(part)
	}
	return err
}

// renameOver: `from` put in place of `to`. On Windows a file another writer is putting in place at that moment cannot be
// replaced ( "Access is denied" ): tried again, for a second at most -- what the other one does lasts a few milliseconds.
func renameOver(from, to string) error {
	err := os.Rename(from, to)
	for wait, until := time.Millisecond, time.Now().Add(time.Second); err != nil && runtime.GOOS == "windows" && time.Now().Before(until); wait = min(2*wait, 50*time.Millisecond) {
		if _, gone := os.Stat(from); gone != nil {
			return err // ( nothing left to put in place: not a matter of waiting )
		}
		time.Sleep(wait)
		err = os.Rename(from, to)
	}
	return err
}

// TryLockAWhile: the file locked, if nobody holds it for longer than a moment -- whoever only looks whether it is held
// ( a probe that takes it and lets go at once ) is no reason to give up
func TryLockAWhile(f *os.File) error {
	err := TryLock(f)
	for until := time.Now().Add(300 * time.Millisecond); err != nil && time.Now().Before(until); err = TryLock(f) {
		time.Sleep(20 * time.Millisecond)
	}
	return err
}
