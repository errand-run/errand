package dirlock

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

// What a run uses ( an environment, an overlay, an image ) is said beside it, for as long as it runs: `<it>.inuse/`, one
// file per user, which says it is still there as a lock does. What tidies leaves what is in use; the date of that
// directory is when it was last taken.

func usesDir(target string) string { return filepath.Clean(target) + ".inuse" }

// Use: `target` said in use by this process, until what is returned is called
func Use(target, why string) func() {
	dir := usesDir(target)
	if os.MkdirAll(dir, 0o755) != nil {
		return func() {}
	}
	me := Me(why, "")
	file := filepath.Join(dir, fmt.Sprintf("%s-%d-%s.json", me.Host, me.Pid, kit.RandomID()[:8]))
	if kit.WriteRecord(file, me) != nil {
		return func() {}
	}
	now := time.Now()
	_ = os.Chtimes(dir, now, now) // ( taken now, whatever the system says of a directory whose entries change )
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(Beat):
				now := time.Now()
				_ = os.Chtimes(file, now, now)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			_ = os.Remove(file)
			now := time.Now()
			_ = os.Chtimes(dir, now, now)
		})
	}
}

// InUse: whether a run uses `target` now -- the marks of users that are gone are removed on the way
func InUse(target string) bool {
	dir := usesDir(target)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	busy := false
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		var held Holder
		data, _ := os.ReadFile(path)
		_ = json.Unmarshal(data, &held)
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		if gone(held, st.ModTime(), How{Stale: Stale}) {
			_ = os.Remove(path)
			continue
		}
		busy = true
	}
	return busy
}

// LastUsed: when a run last took `target` or let go of it; zero when none ever said
func LastUsed(target string) time.Time {
	if st, err := os.Stat(usesDir(target)); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

// Forget: the marks beside `target` removed, once it is gone
func Forget(target string) { _ = os.RemoveAll(usesDir(target)) }
