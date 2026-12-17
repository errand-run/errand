package filesync

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

// A run of this machine in a place ( ADR 0046 ). The place is made the files of a snapshot straight from the disk, cloned
// where it can, and not through an agent: nothing crosses. What a push would leave behind is here, live: a directory the
// project excludes, a cache zone, the repository are links to the project's own. What a run makes under such a name, where the
// project had nothing to link, is the project's once the run ends ( `takeUnlinked` ).

// Laid is what it took to make a place the files of a launch
type Laid struct {
	Copied, Removed int
	Bytes           int64
}

// LayPlace: the place `root` ( TakePlace ) made the files of `from`, and linked to what of the project they leave out
func LayPlace(from *Snapshot, root string, sel *Selection) (out Laid, err error) {
	err = guarded(func() {
		unlock := lockCopy(root)
		defer unlock()
		saveSelection(root, sel)
		alone := *sel
		alone.noCache = true
		var linked []string
		out, linked = layFiles(from, root, &alone)
		must(linkLive(from.Live, root, from.live, linked))
	})
	return out, err
}

// layFiles: the files of a snapshot laid -> what it took, and what the place has under the names that are live
func layFiles(from *Snapshot, root string, sel *Selection) (out Laid, live []string) {
	trusted := filepath.Join(root, trustedName)
	known := withWrites(root, loadManifest(trusted))
	if known == nil {
		known = newManifest()
	}
	want := from.Hashed()
	found := scanOr(root, sel, nil, false)
	written := newManifest()
	written.owns = true
	for k, r := range want.real {
		written.real[k] = r
	}
	out.Removed = dropOthers(root, want, found)
	changed := out.Removed > 0 || len(known.entries) != len(want.entries) || kit.Lexists(filepath.Join(root, writesName))
	var copies []string
	for _, k := range inOrder(want.entries) { // a directory before what it holds
		e, at := want.entries[k], filepath.Join(root, filepath.FromSlash(want.onDisk(k)))
		now, there := found.entries[k]
		if there && now.kind != e.kind { // ( a link to what was live and is copied now: never written through )
			must(os.RemoveAll(at))
			there = false
		}
		switch {
		case e.kind == "f" && there && asLaid(known.entries[k], now, e):
			written.entries[k] = known.entries[k]
			continue
		case e.kind == "f":
			copies = append(copies, k)
			continue
		case there && now.target == e.target:
		case e.kind == "d":
			changed = true
			must(os.MkdirAll(at, 0o755))
		default:
			changed = true
			must(os.RemoveAll(at))
			must(os.Symlink(filepath.FromSlash(e.target), at))
		}
		written.entries[k] = e
	}
	var mu sync.Mutex
	each(copies, copyWorkers, func(k string) {
		e := layFile(filepath.Join(from.holder(k), from.files.onDisk(k)), filepath.Join(root, filepath.FromSlash(want.onDisk(k))), want.entries[k])
		mu.Lock()
		defer mu.Unlock()
		written.entries[k] = e
		out.Copied++
		out.Bytes += e.size
	})
	if changed || out.Copied > 0 { // ( else the place's list says it already )
		must(saveManifest(trusted, written))
		_ = os.Remove(filepath.Join(root, writesName))
	}
	return out, found.live
}

// asLaid: whether a file of the place is still the one laid there, and laid from this version of it
func asLaid(known, now, want entry) bool {
	return known.kind == "f" && now.kind == "f" && known.size == now.size && sameTime(known.mtimeNs, now.mtimeNs) && known.exe == now.exe &&
		known.exe == want.exe && known.digest != "" && known.digest == want.digest
}

// layFile: one file laid, dated when it arrives ( `arrived` ): what was built from its previous version is older
func layFile(from, to string, e entry) entry {
	must(os.MkdirAll(filepath.Dir(to), 0o755))
	must(copyFile(from, to))
	e = arrived(e)
	at := time.Unix(0, e.mtimeNs)
	must(os.Chtimes(to, at, at))
	if st, err := os.Stat(to); err == nil { // ( as the disk keeps it )
		e.mtimeNs = st.ModTime().UnixNano()
	}
	return e
}

// dropOthers: what the place holds that the launch has not -- what a run before left there -- removed, the deepest first
func dropOthers(root string, want, found *manifest) int {
	var others []string
	for k := range found.entries {
		if _, ok := want.entries[k]; !ok {
			others = append(others, k)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(others)))
	for _, k := range others {
		at := filepath.Join(root, filepath.FromSlash(found.onDisk(k)))
		if err := os.Remove(at); err != nil && found.entries[k].kind != "d" && !gone(at) { // ( a directory may hold a build )
			panic(err)
		}
	}
	return len(others)
}

// Hashed: the files of a snapshot, each with its hash, which its tag keeps: computed once for all the launches that take it
func (s *Snapshot) Hashed() *manifest {
	s.hashing.Lock()
	defer s.hashing.Unlock()
	var todo []string
	for k, e := range s.files.entries {
		if e.kind == "f" && e.digest == "" {
			todo = append(todo, k)
		}
	}
	if len(todo) == 0 {
		return s.files
	}
	var mu sync.Mutex
	digests := map[string]string{}
	each(todo, runtime.NumCPU(), func(k string) {
		d, err := hashFile(filepath.Join(s.holder(k), s.files.onDisk(k)))
		must(err)
		mu.Lock()
		digests[k] = d
		mu.Unlock()
	})
	for k, d := range digests {
		e := s.files.entries[k]
		e.digest = d
		s.files.entries[k] = e
	}
	_ = s.save() // ( without it, only computed again )
	return s.files
}

// each: `do` for every key, `workers` at a time; what one panics with is panicked here
func each(keys []string, workers int, do func(string)) {
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first any
		queue = make(chan string)
	)
	for i := 0; i < min(workers, len(keys)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range queue {
				func() {
					defer func() {
						if r := recover(); r != nil {
							mu.Lock()
							if first == nil {
								first = r
							}
							mu.Unlock()
						}
					}()
					do(k)
				}()
			}
		}()
	}
	for _, k := range keys {
		queue <- k
	}
	close(queue)
	wg.Wait()
	if first != nil {
		panic(first)
	}
}

// ── what is live ─────────────────────────────────────────────────────────────

// madeHere: of what errand takes for built where it runs, what a run of this machine uses as it is: an environment, installed
// packages. A build directory is not: a build knows the path of its sources, and a place has its own.
var madeHere = map[string]bool{".venv": true, "node_modules": true}

// isLive: whether a name a push leaves out is, in a place of this machine, a link to the project's own
func isLive(sel *Selection, key, name string) bool {
	if name == ".git" || madeHere[name] || strings.HasSuffix(name, ".egg-info") || strings.HasSuffix(name, ".so") {
		return true
	}
	if pattern, ok := sel.excl.match(key, name); ok {
		return !neverLive[pattern]
	}
	z, ok := sel.zoneOf(key, name)
	return ok && (z.Kind == "cache" || z.Kind == "back")
}

// neverLive: the patterns of `NotCopied` that are nobody's work: each place makes its own
var neverLive = map[string]bool{"__pycache__": true, "*.pyc": true, ".mypy_cache": true, ".pytest_cache": true, ".errand-work": true}

// leftOut: a name that is no part of what a place is made of
func leftOut(sel *Selection, key, name string) bool {
	return sel.skips(key, name) || strings.HasPrefix(name, CopyState) || isPart(name)
}

// linkLive: in the place, at the path of each thing of the project that is live, a link to it; of those there before, the links
// to what is there no more go
func linkLive(live, root string, now, before []string) error {
	wanted := map[string]bool{}
	for _, rel := range now {
		wanted[rel] = true
		if err := linkTo(filepath.Join(live, rel), filepath.Join(root, rel)); err != nil {
			return err
		}
	}
	for _, rel := range before {
		if !wanted[rel] {
			if err := unlink(filepath.Join(live, rel), filepath.Join(root, rel)); err != nil {
				return err
			}
		}
	}
	return nil
}

// unlink: the link `at`, if it leads to `live`, removed
func unlink(live, at string) error {
	if to, err := os.Readlink(at); err != nil || to != live {
		return nil
	}
	if err := os.Remove(at); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func linkTo(live, at string) error {
	if was, err := os.Readlink(at); err == nil && was == live {
		return nil
	}
	if err := os.RemoveAll(at); err != nil { // ( a link is removed, never what it leads to )
		return err
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return err
	}
	return os.Symlink(live, at)
}

// LinkAround: around the project in its place, what is around the project itself, live: a path that leaves the project ( `../data` )
// leads where it did. What goes with the project is there already, laid.
func LinkAround(root string) error {
	m := markOf(root)
	if m.Live == "" {
		return nil
	}
	laid := map[string]bool{m.Layout: true}
	for _, b := range m.Beside {
		laid[path.Join(m.Layout, filepath.ToSlash(b))] = true
	}
	holds := map[string]bool{"": true} // the directories of the place that are no link: what leads to what is laid
	for at := range laid {
		for d := path.Dir(at); d != "." && d != "/"; d = path.Dir(d) {
			holds[d] = true
		}
	}
	top, live := root, m.Live
	for range strings.Split(m.Layout, "/") {
		top, live = filepath.Dir(top), filepath.Dir(live)
	}
	for d := range holds {
		from := filepath.Join(live, filepath.FromSlash(d))
		listed, err := os.ReadDir(from)
		if err != nil { // ( a directory one may go through and not list )
			continue
		}
		here := map[string]bool{}
		for _, e := range listed {
			here[e.Name()] = true
			at := path.Join(d, e.Name())
			if laid[at] || holds[at] || e.Name() == placeMark {
				continue
			}
			if err := linkTo(filepath.Join(from, e.Name()), filepath.Join(top, filepath.FromSlash(at))); err != nil {
				return err
			}
		}
		linked, _ := os.ReadDir(filepath.Join(top, filepath.FromSlash(d)))
		for _, e := range linked {
			if !here[e.Name()] {
				if err := unlink(filepath.Join(from, e.Name()), filepath.Join(top, filepath.FromSlash(d), e.Name())); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// takeUnlinked: what a run made in its place under a name that is live ( `made`, by the walk of its end ), the project having had
// nothing there to link: moved into the project, which has it from then on as if it had run there. What the project has made
// there meanwhile is left, and the run's stays in the place until its next launch.
func takeUnlinked(live, root string, made []string) {
	for _, rel := range made {
		at, to := filepath.Join(root, rel), filepath.Join(live, rel)
		if st, err := os.Lstat(at); err != nil || st.Mode()&os.ModeSymlink != 0 || kit.Lexists(to) {
			continue
		}
		if os.MkdirAll(filepath.Dir(to), 0o755) == nil {
			_ = moveAside(at, to)
		}
	}
}
