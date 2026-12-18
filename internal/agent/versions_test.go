package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/errand-run/errand/internal/kit"
)

// the versions kept for a project go once its root is gone; those of a project that is there, or that do not say
// their project, stay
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
}
