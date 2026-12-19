package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

// the versions kept for a project are proposed for removal once its root is gone, never removed by themselves; those of a
// project that is there, or that do not say their project, are not
func TestVersionsOfAProjectGone(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	there := t.TempDir()
	kept := func(name, root string) string {
		dir := filepath.Join(kit.VersionsKept(), name)
		_ = os.MkdirAll(filepath.Join(dir, "here"), 0o755)
		if root != "" {
			_ = os.WriteFile(filepath.Join(dir, kit.VersionsRoot), []byte(root+"\n"), 0o644)
		}
		return dir
	}
	kept("there", there)
	gone := kept("gone", filepath.Join(there, "removed"))
	kept("unsaid", "")
	if got := projectsGone(); len(got) != 1 || got[0] != gone {
		t.Fatalf("gone: %v", got)
	}
	proposed := 0
	for _, e := range storeEntries(time.Now(), 30, false) {
		if e.Kind == "versions" {
			if proposed++; e.Path != gone || !e.Due {
				t.Errorf("proposed: %+v", e)
			}
		}
	}
	if proposed != 1 {
		t.Errorf("%d proposed", proposed)
	}
	if _, err := os.Stat(gone); err != nil {
		t.Errorf("removed by itself: %v", err)
	}
}
