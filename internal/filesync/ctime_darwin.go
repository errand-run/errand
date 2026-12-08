package filesync

import (
	"os"
	"syscall"
	"time"
)

// changedAt: when a file was last changed, its contents or what is said of it -- made, moved there: a copy that kept
// its old date ( `cp -p`, `tar x` ) is still seen as new
func changedAt(st os.FileInfo) time.Time {
	t := st.ModTime()
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		if c := time.Unix(s.Ctimespec.Sec, s.Ctimespec.Nsec); c.After(t) {
			return c
		}
	}
	return t
}
