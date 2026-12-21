// What errand keeps on a machine for every project ( ADR 0044 ): the environments of its store, the images of its cache, the
// installed Windows. Listed for `errand caches`, and tidied by the agent's daily round and by `errand caches` itself: what a
// project still declares never goes by itself; the rest goes once nothing used it for a while.

package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/dirlock"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/system"
)

const (
	storeUnusedDays       = 30.0 // what no project declares any more goes after this unused
	storeUnusedDaysShared = 7.0  // on a machine shared with others ( ADR 0028 )
	storeReplacedDays     = 1.0  // an environment built again beside it ( changed by hand, `--force` )
)

// StoreEntry: one thing of the store
type StoreEntry struct {
	Kind     string  `json:"kind"` // conda, uv, archive, build, venv, image, windows, versions
	Path     string  `json:"path"`
	Name     string  `json:"name"` // as a person reads it: the layer that made it, when it is known
	Size     int64   `json:"size"`
	Used     string  `json:"used"` // when it was last used
	Days     float64 `json:"days"` // since
	Declared bool    `json:"declared"`
	Replaced bool    `json:"replaced,omitempty"`
	Due      bool    `json:"due"` // the tidying takes it
	busy     bool
	lock     string // the lock it is built under: taken to remove it
}

// storeEntries: what the store holds, and what the tidying would take with this many days of no use -- refs of projects that
// are gone are dropped on the way when `drop`
func storeEntries(now time.Time, unused float64, drop bool) []StoreEntry {
	store := layer.MambaStore()
	declared, names := map[string]bool{}, map[string]string{}
	refs, _ := filepath.Glob(filepath.Join(store, "refs", "*.json"))
	for _, path := range refs {
		var ref layer.MambaRef
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &ref) != nil || !kit.IsDir(ref.Root) {
			if drop {
				_ = os.Remove(path) // its project is gone
			}
			continue
		}
		prefix := filepath.Clean(ref.Prefix)
		label := filepath.Base(ref.Root)
		if ref.Name != "" && ref.Name != "image" {
			label += " " + ref.Name
		}
		names[prefix] = label
		if ref.Layer != nil { // an image: still the one the project's recipe makes
			if layer.ImageOf(ref.Layer, ref.Root) == ref.Prefix {
				declared[prefix] = true
			} else if drop {
				_ = os.Remove(path)
			}
			continue
		}
		lock, err := layer.ReadLock(filepath.Join(ref.Root, filepath.FromSlash(ref.Project)))
		if current, ok := layer.UvLockHash(ref.Root, ref.Project, ref.Python); ref.UvLock && ok && current == ref.ID {
			declared[prefix] = true // the project's uv.lock is still that one
		} else if err == nil && lock.Has(ref.Declaration, ref.ID) {
			declared[prefix] = true
		} else if seen, err := time.ParseInLocation("2006-01-02 15:04:05", ref.Seen, time.Local); err == nil && now.Sub(seen) > 30*24*time.Hour && drop {
			_ = os.Remove(path) // a declaration that is no longer the project's
		}
	}
	var out []StoreEntry
	add := func(e StoreEntry, used time.Time, days float64) {
		e.Used, e.Days = used.Format("2006-01-02"), now.Sub(used).Hours()/24
		e.Name = names[filepath.Clean(e.Path)]
		e.Declared = declared[filepath.Clean(e.Path)] && !e.Replaced
		e.Due = !e.Declared && !e.busy && e.Days >= days
		out = append(out, e)
	}
	for _, kind := range []string{"mamba", "uv", "archive", "build", "venv"} {
		records, _ := filepath.Glob(filepath.Join(storeDir(kind), "*.json"))
		for _, path := range records {
			var rec storeRecord
			data, err := os.ReadFile(path)
			if err != nil || json.Unmarshal(data, &rec) != nil || rec.Dir == "" {
				continue
			}
			prefix := filepath.Join(storeDir(rec.Kind), rec.Dir)
			used, err := time.ParseInLocation("2006-01-02 15:04:05", rec.Used, time.Local)
			if err != nil {
				used = now
			}
			if last := dirlock.LastUsed(prefix); last.After(used) { // a run in it ( --no-setup says nothing to the record )
				used = last
			}
			days := unused
			if rec.Replaced {
				days = storeReplacedDays
			}
			lock := filepath.Join(storeDir(rec.Kind), rec.ID+".lock")
			add(StoreEntry{Kind: map[string]string{"mamba": "conda", "uv": "uv", "archive": "archive", "build": "build", "venv": "venv"}[kind], Path: prefix, Size: kit.TreeSize(prefix), Replaced: rec.Replaced,
				busy: dirlock.InUse(prefix) || dirlock.Held(lock, dirlock.How{}), lock: lock}, used, days)
		}
	}
	images, _ := filepath.Glob(filepath.Join(layer.ImagesStore(), "*.sif"))
	for _, img := range images {
		st, err := os.Stat(img + ".used")
		if err != nil {
			st, err = os.Stat(img)
		}
		if err != nil {
			continue
		}
		used := st.ModTime()
		if last := dirlock.LastUsed(img); last.After(used) {
			used = last
		}
		size := int64(0)
		if f, err := os.Stat(img); err == nil {
			size = f.Size()
		}
		add(StoreEntry{Kind: "image", Path: img, Size: size, busy: dirlock.InUse(img), lock: img + ".lock"}, used, unused)
	}
	bases, _ := filepath.Glob(filepath.Join(system.Cache(), "windows", "go-*"))
	for _, b := range bases {
		st, err := os.Stat(filepath.Join(b, "used"))
		if err != nil {
			st, err = os.Stat(filepath.Join(b, "ready"))
		}
		if err != nil {
			continue
		}
		busy := false
		if f, err := os.OpenFile(filepath.Join(b, "installing"), os.O_RDWR|os.O_CREATE, 0o644); err == nil {
			busy = system.TryLock(f) != nil
			if !busy {
				_ = system.Unlock(f)
			}
			f.Close()
		}
		add(StoreEntry{Kind: "windows", Path: b, Size: kit.TreeSize(b), busy: busy}, st.ModTime(), unused)
	}
	for _, d := range projectsGone() { // proposed at once: what they were kept for is no more ( Hugo: said, never removed by itself )
		st, err := os.Stat(d)
		if err != nil {
			continue
		}
		root, _ := os.ReadFile(filepath.Join(d, kit.VersionsRoot))
		names[filepath.Clean(d)] = "versions of " + strings.TrimSpace(string(root)) + ", gone"
		add(StoreEntry{Kind: "versions", Path: d, Size: kit.TreeSize(d)}, st.ModTime(), 0)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind+out[i].Path < out[j].Kind+out[j].Path })
	return out
}

// projectsGone: the directories of versions kept here ( kit.VersionsKept ) whose project's root is no more
func projectsGone() []string {
	var gone []string
	dirs, _ := filepath.Glob(filepath.Join(kit.VersionsKept(), "*"))
	for _, d := range dirs {
		root, err := os.ReadFile(filepath.Join(d, kit.VersionsRoot))
		if err != nil {
			continue // ( not said: left alone )
		}
		if _, err := os.Stat(strings.TrimSpace(string(root))); os.IsNotExist(err) {
			gone = append(gone, d)
		}
	}
	return gone
}

// tidyStore: what is due, removed -> what went, said
func tidyStore(entries []StoreEntry, dry bool) []string {
	var gone []string
	condaGone := false
	for _, e := range entries {
		if !e.Due {
			continue
		}
		gone = append(gone, fmt.Sprintf("%s ( %s, %s, unused since %s )", e.Path, e.Kind, human(e.Size), e.Used))
		if dry {
			continue
		}
		switch e.Kind {
		case "conda", "uv", "archive", "build":
			if !removeUnused(e, func() {
				_ = os.Remove(filepath.Join(e.Path, builtMark)) // no longer complete: no setup takes it from now on
				_ = os.Remove(e.Path + ".built")                // ( a build's mark is beside it )
				if aside := e.Path + ".gone"; os.Rename(e.Path, aside) == nil {
					_ = os.RemoveAll(aside)
				}
				_ = os.Remove(e.Path + ".json")
			}) {
				gone = gone[:len(gone)-1]
				continue
			}
			condaGone = condaGone || e.Kind == "conda"
		case "image":
			if !removeUnused(e, func() {
				for _, p := range []string{e.Path, e.Path + ".used", e.Path + ".prev", e.Path + ".new"} {
					_ = os.RemoveAll(p)
				}
			}) {
				gone = gone[:len(gone)-1]
				continue
			}
		case "windows", "versions":
			_ = os.RemoveAll(e.Path)
		}
	}
	if !dry { // what a failed resolution or build left
		scratch, _ := filepath.Glob(filepath.Join(layer.MambaStore(), "tmp", "*"))
		for _, s := range scratch {
			if st, err := os.Stat(s); err == nil && time.Since(st.ModTime()) > 24*time.Hour {
				_ = os.RemoveAll(s)
			}
		}
	}
	if condaGone {
		if exe := layer.MambaExe(nil); kit.Exists(exe) { // the packages no environment links any more
			setting{say: func(string) {}}.line(mambaLine(exe, "clean", "-y", "--no-rc", "-r", mambaRoot(), "--packages", "--tarballs")+" >/dev/null 2>&1", nil)
		}
	}
	return gone
}

func human(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.0f kB", float64(n)/1e3)
}

// PurgeMambaStore: the store tidied of what no project declares and was not used for a while -> what went. Asked by
// hand only ( ADR 0045 ): the agent's round no longer calls it.
func PurgeMambaStore(now time.Time, shared, dry bool, say func(string)) []string {
	days := storeUnusedDays
	if shared {
		days = storeUnusedDaysShared
	}
	gone := tidyStore(storeEntries(now, days, !dry), dry)
	if say != nil {
		for _, g := range gone {
			say("removed from errand's store: " + g)
		}
	}
	return gone
}

// storeAnswer: the store, as `errand caches` shows it -- tidied first when `purge` and `unused` days are said ( by hand )
func storeAnswer(purge, dry bool, unused *float64) map[string]any {
	days := storeUnusedDays
	if sharedHere() {
		days = storeUnusedDaysShared
	}
	if unused != nil {
		days = *unused
	}
	purge = purge && unused != nil // what no project declares is only unused: it goes when it is asked for ( ADR 0045 )
	entries := storeEntries(time.Now(), days, purge && !dry)
	out := map[string]any{"path": layer.MambaStore(), "days": days}
	if purge {
		out["removed"] = tidyStore(entries, dry)
		if !dry {
			entries = storeEntries(time.Now(), days, false)
		}
	}
	out["entries"] = entries
	return out
}

// usesOf: what a run in this stack uses of errand's environments, overlays and images
func usesOf(stack []project.Layer, root string) []string {
	var out []string
	for _, l := range stack {
		switch {
		case l.Type() == "Uv" || layer.MambaOwned(l):
			if ref, err := layer.ReadRef(root, l); err == nil && ref.Prefix != "" {
				out = append(out, ref.Prefix)
				if ref.Overlay != "" { // `<dir>/bin/python`
					out = append(out, filepath.Dir(filepath.Dir(ref.Overlay)))
				}
			}
		case l.Type() == "Archive":
			out = append(out, layer.ArchivePrefix(l))
		case l.Type() == "Build":
			out = append(out, layer.BuildPrefix(l))
		case l.Type() == "ModuleVenv":
			out = append(out, layer.ModuleVenvPrefix(l, root))
		case l.Type() == "Apptainer":
			if image := layer.ImageOf(l, root); image != "" && layer.InStore(image) {
				out = append(out, image)
			}
		}
	}
	return out
}

// removeUnused: what is due removed, under the lock it is built under, if no run took it since it was looked at ->
// whether it went
func removeUnused(e StoreEntry, remove func()) bool {
	release, _, err := dirlock.Take(e.lock, dirlock.Me("the tidying of "+e.Path, ""), dirlock.How{Wait: time.Second})
	if err != nil {
		return false // being built again
	}
	defer release()
	if dirlock.InUse(e.Path) || time.Since(dirlock.LastUsed(e.Path)) < time.Hour {
		return false
	}
	remove()
	dirlock.Forget(e.Path)
	return true
}
