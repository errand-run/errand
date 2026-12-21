package means

import (
	"reflect"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// the modules that carry a Python are known by their names
func TestTheModulesThatCarryAPython(t *testing.T) {
	for module, python := range map[string]bool{"python/3.12.2": true, "pytorch-gpu/py3/2.13.0": true, "tensorflow-gpu/py3/2.17.0": true,
		"anaconda-py3/2024.06": true, "jax-gpu/0.9": true, "pythia/1.0": false, "cuda/13.2.1": false} {
		named := false
		for _, p := range providersNamed(module) {
			named = named || reflect.DeepEqual(p.names, pythonModules)
		}
		if named != python {
			t.Errorf("%s: %v", module, named)
		}
	}
}

// what a module's Python says of itself is kept whole, and written with the framework packages only
func TestWhatAModulesPythonSays(t *testing.T) {
	said := "a profile says something\n" + `{ "version": "3.12.13", "packages": { "torch": "2.13.0", "NumPy": "2.4.4", "Jinja2": "3.1.6" } }`
	p, ok := PythonSaid(said)
	if !ok || p.Version != "3.12.13" || !reflect.DeepEqual(p.Packages, map[string]string{"torch": "2.13.0", "numpy": "2.4.4", "jinja2": "3.1.6"}) {
		t.Fatalf("%v %+v", ok, p)
	}
	if _, ok := PythonSaid("module: command not found"); ok {
		t.Error("a module that leads nowhere has a Python")
	}
	shown := asWritten([]project.Provided{p, {Tool: "Cuda", Version: "13.2"}})
	if !reflect.DeepEqual(shown[0].Packages, map[string]string{"torch": "2.13.0", "numpy": "2.4.4"}) || len(p.Packages) != 3 {
		t.Errorf("written: %+v, kept: %+v", shown, p)
	}
	m := project.Installed{Kind: "Module", Name: "pytorch-gpu/py3/2.13.0", Provides: shown[:1]}
	want := `errand.Module( "pytorch-gpu/py3/2.13.0", provides = [ errand.Python( "3.12.13", packages = { "numpy": "2.4.4", "torch": "2.13.0" } ) ] )`
	if got := m.Declared(); got != want {
		t.Errorf("written:\n %s\nnot\n %s", got, want)
	}
	if got := asWritten([]project.Provided{{Tool: "Python", Version: "3.12.2", Packages: map[string]string{"pip": "24.0"}}})[0]; got.Declared() != `errand.Python( "3.12.2" )` {
		t.Errorf("%s", got.Declared())
	}
}
