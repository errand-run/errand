package filesync

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/system"
)

// What a run leaves in a copy ( ADR 0048 ). A push never replaces nor removes what errand did not write ( ADR 0038 ): a
// file a run leaves beside the sources would stop every later push of the project to that machine. So, when the last run
// in a copy ends, what appeared there meanwhile and is not errand's goes into that run's record, under `left/`, and comes
// back with it.

const (
	selName  = CopyState + ".sel"  // what the last push looked at: its excludes and zones, for whoever looks after it
	runsName = CopyState + ".runs" // a file per run in the copy, while it lasts; `since`: when the first of them began
	LeftDir  = "left"              // in a run's record, what it left in the copy, at its path in the project
)

// saveSelection: what a push looked at, kept in the copy
func saveSelection(root string, sel *Selection) {
	_ = writeJSONWhole(filepath.Join(root, selName), sel.wire())
}

func loadSelection(root string) *Selection {
	d := kit.ReadJSON(filepath.Join(root, selName))
	if d == nil {
		return nil
	}
	sel, err := selectionFromWire(d)
	if err != nil {
		return nil
	}
	return sel
}

// inCopy: what is said of a run in the copy, while it lasts
type inCopy struct {
	Host  string  `json:"host"`
	Job   string  `json:"job"`   // its record among its agent's: ended once `exit` is there
	Began float64 `json:"began"` // seconds
}

// EnterCopy: a run begins in `root` -- said there, if it is a copy errand pushes to ( never in a project's own tree )
func EnterCopy(root, id, job string) {
	if root == "" || !kit.IsFile(filepath.Join(root, trustedName)) {
		return
	}
	dir := filepath.Join(root, runsName)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	now := time.Now()
	since := filepath.Join(dir, "since")
	if len(othersIn(dir, id)) == 0 || !kit.IsFile(since) { // the first of a stretch of runs: what appears is seen from now
		_ = os.WriteFile(since, []byte(now.UTC().Format(time.RFC3339Nano)+"\n"), 0o644)
	}
	_ = writeJSONWhole(filepath.Join(dir, id), inCopy{Host: system.Hostname(), Job: job, Began: float64(now.UnixNano()) / 1e9})
}

// othersIn: the runs said in the copy, other than `id`, and still running as far as can be told
func othersIn(dir, id string) []string {
	listed, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	host := system.Hostname()
	var out []string
	for _, e := range listed {
		name := e.Name()
		if name == id || name == "since" || isPart(name) {
			continue
		}
		path := filepath.Join(dir, name)
		var c inCopy
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		stale := json.Unmarshal(data, &c) != nil || c.Began == 0 ||
			time.Since(time.Unix(0, int64(c.Began*1e9))) > 30*24*time.Hour
		if !stale && c.Host == host && c.Job != "" { // of this machine: its agent's record says whether it ended
			stale = !kit.IsDir(c.Job) || kit.IsFile(filepath.Join(c.Job, "exit"))
		}
		if stale {
			_ = os.Remove(path)
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Leftovers: what a run left in a copy, as said in its record
type Leftovers struct {
	Moved []string // into its record, under `left/`
	Held  []string // seen, and left for the last run in the copy to take, others still running there
	Into  string   // where they are: its record's `left/`
}

// LeaveCopy: a run in `root` ends. When it is the last there, what appeared in the copy since the first of them began, and
// is not errand's, is moved into `record`/left/. Before it, what is there is only said. Never fatal.
func LeaveCopy(root, id, record string) (out Leftovers) {
	defer func() {
		if r := recover(); r != nil {
			out = Leftovers{}
		}
	}()
	if root == "" || !kit.IsFile(filepath.Join(root, trustedName)) {
		return
	}
	dir := filepath.Join(root, runsName)
	unlock := lockCopy(root) // no push in the middle: what it is writing is said in its journal
	defer unlock()
	others := othersIn(dir, id)
	since := time.Now()
	if data, err := os.ReadFile(filepath.Join(dir, "since")); err == nil {
		if t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(data))); err == nil {
			since = t
		}
	}
	if c := kit.ReadJSON(filepath.Join(dir, id)); c != nil { // ( its own beginning, when the stretch's is lost )
		if began, ok := c["began"].(float64); ok && time.Unix(0, int64(began*1e9)).Before(since) {
			since = time.Unix(0, int64(began*1e9))
		}
	}
	_ = os.Remove(filepath.Join(dir, id))
	sel := loadSelection(root)
	known := withWrites(root, loadManifest(filepath.Join(root, trustedName)))
	if sel == nil || known == nil {
		return
	}
	found := leftSince(root, sel, known, since)
	if len(others) > 0 {
		out.Held = found
		return
	}
	_ = os.Remove(filepath.Join(dir, "since"))
	out.Into = filepath.Join(record, LeftDir)
	for _, key := range found {
		if moveAside(filepath.Join(root, filepath.FromSlash(key)), filepath.Join(out.Into, filepath.FromSlash(key))) == nil {
			out.Moved = append(out.Moved, key)
		}
	}
	return
}

// leftSince: what is in the copy and not errand's, made since `since`. Only the directories errand wrote are looked at,
// and only those whose date moved are listed: a stat each. A file errand wrote and something changed in place is not
// seen here ( its directory keeps its date ): the next push says it, as before.
func leftSince(root string, sel *Selection, known *manifest, since time.Time) []string {
	since = since.Add(-2 * time.Second) // ( the clocks of a shared disk's machines )
	dirs := []string{""}
	for k, e := range known.entries {
		if e.kind == "d" {
			dirs = append(dirs, k)
		}
	}
	sort.Strings(dirs)
	nameOf := func(key string) string { // its name on disk
		if r, ok := known.real[key]; ok {
			return r
		}
		return key
	}
	var out []string
	for _, d := range dirs {
		path := filepath.Join(root, filepath.FromSlash(nameOf(d)))
		st, err := os.Lstat(path)
		if err != nil || !st.IsDir() || st.ModTime().Before(since) {
			continue
		}
		if d != "" && sel.isCache(d) {
			continue
		}
		listed, err := os.ReadDir(path)
		if err != nil {
			continue
		}
		for _, e := range listed {
			name := norm.NFC.String(e.Name())
			key := name
			if d != "" {
				key = d + "/" + name
			}
			if strings.HasPrefix(name, CopyState) || isPart(name) || sel.skips(key, name) || sel.isCache(key) {
				continue
			}
			if _, errands := known.entries[key]; errands {
				continue
			}
			info, err := e.Info()
			if err != nil || changedAt(info).Before(since) { // there before: not this stretch's ( the next push says it )
				continue
			}
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Selection) isCache(key string) bool {
	_, in := s.cached(key)
	return in
}

// moveAside: `from` to `to`, by a rename, or a copy where they are on two disks
func moveAside(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	if err := copyTree(from, to); err != nil {
		_ = os.RemoveAll(to)
		return err
	}
	return os.RemoveAll(from)
}

func copyTree(from, to string) error {
	st, err := os.Lstat(from)
	if err != nil {
		return err
	}
	switch {
	case st.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(target, to)
	case st.IsDir():
		if err := os.MkdirAll(to, st.Mode().Perm()|0o700); err != nil {
			return err
		}
		listed, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, e := range listed {
			if err := copyTree(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
				return err
			}
		}
		return nil
	case st.Mode().IsRegular():
		in, err := os.Open(from)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, st.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		return os.Chtimes(to, st.ModTime(), st.ModTime())
	}
	return nil // sockets, fifos: not kept
}
