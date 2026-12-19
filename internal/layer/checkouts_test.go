package layer

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

func putFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func namesOf(took []Checkout) string {
	var out []string
	for _, c := range took {
		out = append(out, c.Name)
	}
	return strings.Join(out, " ")
}

func TestAnEnvironmentTakesTheCheckoutsItNeeds(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "app")
	at := func(p string) string { return filepath.Join(top, filepath.FromSlash(p)) }
	putFile(t, at("app/pyproject.toml"), "[project]\nname = \"app\"\ndependencies = [ \"Kit_Lib>=2\", \"numpy\" ]\n[build-system]\nrequires = [ \"hatchling\" ]\n")
	putFile(t, at("kit/pyproject.toml"), "[project]\nname = \"kit-lib\"\ndependencies = [ \"loom-ffi[cuda] ; python_version > '3'\" ]\n")
	putFile(t, at("loom/pyproject.toml"), "[project]\nname = \"loom-ffi\"\ndependencies = [ \"rich\" ]\n[project.optional-dependencies]\ncuda = [ \"cupy\" ]\n")
	putFile(t, at("crate/Cargo.toml"), "[package]\nedition = \"2021\"\nname = \"fast-math\"\n\n[dependencies]\nname = \"not-this\"\n")
	putFile(t, at("other/pyproject.toml"), "[project]\nname = \"other\"\n")
	doc := &project.Document{Root: root, Uses: []string{"fast-math", "nowhere"}, Checkouts: []project.Checkout{{Path: at("kit")}, {Path: at("loom"), Name: "loom"},
		{Path: at("crate")}, {Path: at("other")}, {Path: root}, {Path: at("gone")}}}
	uv := project.Layer{"type": "Uv", "name": "app", "project": "."}
	e, took, said := CheckoutsOf(doc).Dress(project.Env{Stack: []project.Layer{{"type": "Ssh", "host": "far"}, uv}})
	if got := namesOf(took); got != "fast-math kit-lib loom" {
		t.Errorf("taken: %s", got)
	}
	if len(said) != 1 || !strings.Contains(said[0], `errand.uses( "nowhere" )`) {
		t.Errorf("said: %q", said)
	}
	if got := e.Stack[1].Strings("develop"); !reflect.DeepEqual(got, []string{"../kit", "../loom[cuda]"}) {
		t.Errorf("develop: %v", got)
	}
	if got := e.Stack[0].Strings("also"); !reflect.DeepEqual(got, []string{"../crate", "../kit", "../loom"}) {
		t.Errorf("what goes with the project: %v", got)
	}
	if got := fmt.Sprint(e.Stack[2]["values"]); got != "map[ERRAND_CHECKOUT_FAST_MATH:{root}/../crate]" {
		t.Errorf("the variable: %s", got)
	}
	if uv["develop"] != nil {
		t.Error("the declaration itself was changed")
	}
	// what the checkouts need is in the environment, they are not
	d, err := DeclarationOf(e.Stack[1], root)
	if err != nil || !reflect.DeepEqual(d.Pip, []string{"cupy", "hatchling", "numpy", "rich"}) {
		t.Errorf("%v %v", d.Pip, err)
	}
}

func TestACheckoutAskedInThePipPartIsNotFetched(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "app")
	putFile(t, filepath.Join(root, "requirements.txt"), "loom-ffi==0.3\n")
	putFile(t, filepath.Join(top, "loom", "pyproject.toml"), "[project]\nname = \"loom-ffi\"\n")
	doc := &project.Document{Root: root, Checkouts: []project.Checkout{{Path: filepath.Join(top, "loom")}}}
	for _, l := range []project.Layer{{"type": "Micromamba", "python": "3.12", "pip": []any{"loom-ffi", "numpy"}},
		{"type": "Micromamba", "python": "3.12", "requirements": "requirements.txt", "pip": []any{"numpy"}}} {
		e, took, _ := CheckoutsOf(doc).Dress(project.Env{Stack: []project.Layer{l}})
		d, err := DeclarationOf(e.Stack[0], root)
		if err != nil || len(took) != 1 || !reflect.DeepEqual(d.Pip, []string{"numpy"}) {
			t.Errorf("%v %v %v", took, d.Pip, err)
		}
	}
	// an environment of the user's is used as it is
	if e, took, _ := CheckoutsOf(doc).Dress(project.Env{Stack: []project.Layer{{"type": "Micromamba", "name": "mine"}}}); len(took) > 0 || e.Stack[0]["develop"] != nil {
		t.Errorf("%v %v", e, took)
	}
}

func TestACheckoutThatHoldsTheProject(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "examples")
	putFile(t, filepath.Join(top, "pyproject.toml"), "[project]\nname = \"loom-ffi\"\n")
	putFile(t, filepath.Join(root, "x.py"), "")
	doc := &project.Document{Root: root, Checkouts: []project.Checkout{{Path: top}}}
	uv := project.Layer{"type": "Uv", "pip": []any{"loom-ffi"}}
	if e, took, said := CheckoutsOf(doc).Dress(project.Env{Stack: []project.Layer{uv}}); len(took) != 1 || len(said) != 0 || e.Stack[0].Strings("develop")[0] != ".." {
		t.Errorf("here: %v %v %v", e, took, said)
	}
	if e, took, said := CheckoutsOf(doc).Dress(project.Env{Stack: []project.Layer{{"type": "Ssh"}, uv}}); len(took) != 0 || len(said) != 1 || e.Stack[1]["develop"] != nil {
		t.Errorf("over there: %v %v %v", e, took, said)
	}
}

// On the Windows errand boots, a checkout leaves pip for develop, found on PYTHONPATH there; what it needs stays in pip. Before, pip
// asked the index for sviz, which is not published, and the setup of the Windows failed.
func TestOnWindowsACheckoutLeavesPipForDevelop(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "app")
	at := func(p string) string { return filepath.Join(top, filepath.FromSlash(p)) }
	putFile(t, at("app/pyproject.toml"), "[project]\nname = \"app\"\n")
	putFile(t, at("viz/pyproject.toml"), "[project]\nname = \"sviz\"\ndependencies = [ \"pillow\" ]\n")
	putFile(t, at("loom/pyproject.toml"), "[project]\nname = \"loom-ffi\"\ndependencies = [ \"numpy\" ]\n[project.optional-dependencies]\ncuda = [ \"cupy\" ]\n")
	doc := &project.Document{Root: root, Checkouts: []project.Checkout{{Path: at("viz")}, {Path: at("loom")}}}
	asks := &project.Asks{Tools: []project.Tool{{Tool: "Python", Pip: []any{"numpy", "loom-ffi[cuda]", "sviz", "jax==0.10.2"}}, {Tool: "Cpp"}}}
	got, took := CheckoutsOf(doc).DevelopOnWindows(asks)
	if namesOf(took) != "loom-ffi sviz" {
		t.Errorf("taken: %s", namesOf(took))
	}
	py := got.Tools[0]
	if fmt.Sprint(py.Pip) != "[numpy jax==0.10.2 cupy pillow]" || fmt.Sprint(py.Develop) != "[../loom[cuda] ../viz]" {
		t.Errorf("pip %v, develop %v", py.Pip, py.Develop)
	}
	if fmt.Sprint(asks.Tools[0].Pip) != "[numpy loom-ffi[cuda] sviz jax==0.10.2]" {
		t.Error("the declaration itself was changed")
	}
}
