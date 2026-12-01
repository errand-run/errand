package data

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/caches"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/system"
)

const tries = 3 // a source that changes while it is copied is copied again; past that many times, it fails

// Transfer is what is under way for an address, written down: seen by whoever looks, taken up again by an agent
// that starts after the one that held it went.
type Transfer struct {
	Address string          `json:"address"`
	SHA256  string          `json:"sha256,omitempty"` // what is copied, once known
	Name    string          `json:"name,omitempty"`
	Size    int64           `json:"size"`
	Done    int64           `json:"done"` // what arrived
	Route   *reach.HostSpec `json:"route,omitempty"`
	Via     string          `json:"via,omitempty"` // "direct", or who passes it on
	Host    string          `json:"host"`
	PID     int             `json:"pid"`
	Started float64         `json:"started"`
	State   string          `json:"state"` // copying | waiting ( for a way to its source ) | failed
	Error   string          `json:"error,omitempty"`
}

func transferPath(a Address) string { return workDir("transfers", a.Key()+".json") }

// Transfers: what is under way on this file system
func Transfers() []Transfer {
	var out []Transfer
	files, _ := filepath.Glob(workDir("transfers", "*.json"))
	for _, f := range files {
		var t Transfer
		if data, err := os.ReadFile(f); err == nil && kit.JsonUnmarshal(data, &t) == nil && t.Address != "" {
			out = append(out, t)
		}
	}
	return out
}

// lockAddress: one transfer of an address at a time on a file system, whichever machine sees it -- a directory made
// by `mkdir` ( atomic on NFS and Lustre ), touched while it is held; one left by an agent that went is taken over
func lockAddress(a Address, stop <-chan struct{}) (func(), error) {
	dir := workDir("locks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	lock := filepath.Join(dir, a.Key())
	for {
		err := os.Mkdir(lock, 0o755)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return nil, err
		}
		if st, serr := os.Stat(lock); serr == nil && time.Since(st.ModTime()) > lockStale {
			_ = os.Remove(lock)
			continue
		}
		select {
		case <-stop:
			return nil, errStopped
		case <-time.After(300 * time.Millisecond):
		}
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(20 * time.Second):
				now := time.Now()
				_ = os.Chtimes(lock, now, now)
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done); _ = os.Remove(lock) }) }, nil
}

var errStopped = errors.New("stopped")

// ChangedError: a source that kept changing while it was copied.
type ChangedError struct {
	Address string
	Keys    []string
}

func (e *ChangedError) Error() string {
	what := strings.Join(e.Keys, ", ")
	if what == "" {
		what = "it"
	}
	return fmt.Sprintf("%s: %s changed while it was copied, %d times running -- nothing is locked at the source: copy it once it is still", e.Address, what, tries)
}

// copyFrom: what `src` holds at the address, into this file system's copies -> the manifest copied, the copy's path.
// A file that arrived is not sent again; one cut on its way goes on from where its hash was last written down. A file
// the source's agent saw change while it was read, or whose hash is not the one said, is read again, with what the
// address holds then: three tries, then a failure that names it. `t` is the record kept while it goes.
func copyFrom(a Address, src Protocol, sha string, t *Transfer, progress func(*Transfer), stop <-chan struct{}) (*Manifest, string, error) {
	prev := known(a)
	var changed []string
	for try := 1; try <= tries; try++ {
		m, err := src.Look(true)
		if err != nil {
			return nil, "", err
		}
		if sha != "" && m.SHA256 != sha {
			return m, "", fmt.Errorf("%s: its sha256 is %s, not %s as asked", a.Raw, m.SHA256, sha)
		}
		t.SHA256, t.Name, t.Size, t.Done = m.SHA256, m.Name, m.Size, 0
		if p := haveCopy(m.SHA256, m.Name); p != "" {
			return m, p, nil
		}
		changed = nil
		for _, f := range m.Files {
			select {
			case <-stop:
				return m, "", errStopped
			default:
			}
			if kit.IsFile(whole(f.SHA256)) || reuse(prev, f) {
				t.Done += f.Size
				progress(t)
				continue
			}
			p, err := openPart(f.SHA256)
			if err != nil {
				return m, "", err
			}
			base := t.Done // ( the files before this one )
			t.Done = base + p.off
			stable, err := src.Read(f, p.off, func(b []byte) error {
				if err := p.write(b); err != nil {
					return err
				}
				t.Done = base + p.off
				progress(t)
				return nil
			})
			if err != nil {
				p.keep() // a cut: what came is kept, and taken up again
				return m, "", err
			}
			t.Done = base + f.Size
			if !stable {
				p.drop()
				changed = append(changed, keyOrName(f, m))
				continue
			}
			if err := p.finish(); err != nil {
				if errors.Is(err, errNotIt) { // read whole, and not what was said: it changed on the way
					changed = append(changed, keyOrName(f, m))
					continue
				}
				return m, "", err
			}
			progress(t)
		}
		if len(changed) == 0 {
			path, err := layOut(m)
			return m, path, err
		}
	}
	return nil, "", &ChangedError{Address: a.Raw, Keys: changed}
}

func keyOrName(f FileEntry, m *Manifest) string {
	if f.Key == "" {
		return m.Name
	}
	return f.Key
}

// reuse: a file of the address's last copy, which did not change -- taken from it, not sent again
func reuse(prev *Known, f FileEntry) bool {
	if prev == nil {
		return false
	}
	at := haveCopy(prev.SHA256, prev.Name)
	if at == "" {
		return false
	}
	for _, o := range prev.Files {
		if o.SHA256 != f.SHA256 {
			continue
		}
		from := at
		if o.Key != "" {
			from = filepath.Join(at, filepath.FromSlash(o.Key))
		}
		_ = os.MkdirAll(workDir("files"), 0o755)
		if os.Link(from, whole(f.SHA256)) == nil || copyFile(from, whole(f.SHA256)) == nil {
			return true
		}
	}
	return false
}

// writeTransfer: the record of what is under way, said at most every second
type recorder struct {
	a    Address
	last time.Time
	mu   sync.Mutex
	tell func(*Transfer)
}

func (r *recorder) note(t *Transfer, force bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !force && time.Since(r.last) < time.Second {
		return
	}
	r.last = time.Now()
	t.Host, t.PID = system.Hostname(), os.Getpid()
	_ = os.MkdirAll(filepath.Dir(transferPath(r.a)), 0o755)
	_ = kit.WriteRecord(transferPath(r.a), t)
	if r.tell != nil {
		r.tell(t)
	}
}

func (r *recorder) done() { _ = os.Remove(transferPath(r.a)) }

// Said: a transfer in words
func (t Transfer) Said() string {
	line := t.Address
	if t.Size > 0 {
		line += fmt.Sprintf(": %s of %s", caches.Human(float64(t.Done)), caches.Human(float64(t.Size)))
	}
	switch t.State {
	case "waiting":
		line += " -- waiting for a way to its source"
	case "failed":
		line += " -- " + t.Error
	}
	if t.Via != "" && t.Via != "direct" {
		line += " ( through " + t.Via + " )"
	}
	return line
}
