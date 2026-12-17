package filesync

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"golang.org/x/text/unicode/norm"

	"github.com/errand-run/errand/internal/kit"
)

// scanTree: what `root` holds, minus what `sel` excludes. A file's hash is taken from `cache` while its size and
// mtime have not changed, computed otherwise -- or left out, without `hashing` ( sync.scan ).
func scanTree(root string, sel *Selection, cache map[string]entry, hashing bool) (*manifest, error) {
	w := &treeWalk{root: root, sel: sel, cache: cache, hashing: hashing, out: newManifest(), reading: make(chan struct{}, runtime.NumCPU())}
	w.spawn(treeDir{})
	w.all.Wait()
	sort.Strings(w.out.live)
	return w.out, w.err
}

// treeWalk: a walk of a tree, its directories read several at a time: every command and every end of a run does one
type treeWalk struct {
	root    string
	sel     *Selection
	cache   map[string]entry
	hashing bool

	reading chan struct{} // a slot per directory being read
	all     sync.WaitGroup

	mu  sync.Mutex // for what follows
	out *manifest
	err error
}

// treeDir: a directory of the tree, its path by its key and by the names on disk, each ended by a / ( "": the root )
type treeDir struct{ key, real string }

// dirHolds: what one directory holds, its subdirectories not walked yet
type dirHolds struct {
	entries map[string]entry
	real    map[string]string
	live    []string
	dirs    []treeDir
}

func (w *treeWalk) spawn(d treeDir) {
	w.all.Add(1)
	go func() {
		defer w.all.Done()
		w.reading <- struct{}{}
		held, tagged, err := w.read(d)
		<-w.reading
		w.keep(d, held, tagged, err)
		if err == nil && !tagged { // ( after what holds them is kept: a tagged one takes itself out )
			for _, sub := range held.dirs {
				w.spawn(sub)
			}
		}
	}()
}

// keep: what a directory holds, into the manifest
func (w *treeWalk) keep(d treeDir, held dirHolds, tagged bool, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil {
		if w.err == nil {
			w.err = err
		}
		return
	}
	if tagged { // a cache's directory ( ADR 0019 ): the side's own, as a build zone
		key := strings.TrimSuffix(d.key, "/")
		delete(w.out.entries, key)
		delete(w.out.real, key)
		w.out.tagged[key] = true
		return
	}
	for k, e := range held.entries {
		w.out.entries[k] = e
	}
	for k, r := range held.real {
		w.out.real[k] = r
	}
	w.out.live = append(w.out.live, held.live...)
}

// read: one directory -> what it holds, or that it is tagged as a cache
func (w *treeWalk) read(d treeDir) (held dirHolds, tagged bool, err error) {
	dir := filepath.Join(w.root, filepath.FromSlash(d.real))
	listed, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return held, false, nil // gone since it was listed, or closed to us
	}
	if d.key != "" {
		for _, e := range listed {
			if e.Name() == cachedirTag && cacheTagged(dir) {
				return held, true, nil
			}
		}
	}
	held = dirHolds{entries: map[string]entry{}, real: map[string]string{}}
	for _, e := range listed {
		name := norm.NFC.String(e.Name())
		key, real := d.key+name, d.real+e.Name()
		if leftOut(w.sel, key, name) {
			if isLive(w.sel, key, name) {
				held.live = append(held.live, real)
			}
			continue
		}
		if w.sel.onlyCache && !e.IsDir() {
			if _, in := w.sel.cached(key); !in {
				continue
			}
		}
		if _, dup := held.entries[key]; dup {
			was := key
			if r, ok := held.real[key]; ok {
				was = r
			}
			return held, false, fmt.Errorf("%q and %q are one name once normalized: rename one of them", real, was)
		}
		found, ok := w.entryOf(filepath.Join(dir, e.Name()), key, name)
		if !ok {
			continue
		}
		held.entries[key] = found
		if real != key {
			held.real[key] = real
		}
		if found.kind == "d" {
			held.dirs = append(held.dirs, treeDir{key + "/", real + "/"})
		}
	}
	return held, false, nil
}

// entryOf: what is at a path; false for what is gone, and for what is no part of a project ( sockets, fifos, devices )
func (w *treeWalk) entryOf(path, key, name string) (entry, bool) {
	stat := os.Lstat
	if w.sel.followLinks {
		stat = os.Stat
	}
	st, err := stat(path)
	if err != nil {
		return entry{}, false // gone since listed, or a link to nothing that is followed
	}
	if st.Mode()&os.ModeSymlink != 0 {
		if z, ok := w.sel.zoneOf(key, name); ok && z.Kind == "cache" && kit.IsDir(path) {
			// a cache zone that places share ( ADR 0046 ): its directory, as if it were here
			if target, err := os.Stat(path); err == nil {
				st = target
			}
		}
	}
	mode := st.Mode()
	switch {
	case mode&os.ModeSymlink != 0:
		return entry{kind: "l", target: linkTarget(path)}, true
	case mode.IsDir():
		return entry{kind: "d"}, true
	case mode.IsRegular():
		e := entry{kind: "f", size: st.Size(), mtimeNs: st.ModTime().UnixNano(), exe: mode&0o100 != 0}
		if prev, ok := w.cache[key]; ok && prev.kind == "f" && prev.size == e.size && sameTime(prev.mtimeNs, e.mtimeNs) {
			e.digest = prev.digest
		}
		if w.hashing && e.digest == "" {
			e.digest, _ = hashFile(path)
		}
		return e, true
	}
	return entry{}, false
}
