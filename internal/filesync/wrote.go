package filesync

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// What a run wrote in its place ( ADR 0046, "What comes back" ). A place is one run's, so what it made, changed and removed
// there is known exactly: its files against those of its launch, which the push wrote down. They go with its record, under
// `left/`, and come back here to their own path ( home.go ).

// Wrote is one file of the project a run made, changed or removed
type Wrote struct {
	Path string `json:"path"`
	How  string `json:"how"`            // made | changed | removed
	Was  string `json:"was,omitempty"`  // what it was at the launch, as `stateOf` says it ( "": it was not there )
	Now  string `json:"now,omitempty"`  // what the run left ( "": nothing )
	Here string `json:"here,omitempty"` // once back: written | same | kept ( in `left/`, this side's having changed ), then merged | theirs | mine
}

// besideDir: in a run's directory, what it wrote in the directories beside the project, each as a run's directory has the project's
const besideDir = "beside"

// BesideLeaf: where what a run wrote in a directory beside the project is, in the run's
func BesideLeaf(leaf, rel string) string {
	return filepath.Join(leaf, besideDir, strings.ReplaceAll(filepath.ToSlash(filepath.Clean(rel)), "/", "~"))
}

// LeafBeside: the run's directory a path is, or is `BesideLeaf` of -> it, and the directory beside the project, "" for the project
func LeafBeside(leaf string) (string, string) {
	if up := filepath.Dir(leaf); filepath.Base(up) == besideDir && strings.HasPrefix(filepath.Base(leaf), "..") {
		return filepath.Dir(up), strings.ReplaceAll(filepath.Base(leaf), "~", "/")
	}
	return leaf, ""
}

const unknownState = "?" // a file whose contents at the launch nobody wrote down: equal to nothing

// stateOf: what is at a path, as two sides compare it -- a file by its contents, a link by its target, "" for nothing
func stateOf(path string) string {
	st, err := os.Lstat(path)
	switch {
	case err != nil:
		return ""
	case st.Mode()&os.ModeSymlink != 0:
		return "l:" + linkTarget(path)
	case st.IsDir():
		return "d"
	case st.Mode().IsRegular():
		if d, err := hashFile(path); err == nil {
			return d
		}
	}
	return unknownState
}

func (e entry) state() string {
	switch {
	case e.kind == "l":
		return "l:" + e.target
	case e.kind == "d":
		return "d"
	case e.digest == "":
		return unknownState
	}
	return e.digest
}

// TakeWrote: a run ends in its place `root`: what it made, changed and removed of the project, the files put into
// `record`/left/ at their path. Empty when nothing says what was pushed there. `live`: the project the place is laid from, ""
// when it is another machine's; what the run made there under a name that is live goes straight to it. Never fatal.
func TakeWrote(root, record, live string) (out []Wrote) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	sel := loadSelection(root)
	known := withWrites(root, loadManifest(filepath.Join(root, trustedName)))
	if sel == nil || known == nil {
		return nil
	}
	alone := *sel
	alone.noCache = true // ( a cache zone is shared, and live )
	found := scanOr(root, &alone, known.entries, false)
	if live != "" {
		takeUnlinked(live, root, found.live)
	}
	for _, f := range compareManifests(known, found, sel) {
		w, is := wroteOf(root, f, known, found)
		if !is {
			continue
		}
		if w.How != "removed" {
			at, to := filepath.Join(root, filepath.FromSlash(found.onDisk(f.key))), filepath.Join(record, LeftDir, filepath.FromSlash(f.key))
			take := copyTree // the place keeps what it ran with, until the next push
			if w.How == "made" {
				take = moveAside
			}
			if os.MkdirAll(filepath.Dir(to), 0o755) != nil || take(at, to) != nil {
				continue
			}
		}
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// wroteOf: what a difference between the launch and the end says a run did; false for what is no file, or is the same once read
func wroteOf(root string, f finding, known, found *manifest) (Wrote, bool) {
	was, had := known.entries[f.key]
	now, has := found.entries[f.key]
	w := Wrote{Path: f.key}
	switch {
	case has && now.kind == "d", !has && had && was.kind == "d": // ( its files speak for it )
		return w, false
	case !has:
		w.How, w.Was = "removed", was.state()
	default:
		w.How, w.Now = "made", stateOf(filepath.Join(root, filepath.FromSlash(found.onDisk(f.key))))
		if had {
			w.How, w.Was = "changed", was.state()
		}
	}
	return w, w.Was != w.Now
}
