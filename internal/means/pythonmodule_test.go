package means

import (
	"reflect"
	"testing"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// Jean Zay's H100 tree, as errand writes it ( ADR 0057, step 6 )
var jeanZayModules = []project.Module{
	{Name: "cuda/13.2.1", Seen: true, Provides: []project.Provided{{Tool: "Cuda", Version: "13.2"}}},
	{Name: "python/3.12.2", Seen: true, Provides: []project.Provided{{Tool: "Python", Version: "3.12.2"}}},
	{Name: "pytorch-gpu/py3/2.5.0", Seen: true, Provides: []project.Provided{{Tool: "Python", Version: "3.12.7",
		Packages: map[string]string{"torch": "2.5.0", "numpy": "1.26.4"}}}},
	{Name: "pytorch-gpu/py3/2.13.0", Seen: true, Provides: []project.Provided{{Tool: "Python", Version: "3.12.13",
		Packages: map[string]string{"torch": "2.13.0+cu132", "numpy": "2.4.4"}}}},
}

// jeanZay: a place with no internet that runs images, whose modules are those above
func jeanZay(s *shelf) Place {
	p := place(Facts{System: "linux", Arch: "x86_64", Images: "singularity", Cards: 4, Card: Card{"sm90", 80, "13.2"}}, "jz")
	p.Images = Imaging{Builder: func(Facts) (Builder, error) { return Builder{Name: "lmo"}, nil }}
	p.Modules, p.First, p.Tools = func() []project.Module { return jeanZayModules }, []string{"arch/h100"}, s
	return p
}

func pythonEnv(t *testing.T, python, pip string) project.Env {
	return envOf(t, tools(`{ "tool": "Python", "said": "Python( '`+python+`' )", "python": "`+python+`", "pip": `+pip+` }`))
}

// the module that provides the framework packages asked, at the versions asked, comes first, the newest of them; what it lacks is
// resolved for its Python, and the wheels of what it has left out
func TestPythonFromAModuleOfTheCluster(t *testing.T) {
	s := &shelf{locked: map[string]layer.LockedTool{}, pypi: []layer.Wheel{{Name: "matplotlib", Version: "3.11.2", URL: "https://f/m.whl", SHA256: "aa"},
		{Name: "numpy", Version: "2.4.4", URL: "https://f/n.whl", SHA256: "bb"}}}
	jz := jeanZay(s)
	got, err := Lower("torch", pythonEnv(t, "3.12", `[ "torch", "matplotlib" ]`), jz)
	if err != nil || got.InImage || len(got.Stack) != 2 {
		t.Fatalf("%v %v %v", got.Stack, got.InImage, err)
	}
	load, venv := got.Stack[0], got.Stack[1]
	if !reflect.DeepEqual(load.Strings("names"), []string{"arch/h100", "pytorch-gpu/py3/2.13.0"}) {
		t.Errorf("loaded: %v", load)
	}
	if venv.Type() != "ModuleVenv" || venv.String("module") != "pytorch-gpu/py3/2.13.0" || venv.String("python") != "3.12.13" ||
		!reflect.DeepEqual(venv.Strings("pip"), []string{"torch", "matplotlib"}) {
		t.Errorf("the venv: %v", venv)
	}
	if wheels := layer.ModuleVenvWheels(venv); len(wheels) != 1 || wheels[0].Name != "matplotlib" {
		t.Errorf("what the module has is not fetched: %v", wheels)
	}
	asked := s.wheels[0]
	if asked.Python != "3.12.13" || asked.Platform != "x86_64-manylinux_2_28" || asked.Provided["torch"] != "2.13.0+cu132" {
		t.Errorf("asked of PyPI: %+v", asked)
	}
	kept := s.locked[pythonKey(pythonEnv(t, "3.12", `[ "torch", "matplotlib" ]`).Asks.Tools[0])].Over["pytorch-gpu/py3/2.13.0"]
	if kept.Asked != asked.Key() || len(kept.Wheels) != 1 {
		t.Errorf("kept: %+v", s.locked)
	}
	// kept: PyPI is not asked again
	if _, err := Lower("torch", pythonEnv(t, "3.12", `[ "torch", "matplotlib" ]`), jz); err != nil || len(s.wheels) != 1 {
		t.Errorf("asked again: %v %v", s.wheels, err)
	}
}

// the versions asked choose among the modules; where none suits, errand's own environment, in an image there
func TestWhichModuleOfPython(t *testing.T) {
	for _, c := range []struct {
		python, pip, module string
	}{
		{"3.12", `[ "torch==2.5.0" ]`, "pytorch-gpu/py3/2.5.0"},
		{"3.12", `[ "torch>=2.5,<2.6", "numpy<2" ]`, "pytorch-gpu/py3/2.5.0"},
		{"3.12.13", `[ "torch" ]`, "pytorch-gpu/py3/2.13.0"},
		{"3.12", `[ "numpy" ]`, "pytorch-gpu/py3/2.13.0"},
		{"3.12", `[ "torch>=3" ]`, ""},
		{"3.13", `[ "torch" ]`, ""},
		{"3.12", `[ "jax" ]`, ""},
		{"3.12", `[ "scipy" ]`, ""}, // ( nothing of a framework: errand's own )
	} {
		got, err := Lower("e", pythonEnv(t, c.python, c.pip), jeanZay(&shelf{locked: map[string]layer.LockedTool{}}))
		module := ""
		if err == nil && got.Stack[0].Type() == "ModuleLoad" {
			module = got.Stack[0].Strings("names")[1]
		}
		if err != nil || module != c.module || got.InImage != (c.module == "") {
			t.Errorf("%s %s: %q %v %v", c.python, c.pip, module, got.InImage, err)
		}
	}
}

// the module taken before is taken again, until `errand setup --update`, under a name of what is asked; `via = "image"` says errand's own
func TestTheModuleOfPythonKeptOrNot(t *testing.T) {
	env := pythonEnv(t, "3.12", `[ "torch" ]`)
	s := &shelf{locked: map[string]layer.LockedTool{pythonKey(env.Asks.Tools[0]): {Over: map[string]layer.OverModule{"pytorch-gpu/py3/2.5.0": {Asked: "before"}}}}}
	got, err := Lower("e", env, jeanZay(s))
	if err != nil || got.Stack[1].String("module") != "pytorch-gpu/py3/2.5.0" || len(s.wheels) != 1 {
		t.Errorf("kept: %v %v %v", got.Stack, s.wheels, err)
	}
	jz := jeanZay(&shelf{locked: map[string]layer.LockedTool{}})
	jz.Images.Machine = "image"
	if got, err = Lower("e", env, jz); err != nil || !got.InImage {
		t.Errorf("via image: %v %v", got.Stack, err)
	}
	// what needs conda is not had over a module
	conda := envOf(t, tools(`{ "tool": "Python", "said": "Python( '3.12' )", "python": "3.12", "pip": [ "torch" ] }`, `{ "tool": "Packages", "packages": [ "gmp" ] }`))
	if got, err = Lower("e", conda, jeanZay(&shelf{locked: map[string]layer.LockedTool{}})); err != nil || !got.InImage {
		t.Errorf("with conda: %v %v", got.Stack, err)
	}
}

// what the project works on is in the venv, and what it needs is asked of PyPI, not itself
func TestWhatOneWorksOnOverAModule(t *testing.T) {
	s := &shelf{locked: map[string]layer.LockedTool{}}
	jz := jeanZay(s)
	jz.Root = written(t, map[string]string{"pyproject.toml": "[project]\nname = \"waves\"\ndependencies = [ \"scipy\" ]\n"})
	env := envOf(t, tools(`{ "tool": "Python", "said": "Python( '3.12' )", "python": "3.12", "pip": [ "torch" ], "develop": [ "." ] }`))
	got, err := Lower("e", env, jz)
	if err != nil || len(got.Stack) != 2 {
		t.Fatalf("%v %v", got.Stack, err)
	}
	if venv := got.Stack[1]; !reflect.DeepEqual(venv.Strings("develop"), []string{"."}) || !reflect.DeepEqual(venv.Strings("pip"), []string{"scipy", "torch"}) {
		t.Errorf("%v", venv)
	}
	if !reflect.DeepEqual(s.wheels[0].Pip, []string{"scipy", "torch"}) {
		t.Errorf("asked of PyPI: %v", s.wheels[0].Pip)
	}
}

func TestARequirementOfPip(t *testing.T) {
	for said, want := range map[string][2]string{"torch": {"torch", ""}, "Torch >= 2.5, <3": {"torch", ">=2.5,<3"}, "jax[cuda13]==0.9": {"jax", "==0.9"},
		"numpy ; python_version < '3.13'": {"numpy", ""}, "scikit_learn": {"scikit-learn", ""}} {
		if name, version := Requirement(said); name != want[0] || version != want[1] {
			t.Errorf("%q: %q %q", said, name, version)
		}
	}
}

// two environments that ask the same Python of pip differently are not kept under one name
func TestWhatCompletesAPythonIsKeptByWhatIsAsked(t *testing.T) {
	torch, jax := pythonEnv(t, "3.12", `[ "torch" ]`).Asks.Tools[0], pythonEnv(t, "3.12", `[ "jax" ]`).Asks.Tools[0]
	if pythonKey(torch) == pythonKey(jax) || pythonKey(torch) != pythonKey(pythonEnv(t, "3.12", `[ "torch" ]`).Asks.Tools[0]) {
		t.Errorf("%s %s", pythonKey(torch), pythonKey(jax))
	}
}
