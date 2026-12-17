package runinfo

import (
	"fmt"
	"path/filepath"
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
	if !ok || len(rec.Wrote) == 0 || note.Kept == "" || rec.Wrote[0].Here != "" { // ( already home )
		return
	}
	wrote, backed, err := filesync.ComeHome(filesync.Coming{Project: note.Project, State: note.Kept, Leaf: note.Leaf, Launch: note.Launch, Wrote: rec.Wrote})
	if err != nil {
		t.Sayf("errand: what the run wrote in the project stays in %s: %v", filepath.Join(note.Leaf, filesync.LeftDir), err)
	}
	rec.Wrote = wrote
	_ = kit.WriteRecord(path, rec)
	for _, b := range backed {
		keptAfterAll(b)
	}
	sayHome(t, note, wrote, backed, quiet)
}

// keptAfterAll: a file another run had written here was taken back: its record says it is in its `left/`
func keptAfterAll(b filesync.BackOut) {
	path := filepath.Join(b.Leaf, ResultName)
	rec, ok := ReadRecord(path)
	if !ok {
		return
	}
	for i := range rec.Wrote {
		if rec.Wrote[i].Path == b.Path {
			rec.Wrote[i].Here = "kept"
		}
	}
	_ = kit.WriteRecord(path, rec)
}

func sayHome(t *reach.Term, note RunNote, wrote []filesync.Wrote, backed []filesync.BackOut, quiet bool) {
	with := func(here string) (out []string) {
		for _, w := range wrote {
			if w.Here == here {
				name := w.Path
				if w.How == "removed" {
					name += " ( removed )"
				}
				out = append(out, name)
			}
		}
		return out
	}
	if written := with("written"); len(written) > 0 && !quiet {
		t.Sayf("  ↓ %s of the project written by the run: %s", filesCounted(len(written)), named(written))
	}
	twice := map[string]bool{}
	for _, b := range backed {
		twice[b.Path] = true
	}
	if kept := with("kept"); len(kept) > 0 {
		why := "changed here since the launch"
		if len(twice) > 0 {
			why = "also written by another run of the command, or changed here since the launch"
		}
		t.Sayf("errand: %s %s, left as here: %s\n  to settle: errand merge %s", filesCounted(len(kept)), why, named(kept), reach.ShellQuote(RunNamed(note.Leaf)))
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
