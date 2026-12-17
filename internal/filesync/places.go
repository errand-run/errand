package filesync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/dirlock"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/system"
)

// Places ( ADR 0046 ). A run runs in a place of its own: a real copy of the sources of its launch, writable, at a path of
// its own. A push goes straight into a free place, and sends only what differs from what that place holds; a new place is
// first filled over there from the most recent one. The runs of one launch share its place while they wait, nobody writing
// in it; when one starts while others of the launch still wait, it gets a place of its own, filled from the launch's. A
// freed place is taken again by the next push, and keeps its path: a build in it stays incremental.
//
// On the disk, in errand's directory of the machine:
//
//	places/<key>/<n>/<layout>   a place: the project at <layout>, its neighbours ( `also` ) beside it, as here, and nothing else
//	places/<key>/<n>/.errand-place   which place it is, for whoever only has the project's path
//	places/<key>/<n>.holds/<id>      who holds it: a launch on its way, a run waiting or running
//	places/<key>/<n>.json            when it was last pushed to
//	places/<key>/shared/             what every place of the project shares, live: errand-outputs, the cache zones
//
// `key` names the project as the machine that pushes it knows it; `layout`, the project's path from the common ancestor
// of it and its neighbours ( `errand`, `Projects/errand` ), so that `../../x` resolves inside the place.

const (
	PlacesName  = "places"
	placeMark   = project.PlaceMark
	placeShared = project.PlaceShared
	holdsSuffix = ".holds"
	placeGrace  = 10 * time.Minute // a launch's hold: from its push to the launch of its runs
	copyWorkers = 32
)

// PlacesRoot: where the places of this machine are
func PlacesRoot() string { return filepath.Join(kit.LocalCache(), PlacesName) }

// PlaceKey: how a project is named among the places of a machine -- its name, and a hash of where it comes from. With
// neighbours, other places than those that did not keep which they had ( before ADR 0056 )
func PlaceKey(machine, root, layout string, beside []string) string {
	from := machine + "\x00" + root + "\x00" + layout
	if len(beside) > 0 {
		from += "\x00beside"
	}
	sum := sha256.Sum256([]byte(from))
	base := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == ' ' {
			return '-'
		}
		return r
	}, filepath.Base(root))
	return base + "-" + hex.EncodeToString(sum[:])[:10]
}

// PlaceLayout: the project's path in a place -- from the common ancestor of it and its neighbours ( `also`, relative to
// it ), and at least its own name
func PlaceLayout(root string, also []string) string {
	up := 1
	for _, a := range also {
		n := 0
		for _, part := range strings.Split(filepath.ToSlash(filepath.Clean(a)), "/") {
			if part != ".." {
				break
			}
			n++
		}
		if n > up {
			up = n
		}
	}
	parts := strings.Split(strings.Trim(filepath.ToSlash(root), "/"), "/")
	if up > len(parts) {
		up = len(parts)
	}
	return strings.Join(parts[len(parts)-up:], "/")
}

// PlaceAsk: what a push asks of the machine it goes to
type PlaceAsk struct {
	Key     string   `json:"key"`
	Layout  string   `json:"layout"`
	Beside  []string `json:"beside,omitempty"`  // the neighbours pushed with it, from the project: what the place holds of others goes
	ID      string   `json:"id"`                // the launch's: its hold, until its runs hold the place
	Outputs string   `json:"outputs,omitempty"` // errand's outputs elsewhere than in the places ( a scratch disk )
	Zones   []string `json:"zones,omitempty"`   // the cache zones that name one path: shared by the places
	Live    string   `json:"live,omitempty"`    // a place of the machine the project is on: the project
}

type placeMeta struct {
	Key    string  `json:"key"`
	N      int     `json:"n"`
	Layout string  `json:"layout"`
	Pushed float64 `json:"pushed,omitempty"` // seconds
	From   int     `json:"from,omitempty"`   // the place it was filled from
	// the neighbours it holds, from the project
	Beside []string `json:"beside,omitempty"`
	Live   string   `json:"live,omitempty"` // the project itself, when it is on this machine
}

// LiveOf: the project a place of this machine was laid from, "" when `root` is in none, or is the copy of another machine's
func LiveOf(root string) string { return project.LiveOf(root) }

// BesideOf: the directories laid out beside the project in its place, by their paths from its root
func BesideOf(root string) []string { return markOf(root).Beside }

func markOf(root string) placeMeta {
	keyDir, n, _, ok := placeOf(root)
	if !ok {
		return placeMeta{}
	}
	return metaOf(keyDir, n)
}

// placeHold: who holds a place
type placeHold struct {
	Kind    string  `json:"kind"` // launch | run
	Host    string  `json:"host"`
	Job     string  `json:"job,omitempty"` // a run's record among its agent's: ended once `exit` is there
	Began   float64 `json:"began"`
	Started bool    `json:"started,omitempty"`
}

func now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// placeOf: the place a project's path is in -> the directory of its key, its number, its layout; ok false when it is
// not in a place
func placeOf(root string) (keyDir string, n int, layout string, ok bool) {
	at := filepath.Clean(root)
	for i := 0; i < 12; i++ {
		var m placeMeta
		if data, err := os.ReadFile(filepath.Join(at, placeMark)); err == nil && json.Unmarshal(data, &m) == nil && m.Key != "" {
			return filepath.Dir(at), m.N, m.Layout, true
		}
		up := filepath.Dir(at)
		if up == at {
			break
		}
		at = up
	}
	return "", 0, "", false
}

// InPlace: whether a project's path is a place's
func InPlace(root string) bool { _, _, _, ok := placeOf(root); return ok }

// PlaceNumber: the number of the place a project's path is in, "" when it is not in one
func PlaceNumber(root string) string {
	if _, n, _, ok := placeOf(root); ok {
		return strconv.Itoa(n)
	}
	return ""
}

func lockPlaces(keyDir string) (func(), error) {
	release, _, err := dirlock.Take(filepath.Join(keyDir, ".lock"), dirlock.Me("places", ""), dirlock.How{Owner: lockOwner, Wait: 10 * time.Minute})
	return release, err
}

// numbers: the places of a key, by number
func numbers(keyDir string) []int {
	listed, _ := os.ReadDir(keyDir)
	var out []int
	for _, e := range listed {
		if n, err := strconv.Atoi(e.Name()); err == nil && e.IsDir() && n > 0 {
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

func holdsDir(keyDir string, n int) string { return filepath.Join(keyDir, strconv.Itoa(n)+holdsSuffix) }

func metaOf(keyDir string, n int) placeMeta {
	var m placeMeta
	if data, err := os.ReadFile(filepath.Join(keyDir, strconv.Itoa(n)+".json")); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

// holders: who holds a place, still, as far as can be told; the others' holds removed
func holders(keyDir string, n int) map[string]placeHold {
	dir := holdsDir(keyDir, n)
	listed, _ := os.ReadDir(dir)
	host := system.Hostname()
	out := map[string]placeHold{}
	for _, e := range listed {
		if isPart(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		var h placeHold
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		stale := json.Unmarshal(data, &h) != nil || h.Began == 0
		age := time.Since(time.Unix(0, int64(h.Began*1e9)))
		switch {
		case stale:
		case h.Kind == "launch":
			stale = age > placeGrace
		case h.Job != "" && kit.IsDir(h.Job): // a shared disk or this machine: its agent's record says whether it ended
			stale = kit.IsFile(filepath.Join(h.Job, "exit"))
		case h.Host == host:
			stale = true
		default:
			stale = age > 30*24*time.Hour
		}
		if stale {
			_ = os.Remove(path)
			continue
		}
		out[e.Name()] = h
	}
	return out
}

func hold(keyDir string, n int, id string, h placeHold) error {
	if err := os.MkdirAll(holdsDir(keyDir, n), 0o755); err != nil {
		return err
	}
	return writeJSONWhole(filepath.Join(holdsDir(keyDir, n), id), h)
}

// freePlace: the free place most recently pushed to, or a new number -> it, and whether it is new
func freePlace(keyDir string) (int, bool) {
	best, bestAt, last := 0, -1.0, 0
	for _, n := range numbers(keyDir) {
		last = n
		if len(holders(keyDir, n)) > 0 {
			continue
		}
		if at := metaOf(keyDir, n).Pushed; at > bestAt {
			best, bestAt = n, at
		}
	}
	if best > 0 {
		return best, false
	}
	return last + 1, true
}

// latestPlace: the place most recently pushed to, 0 when there is none
func latestPlace(keyDir string, but int) int {
	best, bestAt := 0, -1.0
	for _, n := range numbers(keyDir) {
		if n == but {
			continue
		}
		if at := metaOf(keyDir, n).Pushed; at > bestAt && kit.IsFile(filepath.Join(keyDir, strconv.Itoa(n), placeMark)) {
			best, bestAt = n, at
		}
	}
	return best
}

func writeMeta(keyDir string, m placeMeta) error {
	dir := filepath.Join(keyDir, strconv.Itoa(m.N))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeJSONWhole(filepath.Join(dir, placeMark), m); err != nil {
		return err
	}
	return writeJSONWhole(filepath.Join(keyDir, strconv.Itoa(m.N)+".json"), m)
}

// TakePlace: a place for a push, held by the launch `ask.ID` -> the project's path in it. A free one is taken, the most
// recently pushed to; else a new one, filled from the most recent place. What the places share is linked in it.
func TakePlace(ask PlaceAsk) (string, error) {
	if ask.Key == "" || ask.Layout == "" || ask.ID == "" || strings.Contains(ask.Key, "/") {
		return "", errors.New("a place asked for without its project")
	}
	keyDir := filepath.Join(PlacesRoot(), ask.Key)
	if err := os.MkdirAll(keyDir, 0o755); err != nil {
		return "", err
	}
	unlock, err := lockPlaces(keyDir)
	if err != nil {
		return "", err
	}
	n, fresh := freePlace(keyDir)
	from, meta := 0, placeMeta{}
	if fresh {
		from = latestPlace(keyDir, n)
	}
	err = hold(keyDir, n, ask.ID, placeHold{Kind: "launch", Host: system.Hostname(), Began: now()})
	if err == nil {
		meta = metaOf(keyDir, n)
		meta.Key, meta.N, meta.Layout, meta.Pushed, meta.Live = ask.Key, n, ask.Layout, now(), ask.Live
		if fresh {
			meta.From, meta.Beside = from, metaOf(keyDir, from).Beside
		}
		err = writeMeta(keyDir, meta)
	}
	unlock()
	if err != nil {
		return "", err
	}
	root := filepath.Join(keyDir, strconv.Itoa(n), filepath.FromSlash(ask.Layout))
	if fresh && from > 0 { // filled over there first: the push then sends only what differs
		if err := syncTree(filepath.Join(keyDir, strconv.Itoa(from)), filepath.Join(keyDir, strconv.Itoa(n))); err != nil {
			return "", fmt.Errorf("the place %d filled from %d: %w", n, from, err)
		}
	}
	// what the last push had beside the project and this one has not: a run would read it as it was then ( ADR 0056 )
	if err := dropBeside(filepath.Join(keyDir, strconv.Itoa(n)), ask.Layout, meta.Beside, ask.Beside); err != nil {
		return "", err
	}
	meta.Beside = ask.Beside
	if err := writeMeta(keyDir, meta); err != nil { // ( and its mark, which was copied over )
		return "", err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	if err := shareIn(keyDir, root, ask.Outputs, ask.Zones); err != nil {
		return "", err
	}
	return root, nil
}

// dropBeside: the neighbours a place held ( `was` ) that are not asked for any more, removed from it. Only what is beside the
// project in that place: neither the project, nor what holds it.
func dropBeside(place, layout string, was, asked []string) error {
	in := func(rel string) string { return path.Join(layout, filepath.ToSlash(rel)) }
	kept := map[string]bool{}
	for _, a := range asked {
		kept[in(a)] = true
	}
	for _, b := range was {
		at := in(b)
		if kept[at] || at == "." || !filepath.IsLocal(filepath.FromSlash(at)) || at == layout || strings.HasPrefix(layout, at+"/") || strings.HasPrefix(at, layout+"/") {
			continue
		}
		if err := os.RemoveAll(filepath.Join(place, filepath.FromSlash(at))); err != nil {
			return err
		}
	}
	return nil
}

// shareIn: what the places of a project share, linked in one of them -- errand's outputs, the cache zones. What a
// directory there held already is moved into what is shared, unless it is there already.
func shareIn(keyDir, root, outputs string, zones []string) error {
	shared := filepath.Join(keyDir, placeShared)
	if outputs == "" {
		outputs = filepath.Join(shared, "errand-outputs")
	}
	links := [][2]string{{"errand-outputs", outputs}}
	for _, z := range zones {
		z = strings.Trim(filepath.ToSlash(z), "/")
		if z == "" || strings.ContainsAny(z, "*?[") || strings.HasPrefix(z, "..") {
			continue
		}
		links = append(links, [2]string{z, filepath.Join(shared, "zones", filepath.FromSlash(z))})
	}
	for _, l := range links {
		at, target := filepath.Join(root, filepath.FromSlash(l[0])), l[1]
		if err := os.MkdirAll(target, 0o755); err != nil {
			return err
		}
		if was, err := os.Readlink(at); err == nil && was == target {
			continue
		}
		if st, err := os.Lstat(at); err == nil {
			if st.IsDir() {
				listed, _ := os.ReadDir(at)
				for _, e := range listed {
					if !kit.Lexists(filepath.Join(target, e.Name())) {
						_ = os.Rename(filepath.Join(at, e.Name()), filepath.Join(target, e.Name()))
					}
				}
				if err := os.RemoveAll(at); err != nil {
					return err
				}
			} else if err := os.Remove(at); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			return err
		}
		if err := os.Symlink(target, at); err != nil {
			return err
		}
	}
	return nil
}

// ReleasePlace: a launch's hold given back -- its runs hold the place now, or there are none
func ReleasePlace(root, id string) {
	if keyDir, n, _, ok := placeOf(root); ok && id != "" {
		_ = os.Remove(filepath.Join(holdsDir(keyDir, n), id))
	}
}

// WaitInPlace: a run of the launch whose place `root` is, held there while it waits
func WaitInPlace(root, id, job string) {
	if keyDir, n, _, ok := placeOf(root); ok {
		_ = hold(keyDir, n, id, placeHold{Kind: "run", Host: system.Hostname(), Job: job, Began: now()})
	}
}

// RunInPlace: a run starts -> the project's path it runs in. Alone in its launch's place, it runs there; with others
// holding it still ( runs waiting, a launch on its way ), it gets a place of its own, filled from that one.
func RunInPlace(root, id, job string) (string, error) {
	keyDir, n, layout, ok := placeOf(root)
	if !ok {
		return root, nil
	}
	unlock, err := lockPlaces(keyDir)
	if err != nil {
		return root, err
	}
	others := holders(keyDir, n)
	delete(others, id)
	me := placeHold{Kind: "run", Host: system.Hostname(), Job: job, Began: now(), Started: true}
	if len(others) == 0 {
		err := hold(keyDir, n, id, me)
		unlock()
		return root, err
	}
	m := metaOf(keyDir, n)
	to, _ := freePlace(keyDir)
	err = hold(keyDir, to, id, me)
	if err == nil {
		err = writeMeta(keyDir, placeMeta{Key: m.Key, N: to, Layout: layout, Pushed: m.Pushed, From: n, Beside: m.Beside, Live: m.Live})
	}
	unlock()
	// the place copied from is held until it is copied: let go of before, the last run of the launch took it and wrote in
	// it, or a push went into it, while it was read
	defer func() { _ = os.Remove(filepath.Join(holdsDir(keyDir, n), id)) }()
	if err != nil {
		return root, err
	}
	if err := syncTree(filepath.Join(keyDir, strconv.Itoa(n)), filepath.Join(keyDir, strconv.Itoa(to))); err != nil {
		LeavePlace(filepath.Join(keyDir, strconv.Itoa(to), filepath.FromSlash(layout)), id)
		return root, fmt.Errorf("a place of its own, filled from %d: %w", n, err)
	}
	_ = writeMeta(keyDir, placeMeta{Key: m.Key, N: to, Layout: layout, Pushed: m.Pushed, From: n, Beside: m.Beside, Live: m.Live})
	return filepath.Join(keyDir, strconv.Itoa(to), filepath.FromSlash(layout)), nil
}

// LeavePlace: a run ends, or never starts: its place is free for the next push, unless others hold it
func LeavePlace(root, id string) {
	if keyDir, n, _, ok := placeOf(root); ok {
		_ = os.Remove(filepath.Join(holdsDir(keyDir, n), id))
	}
}

// LatestPlace: the project's path in the place of a key most recently pushed to, "" when there is none
func LatestPlace(key string) string {
	keyDir := filepath.Join(PlacesRoot(), key)
	if n := latestPlace(keyDir, 0); n > 0 {
		m := metaOf(keyDir, n)
		return filepath.Join(keyDir, strconv.Itoa(n), filepath.FromSlash(m.Layout))
	}
	return ""
}

// PlaceSeen: a place, as `errand caches` shows it
type PlaceSeen struct {
	N      int     `json:"n"`
	Path   string  `json:"path"`
	Pushed float64 `json:"pushed,omitempty"`
	Held   int     `json:"held"`    // by how many
	Runs   int     `json:"running"` // of them, runs that started
}

// PlacesOf: the places of a project, on this machine
type PlacesOf struct {
	Key    string      `json:"key"`
	Layout string      `json:"layout"`
	Places []PlaceSeen `json:"places"`
}

// PlacesHere: every project's places on this machine
func PlacesHere() []PlacesOf {
	listed, _ := os.ReadDir(PlacesRoot())
	var out []PlacesOf
	for _, e := range listed {
		if !e.IsDir() {
			continue
		}
		keyDir := filepath.Join(PlacesRoot(), e.Name())
		p := PlacesOf{Key: e.Name()}
		for _, n := range numbers(keyDir) {
			m := metaOf(keyDir, n)
			if p.Layout == "" {
				p.Layout = m.Layout
			}
			s := PlaceSeen{N: n, Path: filepath.Join(keyDir, strconv.Itoa(n), filepath.FromSlash(m.Layout)), Pushed: m.Pushed}
			for _, h := range holders(keyDir, n) {
				s.Held++
				if h.Started {
					s.Runs++
				}
			}
			p.Places = append(p.Places, s)
		}
		if len(p.Places) > 0 {
			out = append(out, p)
		}
	}
	return out
}

// notCopied: what of a copy's state is its own, never carried to another place
func notCopied(name string) bool {
	switch name {
	case lockName, CopyID, runsName, CopyState + ".ran", spared, CopyState + ".versions":
		return true
	}
	return isPart(name)
}

// syncTree: `to` made as `from` -- what differs copied ( cloned where the disk can ), what `from` has not removed;
// links copied as links, never followed
func syncTree(from, to string) error {
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	type job struct{ from, to string }
	var (
		jobs  = make(chan job, 256)
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
	)
	failed := func(err error) {
		mu.Lock()
		if first == nil {
			first = err
		}
		mu.Unlock()
	}
	for i := 0; i < copyWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if err := copyFile(j.from, j.to); err != nil && !gone(j.from) {
					failed(err)
				}
			}
		}()
	}
	var walk func(f, t string) error
	walk = func(f, t string) error {
		src, err := os.ReadDir(f)
		if err != nil {
			if f != from && gone(f) { // removed since it was listed: a place being filled may be written in
				return os.RemoveAll(t)
			}
			return err
		}
		have := map[string]os.FileInfo{}
		if dst, err := os.ReadDir(t); err == nil {
			for _, e := range dst {
				if info, err := e.Info(); err == nil {
					have[e.Name()] = info
				}
			}
		}
		for _, e := range src {
			name := e.Name()
			if notCopied(name) {
				continue
			}
			fp, tp := filepath.Join(f, name), filepath.Join(t, name)
			st, err := os.Lstat(fp)
			if err != nil {
				continue
			}
			was, there := have[name]
			delete(have, name)
			switch {
			case st.Mode()&os.ModeSymlink != 0:
				target, _ := os.Readlink(fp)
				if there && was.Mode()&os.ModeSymlink != 0 {
					if cur, _ := os.Readlink(tp); cur == target {
						continue
					}
				}
				if there {
					if err := os.RemoveAll(tp); err != nil {
						return err
					}
				}
				if err := os.Symlink(target, tp); err != nil {
					return err
				}
			case st.IsDir():
				if there && !was.IsDir() {
					if err := os.RemoveAll(tp); err != nil {
						return err
					}
				}
				if err := os.MkdirAll(tp, st.Mode().Perm()|0o700); err != nil {
					return err
				}
				if err := walk(fp, tp); err != nil {
					return err
				}
				_ = os.Chtimes(tp, st.ModTime(), st.ModTime())
			case st.Mode().IsRegular():
				if there && was.Mode().IsRegular() && was.Size() == st.Size() && was.ModTime().Equal(st.ModTime()) && was.Mode() == st.Mode() {
					continue
				}
				if there && !was.Mode().IsRegular() {
					if err := os.RemoveAll(tp); err != nil {
						return err
					}
				}
				jobs <- job{fp, tp}
			}
		}
		for name := range have { // what `from` has not
			if notCopied(name) {
				continue
			}
			if err := os.RemoveAll(filepath.Join(t, name)); err != nil {
				return err
			}
		}
		return nil
	}
	err := walk(from, to)
	close(jobs)
	wg.Wait()
	if err != nil {
		return err
	}
	return first
}

// gone: whether a file that was listed is not there any more
func gone(path string) bool {
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}

// copyFile: a file copied with its mode and its date -- cloned where the disk can, written aside and renamed in place
func copyFile(from, to string) error {
	st, err := os.Stat(from)
	if err != nil {
		return err
	}
	part := filepath.Join(filepath.Dir(to), "."+filepath.Base(to)+".errand-part")
	_ = os.Remove(part)
	if !cloneFile(from, part) {
		in, err := os.Open(from)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, st.Mode().Perm())
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, in)
		in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(part)
			return err
		}
	}
	_ = os.Chmod(part, st.Mode().Perm())
	_ = os.Chtimes(part, st.ModTime(), st.ModTime())
	return os.Rename(part, to)
}

// SyncTree: `to` made as `from`, what differs copied ( cloned where the disk can ), links kept as links
func SyncTree(from, to string) error { return syncTree(from, to) }

// TidyPlaces: the free places not pushed to for `days` days, removed ( only said when `dry` ) -> their paths
func TidyPlaces(days float64, dry bool) []string {
	listed, _ := os.ReadDir(PlacesRoot())
	var out []string
	for _, e := range listed {
		if !e.IsDir() {
			continue
		}
		keyDir := filepath.Join(PlacesRoot(), e.Name())
		unlock, err := lockPlaces(keyDir)
		if err != nil {
			continue
		}
		for _, n := range numbers(keyDir) {
			m := metaOf(keyDir, n)
			if len(holders(keyDir, n)) > 0 || time.Since(time.Unix(int64(m.Pushed), 0)) < time.Duration(days*24*float64(time.Hour)) {
				continue
			}
			dir := filepath.Join(keyDir, strconv.Itoa(n))
			out = append(out, filepath.Join(dir, filepath.FromSlash(m.Layout)))
			if dry {
				continue
			}
			_ = os.Remove(filepath.Join(keyDir, strconv.Itoa(n)+".json")) // ( no longer a place, whatever stops the removal )
			_ = os.RemoveAll(dir)
			_ = os.RemoveAll(holdsDir(keyDir, n))
		}
		unlock()
		if !dry && len(numbers(keyDir)) == 0 {
			_ = os.RemoveAll(keyDir)
		}
	}
	return out
}
