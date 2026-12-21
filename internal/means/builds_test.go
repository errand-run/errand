package means

import (
	"reflect"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// a build is a layer after the environment, which its needs join; its branch is taken at a commit once, then kept; the layer
// names it by all that defines it: its recipe's contents, the processor when it is native, what it is built with
func TestABuildOfTheProject(t *testing.T) {
	s := &shelf{locked: map[string]layer.LockedTool{}}
	p := mac
	p.Tools, p.Root = s, written(t, map[string]string{"bench/build.sh": "cmake …\n", "pyproject.toml": ""})
	geogram := project.Tool{Tool: "Build", Said: "Build( 'geogram' )", Build: &project.BuildSaid{Name: "geogram", Variable: "GEOGRAM_DIR",
		Sources: project.Source{Git: "https://h/geogram.git", Submodules: true}, Also: map[string]project.Source{"lib/x": {Git: "https://h/x.git", Tag: "v1"}},
		Run: "bench/build.sh", Native: true, With: []project.Tool{{Tool: "Packages", Said: "Packages( 'cmake' )", Packages: []any{"cmake"}}}}}
	eigen := project.Tool{Tool: "Build", Said: "Build( 'eigen' )", Build: &project.BuildSaid{Name: "eigen", Variable: "EIGEN_DIR",
		Sources: project.Source{Archive: "https://h/eigen-3.4.0.tar.gz", SHA256: "8586"}}}
	env := project.Env{Asks: &project.Asks{Tools: []project.Tool{{Tool: "Python", Said: "Python( '3.13' )", Python: "3.13"}, geogram, eigen}}}
	got, err := Lower("e", env, p)
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, l := range got.Stack {
		types = append(types, l.Type())
	}
	if strings.Join(types, " ") != "Micromamba Build Build" || !reflect.DeepEqual(got.Stack[0].Strings("packages"), []string{"cmake"}) {
		t.Fatalf("%v", got.Stack)
	}
	g, e := got.Stack[1], got.Stack[2]
	sources := g["sources"].([]any)
	if sources[0].(map[string]any)["address"] != "git+https://h/geogram.git#commit=c0ffee0123456789&submodules=1" ||
		sources[1].(map[string]any)["at"] != "lib/x" || g.String("cpu") != "arm64 bf16 fp16 i8mm sme2" || g.String("recipe") == "" ||
		!reflect.DeepEqual(g.Strings("run"), []string{"{root}/bench/build.sh"}) || g.String("env") == "" || g.String("env") != e.String("env") {
		t.Errorf("geogram: %v", g)
	}
	if _, runs := e["run"]; runs || e["sources"].([]any)[0].(map[string]any)["sha256"] != "8586" {
		t.Errorf("eigen: %v", e)
	}
	if !reflect.DeepEqual(s.asked, []string{"git https://h/geogram.git", "git https://h/x.git tag v1"}) {
		t.Errorf("asked: %v", s.asked)
	}
	// kept: asked no more, and the same build
	id := layer.BuildID(g)
	if again, err := Lower("e", env, p); err != nil || len(s.asked) != 2 || layer.BuildID(again.Stack[1]) != id {
		t.Errorf("again: %v %v", s.asked, err)
	}
	// another recipe, another build
	p.Root = written(t, map[string]string{"bench/build.sh": "meson …\n", "pyproject.toml": ""})
	if other, _ := Lower("e", env, p); layer.BuildID(other.Stack[1]) == id {
		t.Error("a recipe changed, the same build")
	}
	if keys := ToolKeys(env, ""); !reflect.DeepEqual(keys, []string{pythonKey(env.Asks.Tools[0]), "git https://h/geogram.git", "git https://h/x.git tag v1"}) {
		t.Errorf("keys: %v", keys)
	}
}
