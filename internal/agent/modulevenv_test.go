package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// A venv over the Python of a module: made in the store, what pip is asked installed without the network, what one works on found;
// a run in it has its interpreter. Here, the Python of the PATH stands for the module's
func TestAVenvOverAModulesPython(t *testing.T) {
	said, err := exec.Command("python", "-c", "import platform; print( platform.python_version() )").Output()
	if err != nil {
		t.Skip("no python on the PATH")
	}
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	t.Setenv("ERRAND_INSTANCE", "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src", "waves"), 0o755); err != nil {
		t.Fatal(err)
	}
	venv := project.Layer{"type": "ModuleVenv", "name": "e", "module": "python/x", "python": strings.TrimSpace(string(said)),
		"pip": []any{"pip"}, "develop": []any{"."}} // ( pip is there already: nothing is fetched )
	s := setting{root: root, outputs: t.TempDir(), environ: os.Environ(), say: func(string) {}}
	stack := []project.Layer{venv}
	if err := ensure(stack, s); err != nil {
		t.Fatal(err)
	}
	prefix := layer.ModuleVenvPrefix(venv, root)
	if !complete(prefix) || stateOf(stack, s) != "ok" {
		t.Fatalf("%s is not complete", prefix)
	}
	c, err := layer.Wrap(stack, layer.Command{Argv: []string{"python", "-c", "import sys, waves; print( sys.prefix )"}}, s.ctx())
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(c.Argv[0], c.Argv[1:]...).CombinedOutput()
	real, _ := filepath.EvalSymlinks(prefix) // ( /var is /private/var on macOS )
	if err != nil || strings.TrimSpace(string(out)) != real {
		t.Errorf("a run in it: %s %v", out, err)
	}
	// the module's Python changed: chosen again
	venv["python"] = "2.7.18"
	if err := ensure([]project.Layer{venv}, s); err == nil || !strings.Contains(err.Error(), "errand setup --update") {
		t.Errorf("%v", err)
	}
}

// what the module has is not fetched: at the version resolved, or with no version asked
func TestTheWheelsTheModuleHasNot(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	wheel := func(name, version string) map[string]any {
		return map[string]any{"name": name, "version": version, "url": "https://nowhere.invalid/" + name + ".whl", "sha256": strings.Repeat("0", 64)}
	}
	l := project.Layer{"type": "ModuleVenv", "pip": []any{"scipy", "torch>=2"}, "wheels": []any{wheel("scipy", "1.16.0"), wheel("torch", "2.13.0")}}
	x := moduleVenv{setting: setting{say: func(string) {}}, a: layer.Artefact{Layer: l}}
	has := project.Provided{Tool: "Python", Packages: map[string]string{"scipy": "1.14.1", "torch": "2.13.0+cu132"}}
	if err := x.wheelhouse(filepath.Join(t.TempDir(), "wheels"), has); err != nil {
		t.Errorf("fetched: %v", err)
	}
}
