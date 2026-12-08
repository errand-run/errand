//go:build darwin

package filesync

import "golang.org/x/sys/unix"

// cloneFile: `to` made a clone of `from`, sharing its blocks ( APFS ); false where the disk cannot
func cloneFile(from, to string) bool {
	return unix.Clonefile(from, to, unix.CLONE_NOFOLLOW) == nil
}
