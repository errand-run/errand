package runinfo

import (
	"os"
	"path/filepath"
	"strings"
)

// A run asked to be scratch ( `errand run --scratch`, ADR 0053 ) leaves no directory when nothing came of it but what it
// printed: the directory is the record of work, and a check of a second is not.

// ownFile: what errand writes in every run's directory
var ownFile = map[string]bool{LaunchName: true, ResultName: true, "output.txt": true, "stdout.txt": true, "stderr.txt": true,
	"steps.jsonl": true, "asks.jsonl": true}

// ScratchEmpty: whether nothing is in a run's directory but its standard outputs and what errand writes of it -- no file of
// its own, no result, no step, no curve, no entry, nothing it asked for and had to be told to ask again
func ScratchEmpty(leaf string) bool {
	entries, err := os.ReadDir(leaf)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() || !ownFile[e.Name()] {
			return false
		}
		if e.Name() == "steps.jsonl" || e.Name() == "asks.jsonl" {
			if st, err := os.Stat(filepath.Join(leaf, e.Name())); err != nil || st.Size() > 0 {
				return false
			}
		}
	}
	r, ok := ReadRecord(filepath.Join(leaf, ResultName))
	return ok && len(r.Results) == 0 && len(r.Entries) == 0 && len(r.Left) == 0 && len(r.LeftHeld) == 0 && len(r.Wrote) == 0 && len(r.Asked) == 0 && len(r.Again) == 0
}

// RemoveLeaf: a run's directory removed, and what beside it was said of it -- the summary of its siblings, `latest`, the
// directories it leaves empty -> whether it was removed
func RemoveLeaf(leaf string) bool {
	if os.RemoveAll(leaf) != nil {
		return false
	}
	dir := filepath.Dir(leaf)
	if target, err := os.Readlink(filepath.Join(dir, "latest")); err == nil && filepath.Base(target) == filepath.Base(leaf) {
		_ = os.Remove(filepath.Join(dir, "latest"))
	}
	Summarize(dir)
	for d := dir; filepath.Base(d) != "runs"; d = filepath.Dir(d) { // what it leaves empty goes
		left, err := os.ReadDir(d)
		if err != nil || len(left) > 2 || d == filepath.Dir(d) {
			break
		}
		other := false
		for _, e := range left {
			other = other || (e.Name() != "latest" && !strings.HasPrefix(e.Name(), "summary."))
		}
		if other {
			break
		}
		for _, e := range left { // by their names, then the directory if nothing came meanwhile ( a run of it starting )
			_ = os.Remove(filepath.Join(d, e.Name()))
		}
		if os.Remove(d) != nil {
			break
		}
	}
	return true
}
