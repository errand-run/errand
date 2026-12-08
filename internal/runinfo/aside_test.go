package runinfo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
)

// A listing made on another machine comes back like a run: it is errand's own, so the history does not take it -- its
// project is the copy over there, which the page would show as the base of the runs ( Hugo, 2026-12-08 )
func TestAsideRunsStayOutOfTheHistory(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	t.Setenv("ERRAND_INSTANCE", "")
	outputs := filepath.Join(t.TempDir(), "projects", "Projects")
	project.MarkOutputs(outputs, "/Users/me/Projects")
	write := func(leaf string) {
		if err := os.MkdirAll(leaf, 0o755); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(Record{Name: "list", Project: "/workdir2/me/errand/main/places/Projects-x/1/Projects", Host: "node14", Status: "PASS"})
		if err := os.WriteFile(filepath.Join(leaf, ResultName), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	far := &reach.HostSpec{Host: "node14"}

	aside := project.AsideLeaf(outputs, "2026-12-08_15h17m23-n14-jax@node14")
	write(aside)
	Settled(aside, far, "/workdir2/me/errand/main/places/Projects-x/shared/errand-outputs/state/aside/2026-12-08_15h17m23-n14-jax@node14")
	run := filepath.Join(outputs, "runs", "bench.py", "2026-12-08_15h20m00-n14-jax@node14")
	write(run)
	Settled(run, far, "/workdir2/me/errand/main/places/Projects-x/shared/errand-outputs/runs/bench.py/2026-12-08_15h20m00-n14-jax@node14")

	// and what was said of one before
	old, _ := json.Marshal(PastRun{Leaf: aside, File: "list", Project: "/workdir2/me/errand/main/places/Projects-x/1/Projects"})
	f, err := os.OpenFile(HistoryPath(), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(append(old, '\n'))
	f.Close()

	got := PastRuns()
	if len(got) != 1 || got[0].Leaf != run {
		t.Fatalf("the history holds %+v, want the run alone", got)
	}
	if got[0].Project != "/Users/me/Projects" {
		t.Fatalf("a run that came back has the project %q, want the one here", got[0].Project)
	}
}
