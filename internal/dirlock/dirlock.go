// Package dirlock: a lock that is a directory, which every machine sharing the disk sees ( `mkdir` is atomic on NFS and
// Lustre, where `flock` may only be local ). Who holds it says so in it, and says it is still there by the date of that
// file; one whose process is gone, or that has said nothing for a while, is taken over -- moved aside first, so that of
// two that see it so, one takes it, and one taken anew meanwhile is given back.
package dirlock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/queue"
)

const (
	Beat  = 10 * time.Second // how often who holds it says it is still there
	Stale = 60 * time.Second // past this with nothing said, seen from another machine, it is not
)

// Holder: who holds a lock, as it says in it
type Holder struct {
	V           int     `json:"v"`
	What        string  `json:"what,omitempty"`
	Fingerprint string  `json:"fingerprint,omitempty"`
	Host        string  `json:"host"`
	Pid         int     `json:"pid"`
	Since       any     `json:"since"` // when that process started
	Started     float64 `json:"started"`
}

// Me: this process, holding it for `what`
func Me(what, fingerprint string) Holder {
	pid := os.Getpid()
	return Holder{V: 1, What: what, Fingerprint: fingerprint, Host: queue.Host(), Pid: pid, Since: kit.Started(pid), Started: kit.Seconds(time.Now())}
}

// How: how to wait for a lock
type How struct {
	Owner string            // the file that says who holds it, in the lock ( "intent.json" )
	Wait  time.Duration     // how long to wait for it at most; 0: as long as it takes
	Stale time.Duration     // past this with nothing said, it is nobody's ( Stale )
	Stop  <-chan struct{}   // waiting given up when it closes
	Waits func(held Holder) // said once, when it is held by another
}

var (
	ErrBusy    = errors.New("held by another")
	ErrStopped = errors.New("stopped while it waited")
)

// Take: the lock, waited for -> what lets go of it, and whether it was held by another meanwhile ( what it guards is to
// be looked at again )
func Take(path string, me Holder, how How) (release func(), waited bool, err error) {
	if how.Owner == "" {
		how.Owner = "intent.json"
	}
	if how.Stale == 0 {
		how.Stale = Stale
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false, err
	}
	until := time.Now().Add(how.Wait)
	for {
		err := os.Mkdir(path, 0o755)
		if err == nil {
			break
		}
		if os.IsNotExist(err) { // what holds it was taken away meanwhile ( an allocation's directory ): made again
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return nil, waited, err
			}
			continue
		}
		if !os.IsExist(err) {
			return nil, waited, err
		}
		seen, held, stale := look(path, how)
		if seen == nil { // let go of between the two: taken again at once
			continue
		}
		if stale {
			breakAside(path, how, seen)
			continue
		}
		if !waited {
			waited = true
			if how.Waits != nil {
				how.Waits(held)
			}
		}
		if how.Wait > 0 && time.Now().After(until) {
			return nil, waited, ErrBusy
		}
		select {
		case <-how.Stop:
			return nil, waited, ErrStopped
		case <-time.After(200 * time.Millisecond):
		}
	}
	owner := filepath.Join(path, how.Owner)
	mine, _ := json.Marshal(me)
	_ = kit.WriteRecord(owner, me)
	done := make(chan struct{})
	go func() { // still held: said for who looks from another machine
		for {
			select {
			case <-done:
				return
			case <-time.After(Beat):
				now := time.Now()
				_ = os.Chtimes(owner, now, now)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			letGo(path, how, mine)
		})
	}, waited, nil
}

// seen: what a lock said when it was looked at, to know it again
type seen struct {
	said []byte
	at   time.Time
}

// look: a lock as it is -> what it said ( nil when it is gone ), who holds it, and whether that one is gone
func look(path string, how How) (*seen, Holder, bool) {
	var held Holder
	said, _ := os.ReadFile(filepath.Join(path, how.Owner))
	_ = json.Unmarshal(said, &held)
	st, err := os.Stat(filepath.Join(path, how.Owner))
	if err != nil {
		if st, err = os.Stat(path); err != nil {
			return nil, held, false
		}
	}
	s := &seen{said, st.ModTime()}
	return s, held, gone(held, st.ModTime(), how)
}

func gone(held Holder, at time.Time, how How) bool {
	if held.Host == queue.Host() && held.Pid != 0 { // this machine's: it can say
		return held.Since == nil || fmt.Sprint(kit.Started(held.Pid)) != fmt.Sprint(held.Since)
	}
	return time.Since(at) > how.Stale // another machine's, or not said yet: its date
}

// breakAside: a lock that is nobody's, removed -- by one at a time ( its own lock, `.break`, held for the moment it
// takes ), and only if it is still the one judged so
func breakAside(path string, how How, was *seen) {
	breaker := path + ".break"
	if os.Mkdir(breaker, 0o755) != nil {
		if st, err := os.Stat(breaker); err == nil && time.Since(st.ModTime()) > breakStale {
			_ = os.Remove(breaker) // one that died while it broke it
		}
		return
	}
	defer os.Remove(breaker)
	now, _, stale := look(path, how)
	if now == nil || !stale || !bytes.Equal(now.said, was.said) {
		return // gone, or taken anew meanwhile
	}
	aside := fmt.Sprintf("%s.%s.broken", path, kit.RandomID())
	if os.Rename(path, aside) == nil {
		_ = os.RemoveAll(aside)
	}
}

const breakStale = 10 * time.Second // breaking a lock takes a moment: one older than this was left

// letGo: the lock removed, if it is still this one's -- one taken over meanwhile ( this process said nothing for too
// long ) is the other's now
func letGo(path string, how How, mine []byte) {
	said, _ := os.ReadFile(filepath.Join(path, how.Owner))
	var a, b Holder
	if json.Unmarshal(said, &a) != nil || json.Unmarshal(mine, &b) != nil || a.Host != b.Host || a.Pid != b.Pid || a.Started != b.Started {
		return
	}
	aside := fmt.Sprintf("%s.%s.released", path, kit.RandomID())
	if moveAway(path, aside) == nil {
		_ = os.RemoveAll(aside)
	}
}

const lookedAt = 5 * time.Second // far more than a look at who holds a lock takes

// moveAway: `path` renamed to `aside`. Windows refuses while a file in it is open, as by who waits for the lock and
// looks at who holds it: tried again, or the lock would stay, held by a process that lives.
func moveAway(path, aside string) error {
	until := time.Now().Add(lookedAt)
	for {
		err := os.Rename(path, aside)
		if err == nil || os.IsNotExist(err) || time.Now().After(until) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Held: whether a lock is there, and not left by a process that is gone
func Held(path string, how How) bool {
	if how.Owner == "" {
		how.Owner = "intent.json"
	}
	if how.Stale == 0 {
		how.Stale = Stale
	}
	s, _, stale := look(path, how)
	return s != nil && !stale
}

// Break: a lock removed if it is nobody's -> whether it is gone
func Break(path string, how How) bool {
	if how.Owner == "" {
		how.Owner = "intent.json"
	}
	if how.Stale == 0 {
		how.Stale = Stale
	}
	if s, _, stale := look(path, how); s != nil && stale {
		breakAside(path, how, s)
	}
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

// Why: why a lock is nobody's -- "" when it is not there, or may be held
func Why(path string, how How) string {
	if how.Owner == "" {
		how.Owner = "intent.json"
	}
	if how.Stale == 0 {
		how.Stale = Stale
	}
	s, held, stale := look(path, how)
	switch {
	case s == nil || !stale:
		return ""
	case held.Host == queue.Host() && held.Pid != 0:
		return fmt.Sprintf("its process ( %d ) is gone", held.Pid)
	}
	return fmt.Sprintf("nothing said for %s", time.Since(s.at).Round(time.Second))
}

// Around: `f` done holding `<path>.lock` -- a file read, changed and written again by one process at a time
func Around(path string, f func() error) error {
	release, _, err := Take(path+".lock", Me("a change of "+filepath.Base(path), ""), How{Wait: 10 * time.Second})
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	defer release()
	return f()
}
