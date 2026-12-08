//go:build !linux && !darwin

package filesync

import (
	"os"
	"time"
)

// changedAt: when a file was last changed -- its date, where the system says nothing else
func changedAt(st os.FileInfo) time.Time { return st.ModTime() }
