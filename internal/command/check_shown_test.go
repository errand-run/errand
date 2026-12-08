package command

import (
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/runinfo"
)

// A run set aside ( `state/aside`, in no tree of runs ) is named by what ran and its directory, not by a blank line.
func TestShownRun(t *testing.T) {
	if got := shownRun(runinfo.PastRun{Rel: "a.py/2026-12-03_10h00m00-lmo"}); got != "a.py/2026-12-03_10h00m00-lmo" {
		t.Errorf("in the tree: %q", got)
	}
	got := shownRun(runinfo.PastRun{Leaf: "/p/errand-outputs/state/aside/2026-12-03_00h29m04-lmo-jax@h", What: "python x.py"})
	if !strings.Contains(got, "python x.py") || !strings.Contains(got, "2026-12-03_00h29m04-lmo-jax@h") {
		t.Errorf("set aside: %q", got)
	}
}
