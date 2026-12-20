package agent

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/runinfo"
)

// leftovers: what the run left in the project's copy, that errand did not write ( ADR 0048 ). The last run in the copy
// takes it into its record, under `left/`, so that no later push stops on it, and ends WARN, its own code kept. A run that
// ends while others are still there only says what it sees.
func (j *job) leftovers(rec *runinfo.Record) {
	if j.spec.Within { // the run that typed it says them
		return
	}
	if filesync.InPlace(j.rec.Project) { // a place is this run's alone: what it wrote there is known, and goes back where it was launched
		live := filesync.LiveOf(j.rec.Project)
		rec.Wrote = filesync.TakeWrote(j.rec.Project, j.leaf, live)
		for _, rel := range filesync.BesideOf(j.rec.Project) {
			at, theirs := filepath.FromSlash(rel), ""
			if live != "" {
				theirs = filepath.Join(live, at)
			}
			if wrote := filesync.TakeWrote(filepath.Join(j.rec.Project, at), filesync.BesideLeaf(j.leaf, rel), theirs); len(wrote) > 0 {
				if rec.Beside == nil {
					rec.Beside = map[string][]filesync.Wrote{}
				}
				rec.Beside[rel] = wrote
			}
		}
		if live != "" {
			j.home(rec, live)
			j.pullHome(live)
		}
		return
	}
	got := filesync.LeaveCopy(j.rec.Project, j.id, j.leaf)
	switch {
	case len(got.Moved) > 0:
		rec.Left = got.Moved
		j.say(fmt.Sprintf("errand: left %s in the project's copy: moved to its record ( %s/ )\n%s", files(len(got.Moved)),
			filesync.LeftDir, listed(got.Moved)))
		if rec.Status == "PASS" {
			why := fmt.Sprintf("left %s in the project's copy: moved to %s/ of its record ( write into $ERRAND_OUT_DIR )",
				files(len(got.Moved)), filesync.LeftDir)
			rec.Status, rec.Error = "WARN", &why
		}
	case len(got.Held) > 0:
		rec.LeftHeld = got.Held
		j.say(fmt.Sprintf("errand: %s appeared in the project's copy while this run and others ran there: they go to the "+
			"record of the last of them to end, under %s/\n%s", files(len(got.Held)), filesync.LeftDir, listed(got.Held)))
	}
}

// home: what a run of this machine wrote in its place, put in the project itself as it ends, followed or not ( ADR 0046 )
func (j *job) home(rec *runinfo.Record, live string) {
	launch := strconv.FormatFloat(j.spec.When, 'f', -1, 64) // ( one stamp for the whole command )
	if _, err := rec.ComeHome(live, filepath.Join(j.outputs, "state"), j.leaf, launch); err != nil {
		j.say(fmt.Sprintf("errand: what the run wrote in the project stays in %s: %v\n", filepath.Join(j.leaf, filesync.LeftDir), err))
	}
}

// pullHome: what `--pull` asked for, from the run's place into the project, as from another machine
func (j *job) pullHome(live string) {
	if len(j.spec.Pull) == 0 {
		return
	}
	brought, err := filesync.PullHere(j.rec.Project, live, j.spec.Pull)
	if len(brought) > 0 {
		j.say(fmt.Sprintf("  ↓ %s brought back by --pull\n%s", files(len(brought)), listed(brought)))
	}
	if err != nil {
		j.say(fmt.Sprintf("errand: --pull %s: %v\n", strings.Join(j.spec.Pull, " "), err))
	}
}

// saidOf: a run's record as it is written: its project is the one it was launched from, when that is on this machine
func saidOf(rec runinfo.Record) runinfo.Record {
	rec.Project = projectOf(rec.Project)
	return rec
}

// projectOf: the project a run is of, as one knows it: its path in a place of this machine is the project's own
func projectOf(root string) string {
	if live := filesync.LiveOf(root); live != "" {
		return live
	}
	return root
}

func files(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

func listed(keys []string) string {
	var b strings.Builder
	for i, k := range keys {
		if i == 20 {
			fmt.Fprintf(&b, "  ...and %d more\n", len(keys)-20)
			break
		}
		b.WriteString("  " + filepath.ToSlash(k) + "\n")
	}
	return b.String()
}
