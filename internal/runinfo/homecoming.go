package runinfo

import (
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
)

// bringHome: what a run wrote of the project in its place, put here where it would have been had it run here ( ADR 0046 ),
// its record saying what became of each file. What changed here since the launch is not touched, and said.
func bringHome(t *reach.Term, note RunNote, quiet bool) {
	path := filepath.Join(note.Leaf, ResultName)
	rec, ok := ReadRecord(path)
	if !ok || len(rec.Wrote)+len(rec.Beside) == 0 || note.Kept == "" || rec.isHome() {
		return
	}
	twice, err := rec.ComeHome(note.Project, note.Kept, note.Leaf, note.Launch)
	if err != nil {
		t.Sayf("errand: what the run wrote in the project stays in %s: %v", filepath.Join(note.Leaf, filesync.LeftDir), err)
	}
	_ = kit.WriteRecord(path, rec)
	SayHome(t, note.Leaf, rec, twice, quiet)
}

// isHome: whether what became of its files here is said already
func (r *Record) isHome() bool {
	if len(r.Wrote) > 0 {
		return r.Wrote[0].Here != ""
	}
	for _, wrote := range r.Beside {
		return len(wrote) == 0 || wrote[0].Here != ""
	}
	return true
}

// ComeHome: what a run wrote of the project and of what goes with it, put where it goes in the project at `root`, and the
// record saying what became of each file -> whether another run of its launch had written one of them otherwise. `leaf` is the
// run's directory here, `state` where errand keeps its state for the project.
func (r *Record) ComeHome(root, state, leaf, launch string) (twice bool, first error) {
	come := func(root, leaf, launch string, wrote []filesync.Wrote) []filesync.Wrote {
		out, backed, err := filesync.ComeHome(filesync.Coming{Project: root, State: state, Leaf: leaf, Launch: launch, Wrote: wrote})
		if err != nil && first == nil {
			first = err
		}
		for _, b := range backed {
			twice = true
			keptAfterAll(b)
		}
		return out
	}
	r.Wrote = come(root, leaf, launch, r.Wrote)
	for rel, wrote := range r.Beside {
		r.Beside[rel] = come(filepath.Join(root, filepath.FromSlash(rel)), filesync.BesideLeaf(leaf, rel), launch+" "+rel, wrote)
	}
	return twice, first
}

// keptAfterAll: a file another run had written here was taken back: its record says it is in its `left/`
func keptAfterAll(b filesync.BackOut) {
	leaf, rel := filesync.LeafBeside(b.Leaf)
	path := filepath.Join(leaf, ResultName)
	rec, ok := ReadRecord(path)
	if !ok {
		return
	}
	wrote := rec.Wrote
	if rel != "" {
		wrote = rec.Beside[rel]
	}
	for i := range wrote {
		if wrote[i].Path == b.Path {
			wrote[i].Here = "kept"
		}
	}
	_ = kit.WriteRecord(path, rec)
}

// SayHome: what became here of the files a run wrote
func SayHome(t *reach.Term, leaf string, rec Record, twice, quiet bool) {
	with := func(here string) (out []string) {
		add := func(under string, wrote []filesync.Wrote) {
			for _, w := range wrote {
				if w.Here == here {
					name := path.Join(under, w.Path)
					if w.How == "removed" {
						name += " ( removed )"
					}
					out = append(out, name)
				}
			}
		}
		add("", rec.Wrote)
		for _, rel := range slices.Sorted(maps.Keys(rec.Beside)) {
			add(rel, rec.Beside[rel])
		}
		return out
	}
	if written := with("written"); len(written) > 0 && !quiet {
		t.Sayf("  ↓ %s of the project written by the run: %s", filesCounted(len(written)), named(written))
	}
	if kept := with("kept"); len(kept) > 0 {
		why := "changed here since the launch"
		if twice {
			why = "also written by another run of the command, or changed here since the launch"
		}
		t.Sayf("errand: %s %s, left as here: %s\n  to settle: errand merge %s", filesCounted(len(kept)), why, named(kept), reach.ShellQuote(RunNamed(leaf)))
	}
}

// RunNamed: a run by its path in the project's tree of runs, as `errand merge` takes it; its whole path when it is elsewhere
func RunNamed(leaf string) string {
	if _, rel, ok := project.RunsSplit(leaf); ok {
		return rel
	}
	return leaf
}

func filesCounted(n int) string { return fmt.Sprintf("%d file%s", n, reach.Plural(n)) }

// named: the first few of a list, and how many others
func named(names []string) string {
	const most = 5
	if len(names) > most {
		return strings.Join(names[:most], ", ") + fmt.Sprintf(" and %d more", len(names)-most)
	}
	return strings.Join(names, ", ")
}
