package filesync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/system"
)

// A snapshot: the files a push brings, taken when the command is given, so that every push of the command sends what
// the person had when they typed it, not what they changed since ( ADR 0046 ). Hugo: "on veut juste faire une espèce de
// rsync local ( avec une gestion des tags ), ce qu'errand sait très bien faire".
//
// The snapshots of a project are tags of its store. A tag holds a copy of the files that changed since the tag before,
// and a list of all its files, saying for each of the others which tag holds it: a command costs a walk of the project
// and a copy of what changed. Nothing in a tag is written again once it is made, and nothing is linked to the
// project's own files, which an editor may write in place. A command whose files are those of the latest tag takes that
// tag. A tag goes once no command uses it, it is not the latest, and no tag that stays holds its files through it.
//
// What is frozen is what a push brings and nothing else: a cache zone ( ADR 0012 ) is shared and live, pushed from the
// project itself, and so are the outputs and the other zones, never pushed.
type Snapshot struct {
	Tag   string // its name
	Live  string // the project it was taken of
	New   bool   // made by this command; false: the latest tag, the same files
	Took  time.Duration
	Sent  int // files copied into it ( the others are held by tags before )
	store string
	files *manifest         // all its files
	in    map[string]string // a file another tag holds: which
	live  []string          // what the launch found and it leaves out, live ( `isLive` )
	user  string

	hashing sync.Mutex // the runs of a command share it
}

const (
	snapLatest = "latest" // the store's file naming its latest tag
	snapLock   = ".lock"  // held while a tag is made, or the store tidied
	snapUsers  = ".users" // <tag>.users/<pid>: a command that uses the tag
	snapPart   = ".part"  // a tag being made
	snapList   = ".json"  // <tag>.json: its files, and the tag that holds each one it does not
)

// TakeSnapshot: the files of `live` that a push of `sel` brings, as a tag of `store` -- the latest one when they are its
// files, a new one otherwise. Release it when the command is through.
func TakeSnapshot(live, store string, sel *Selection) (*Snapshot, error) {
	began := time.Now()
	if err := os.MkdirAll(store, 0o755); err != nil {
		return nil, err
	}
	lf, err := os.OpenFile(filepath.Join(store, snapLock), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	defer lf.Close()
	if err := system.Lock(lf); err != nil {
		return nil, err
	}
	defer system.Unlock(lf)

	frozen := *sel
	frozen.noCache = true
	var cur *manifest
	if err := guarded(func() { cur = scanOr(live, &frozen, nil, false) }); err != nil {
		return nil, err
	}
	s := &Snapshot{Live: live, store: store, live: cur.live}
	latest := latestOf(store)
	var prev *Snapshot
	if latest != "" {
		prev = loadTag(store, latest)
	}
	if prev != nil && sameFiles(cur, prev.files) {
		s.Tag, s.files, s.in = prev.Tag, prev.files, prev.in
	} else if err := s.make(cur, prev); err != nil {
		return nil, err
	}
	users := filepath.Join(store, s.Tag+snapUsers)
	if err := os.MkdirAll(users, 0o755); err != nil {
		return nil, err
	}
	// <pid>-<n>: one per command, not per process -- a server that runs several at once ( the commands of a page ) would
	// otherwise let go of a tag with the first that ends, while others still push from it ( 2026-12-07 )
	s.user = filepath.Join(users, strconv.Itoa(os.Getpid())+"-"+strconv.FormatInt(snapTakes.Add(1), 10))
	if err := os.WriteFile(s.user, []byte(time.Now().Format(time.RFC3339)+"\n"), 0o644); err != nil {
		return nil, err
	}
	tidySnapshots(store, s)
	s.Took = time.Since(began)
	return s, nil
}

var snapTakes atomic.Int64 // ( the snapshots this process took )

// Release: the command is through with it
func (s *Snapshot) Release() {
	if s != nil && s.user != "" {
		_ = os.Remove(s.user)
	}
}

// holder: the directory of the tag that holds `key`
func (s *Snapshot) holder(key string) string {
	if t, ok := s.in[key]; ok {
		return filepath.Join(s.store, t)
	}
	return filepath.Join(s.store, s.Tag)
}

// manifest: its files, as a push's walk would find them -- hashes from `cache` where size and date are the same,
// computed otherwise
func (s *Snapshot) manifest(cache map[string]entry) *manifest {
	out := newManifest()
	for k, e := range s.files.entries {
		if e.kind == "f" {
			if prev, ok := cache[k]; ok && prev.kind == "f" && prev.size == e.size && sameTime(prev.mtimeNs, e.mtimeNs) {
				e.digest = prev.digest
			} else {
				d, err := hashFile(filepath.Join(s.holder(k), s.files.onDisk(k)))
				must(err)
				e.digest = d
			}
		}
		out.entries[k] = e
	}
	for k, r := range s.files.real {
		out.real[k] = r
	}
	return out
}

// sameFiles: whether two walks found the same files, as a sync compares them: kind, size, date, mode, link
func sameFiles(a, b *manifest) bool {
	if len(a.entries) != len(b.entries) {
		return false
	}
	for k, e := range a.entries {
		o, ok := b.entries[k]
		if !ok || e.kind != o.kind || e.target != o.target || (e.kind == "f" && (e.size != o.size || e.exe != o.exe || !sameTime(e.mtimeNs, o.mtimeNs))) {
			return false
		}
	}
	return true
}

// make: a new tag of `cur`, after `prev` ( nil: none )
func (s *Snapshot) make(cur *manifest, prev *Snapshot) error {
	tag := time.Now().Format("2006-01-02_15h04m05")
	for n := 2; kit.IsDir(filepath.Join(s.store, tag)) || kit.IsFile(filepath.Join(s.store, tag+snapList)); n++ {
		tag = time.Now().Format("2006-01-02_15h04m05") + "-" + strconv.Itoa(n)
	}
	part := filepath.Join(s.store, tag+snapPart)
	_ = os.RemoveAll(part)
	if err := os.MkdirAll(part, 0o755); err != nil {
		return err
	}
	s.files, s.in = newManifest(), map[string]string{}
	for _, k := range inOrder(cur.entries) {
		e, rel := cur.entries[k], cur.onDisk(k)
		if e.kind != "f" {
			s.files.entries[k] = e
			if rel != k {
				s.files.real[k] = rel
			}
			continue
		}
		if prev != nil {
			if o, ok := prev.files.entries[k]; ok && o.kind == "f" && o.size == e.size && o.exe == e.exe && sameTime(o.mtimeNs, e.mtimeNs) {
				s.files.entries[k] = o
				if r, ok := prev.files.real[k]; ok {
					s.files.real[k] = r
				}
				s.in[k] = filepath.Base(prev.holder(k))
				continue
			}
		}
		at := filepath.Join(part, rel)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			return err
		}
		got, err := copyFrozen(filepath.Join(s.Live, rel), at)
		if errors.Is(err, os.ErrNotExist) { // gone since it was listed: not part of it
			continue
		}
		if err != nil {
			return fmt.Errorf("the snapshot of %s: %w", filepath.Join(s.Live, rel), err)
		}
		s.files.entries[k] = got
		if rel != k {
			s.files.real[k] = rel
		}
		s.Sent++
	}
	if err := os.Rename(part, filepath.Join(s.store, tag)); err != nil {
		return err
	}
	s.Tag, s.New = tag, true
	if err := s.save(); err != nil {
		return err
	}
	return system.WriteWhole(filepath.Join(s.store, snapLatest), []byte(tag+"\n"), 0o644)
}

func (s *Snapshot) save() error {
	w := s.files.wire()
	w["in"] = s.in
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return system.WriteWhole(filepath.Join(s.store, s.Tag+snapList), b, 0o644)
}

// loadTag: a tag of the store, as it was saved; nil when it is not whole
func loadTag(store, tag string) *Snapshot {
	raw := loadWire(filepath.Join(store, tag+snapList))
	if raw == nil || !kit.IsDir(filepath.Join(store, tag)) {
		return nil
	}
	in, holders := map[string]string{}, map[string]bool{}
	held, _ := raw["in"].(map[string]any)
	for k, t := range held {
		in[k] = fmt.Sprint(t)
		holders[in[k]] = true
	}
	for t := range holders {
		if !kit.IsDir(filepath.Join(store, t)) {
			return nil
		}
	}
	return &Snapshot{Tag: tag, store: store, files: manifestOf(raw), in: in}
}

func latestOf(store string) string {
	b, _ := os.ReadFile(filepath.Join(store, snapLatest))
	return strings.TrimSpace(string(b))
}

// copyFrozen: `from` copied to `to`, with its date and mode -- cloned where the disk can -- and taken again when it changed
// while it was read; then what was read, with the date it had once read
func copyFrozen(from, to string) (entry, error) {
	var e entry
	for attempt := 0; attempt < 2; attempt++ {
		before, err := os.Stat(from)
		if err != nil {
			return e, err
		}
		n, err := freeze(from, to, before)
		if err != nil {
			return e, err
		}
		after, err := os.Stat(from)
		if err != nil {
			return e, err
		}
		mtime := after.ModTime()
		_ = os.Chmod(to, before.Mode().Perm())
		if err := os.Chtimes(to, mtime, mtime); err != nil {
			return e, err
		}
		e = entry{kind: "f", size: n, mtimeNs: mtime.UnixNano(), exe: before.Mode()&0o100 != 0}
		if before.Size() == n && after.Size() == n && before.ModTime().Equal(mtime) {
			break
		}
	}
	return e, nil
}

// freeze: what `from` holds, written as `to` -> its size
func freeze(from, to string, st os.FileInfo) (int64, error) {
	if err := os.Remove(to); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	if cloneFile(from, to) {
		got, err := os.Stat(to)
		if err != nil {
			return 0, err
		}
		return got.Size(), nil
	}
	in, err := os.Open(from)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, st.Mode().Perm()|0o200)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return n, err
}

// tidySnapshots: what of the store no command needs any more -- under its lock. Kept: `taken`, the latest, the tags a
// command still uses, and the tags that hold files of those.
func tidySnapshots(store string, taken *Snapshot) {
	listed, _ := os.ReadDir(store)
	tags := map[string]bool{}
	for _, e := range listed {
		name := e.Name()
		if strings.HasSuffix(name, snapPart) { // ( one that was cut )
			_ = os.RemoveAll(filepath.Join(store, name))
		} else if e.IsDir() && !strings.HasPrefix(name, ".") && !strings.HasSuffix(name, snapUsers) {
			tags[name] = true
		}
	}
	needed := map[string]bool{}
	latest := latestOf(store)
	for t := range tags {
		if t == taken.Tag || t == latest || inUse(filepath.Join(store, t+snapUsers)) {
			needed[t] = true
			s := taken
			if t != taken.Tag {
				s = loadTag(store, t)
			}
			if s != nil {
				for _, held := range s.in {
					needed[held] = true
				}
			}
		}
	}
	for t := range tags {
		if !needed[t] {
			for _, name := range []string{t + snapList, t + snapUsers, t} {
				_ = os.RemoveAll(filepath.Join(store, name))
			}
		}
	}
	for _, e := range listed { // the lists and users of tags that are gone
		name := e.Name()
		for _, suffix := range []string{snapList, snapUsers} {
			if t := strings.TrimSuffix(name, suffix); t != name && !tags[t] {
				_ = os.RemoveAll(filepath.Join(store, name))
			}
		}
	}
}

// inUse: whether a command that is still there uses the tag; the files of those that are not, removed
func inUse(users string) bool {
	listed, _ := os.ReadDir(users)
	used := false
	for _, e := range listed {
		pid, err := strconv.Atoi(strings.SplitN(e.Name(), "-", 2)[0])
		if err == nil && pid > 0 && system.Alive(pid) {
			used = true
		} else {
			_ = os.Remove(filepath.Join(users, e.Name()))
		}
	}
	return used
}
