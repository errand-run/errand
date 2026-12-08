package command

import (
	"os"
	"path/filepath"

	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/runinfo"
)

// runsMain: `errand runs path [WHAT]` -- where the project's runs are, in the store here ( ADR 0050 ): its tree of runs,
// a path in it ( `bench.py/latest` ), or the directory of a run that errand still knows by its id
func runsMain(t *reach.Term, args []string) int {
	if len(args) == 0 || args[0] != "path" || len(args) > 2 {
		t.Sayln("errand runs path [WHAT]: where the project's runs are ( WHAT: a path in its tree of runs, or a run's id )")
		return 2
	}
	doc, err := declared(t, "")
	if err != nil {
		t.Sayln("errand:", err)
		return 1
	}
	runs := filepath.Join(doc.OutputsDir(), "runs")
	if len(args) == 1 {
		t.Println(runs)
		return 0
	}
	at := filepath.Join(runs, filepath.FromSlash(args[1]))
	if _, err := os.Stat(at); err == nil {
		t.Println(at)
		return 0
	}
	n, err := runinfo.NoteOf(t, args[1])
	if err != nil {
		t.Sayf("errand runs path: nothing at %s, and %v\n", at, err)
		return 1
	}
	t.Println(n.Leaf)
	return 0
}
