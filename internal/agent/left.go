package agent

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/runinfo"
)

// leftovers: what the run left in the project's copy, that errand did not write ( ADR 0048 ). The last run in the copy
// takes it into its record, under `left/`, so that no later push stops on it, and ends WARN, its own code kept. A run that
// ends while others are still there only says what it sees.
func (j *job) leftovers(rec *runinfo.Record) {
	if filesync.InPlace(j.rec.Project) { // a place is this run's alone: what it wrote there is known, and goes back where it was launched
		rec.Wrote = filesync.TakeWrote(j.rec.Project, j.leaf)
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
