//go:build linux

package filesync

import (
	"os"

	"golang.org/x/sys/unix"
)

// cloneFile: `to` made a clone of `from`, sharing its blocks ( xfs, btrfs ); false where the disk cannot
func cloneFile(from, to string) bool {
	in, err := os.Open(from)
	if err != nil {
		return false
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	err = unix.IoctlFileClone(int(out.Fd()), int(in.Fd()))
	out.Close()
	if err != nil {
		_ = os.Remove(to)
		return false
	}
	return true
}
