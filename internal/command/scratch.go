package command

import (
	"os"

	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/runinfo"
)

// discardScratch: the directories of the runs of a command asked to leave none ( `--scratch`, ADR 0053 ), those of them
// that hold nothing but what the run printed -- here, and over there when it ran elsewhere. What came of one is kept.
func discardScratch(t *reach.Term, leaves []string) {
	var far map[string]runinfo.PastRun
	for _, leaf := range leaves {
		if leaf == "" || !runinfo.ScratchEmpty(leaf) {
			continue
		}
		if far == nil { // ( read once: only a run that came back has a directory over there as well )
			far = map[string]runinfo.PastRun{}
			for _, p := range runinfo.PastRuns() {
				far[p.Leaf] = p
			}
		}
		p := far[leaf]
		if !runinfo.RemoveLeaf(leaf) {
			continue
		}
		if p.Far != nil && p.FarLeaf != "" {
			if l, err := reach.LinkTo(t, nil); err == nil {
				_, _ = l.Ask(map[string]any{"op": "at", "host": p.Far, "req": map[string]any{"op": "runs_remove", "leaves": []string{p.FarLeaf}}, "environ": os.Environ()})
			}
		}
	}
}
