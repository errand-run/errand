package command

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/runinfo"
)

const mergeUsage = "errand merge [RUN [PATH…]] [--theirs | --mine]"

// mergeMain: `errand merge` -- the runs whose files wait, having changed here too; `errand merge RUN` -- those of a run, merged
// into the project ( ADR 0046 )
func mergeMain(t *reach.Term, args []string) int {
	how, words := filesync.Merged, []string{}
	for _, a := range args {
		switch {
		case a == "--theirs" || a == "--mine":
			how = strings.TrimPrefix(a, "--")
		case strings.HasPrefix(a, "-"):
			t.Sayf("errand merge: %s: not an option of it\n  %s", a, mergeUsage)
			return 2
		default:
			words = append(words, a)
		}
	}
	doc, err := declared(t, "")
	if err != nil {
		t.Sayln("errand:", err)
		return 1
	}
	state := filepath.Join(doc.OutputsDir(), "state")
	if len(words) == 0 {
		return listKept(t, state)
	}
	leaf := words[0]
	if !filepath.IsAbs(leaf) {
		leaf = filepath.Join(doc.OutputsDir(), "runs", filepath.FromSlash(leaf))
	}
	if real, err := filepath.EvalSymlinks(leaf); err == nil { // ( `train.py/latest` )
		leaf = real
	}
	return mergeRun(t, doc, state, leaf, words[1:], how)
}

// listKept: the runs of the project with files that wait
func listKept(t *reach.Term, state string) int {
	leaves := filesync.RunsKept(state)
	sort.Strings(leaves)
	some := false
	for _, leaf := range leaves {
		rec, _ := runinfo.ReadRecord(filepath.Join(leaf, runinfo.ResultName))
		kept := filesync.Kept(rec.Wrote)
		if len(kept) == 0 {
			continue
		}
		some = true
		t.Println(runinfo.RunNamed(leaf))
		for _, w := range kept {
			t.Printf("  %-8s %s\n", w.How, w.Path)
		}
	}
	if !some {
		t.Sayln("errand merge: no run wrote a file that changed here too")
	}
	return 0
}

func mergeRun(t *reach.Term, doc *project.Document, state, leaf string, only []string, how string) int {
	path := filepath.Join(leaf, runinfo.ResultName)
	rec, ok := runinfo.ReadRecord(path)
	if !ok {
		t.Sayf("errand merge: no run at %s ( `errand merge` lists those with files that wait )", leaf)
		return 1
	}
	asked := map[string]bool{}
	for _, p := range only {
		asked[filepath.ToSlash(filepath.Clean(p))] = true
	}
	c := filesync.Coming{Project: doc.Root, State: state, Leaf: leaf}
	code, done := 0, 0
	for i := range rec.Wrote {
		w := &rec.Wrote[i]
		if w.Here != "kept" || len(only) > 0 && !asked[w.Path] {
			continue
		}
		done++
		conflicts, err := c.Settle(*w, how)
		switch {
		case err != nil:
			t.Sayf("  %s: %v", w.Path, err)
			code = 1
			continue
		case conflicts > 0:
			t.Sayf("  %s: merged, with %s to settle in it ( <<<<<<< )", w.Path, plural(conflicts, "conflict"))
			code = 1
		default:
			t.Sayf("  %s: %s", w.Path, map[string]string{filesync.Merged: "merged", filesync.Theirs: "the run's", filesync.Mine: "kept as here"}[how])
		}
		w.Here = how
	}
	if done == 0 {
		t.Sayln("errand merge: nothing of that run waits")
		return 0
	}
	if err := kit.WriteRecord(path, rec); err != nil {
		t.Sayln("errand merge:", err)
		return 1
	}
	if _, err := os.Stat(filepath.Join(leaf, filesync.BeforeDir)); err == nil && how != filesync.Mine {
		t.Sayf("  what was here: %s", filepath.Join(leaf, filesync.BeforeDir))
	}
	return code
}

func plural(n int, what string) string { return fmt.Sprintf("%d %s%s", n, what, reach.Plural(n)) }
