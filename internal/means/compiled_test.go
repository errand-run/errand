package means

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

const cppAsked = `{ "tools": [
	{ "tool": "Python", "said": "Python( '3.13' )", "python": "3.13", "pip": [ "numpy" ] },
	{ "tool": "Cpp", "said": "Cpp( 23 )", "norm": 23, "packages": [ "cxx-compiler" ], "programs": { "CC": "cc", "CXX": "c++" },
	  "vars": { "CXXFLAGS": "-std=c++23" } %s } ] }`

// lowered: an environment asking for C++ 23, on a place of these compilers and modules -> its layers' types, and its variables
func lowered(t *testing.T, compiler string, installed []project.Installed, modules []project.Module, image bool) ([]string, map[string]any) {
	t.Helper()
	e := envOf(t, fmt.Sprintf(cppAsked, compiler))
	at := place(Facts{System: "linux", Arch: "x86_64", Installed: installed})
	at.Modules = func() []project.Module { return modules }
	if image {
		e.Asks.Via, at.Images.Command = "image", "image"
		at.Facts = func() (Facts, error) {
			return Facts{System: "linux", Arch: "x86_64", Installed: installed, Images: "apptainer"}, nil
		}
	}
	got, err := Lower("e", e, at)
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	vars := map[string]any{}
	for _, l := range got.Stack {
		types = append(types, l.Type())
		if v, ok := l["values"].(map[string]any); ok {
			vars = v
		}
	}
	return types, vars
}

// C++ takes the machine's compiler that accepts its norm, else a module's, else errand's; not in an image
func TestTheCompilerIsTheMachines(t *testing.T) {
	gcc13 := project.Installed{Kind: "Compiler", Name: "g++", Path: "/usr/bin/g++", Version: "13.3.0", Cpp: 23, C: 17}
	types, vars := lowered(t, "", []project.Installed{gcc13}, nil, false)
	if !reflect.DeepEqual(types, []string{"Uv", "Vars"}) || vars["CXX"] != "/usr/bin/g++" || vars["CC"] != "/usr/bin/gcc" || vars["ERRAND_CXX_KIND"] != "gcc" {
		t.Errorf("the machine's: %v %v", types, vars)
	}
	old := gcc13
	old.Cpp = 20
	if types, vars = lowered(t, "", []project.Installed{old}, nil, false); types[0] != "Micromamba" || vars["CXX"] != nil {
		t.Errorf("one that does not accept the norm: %v %v", types, vars)
	}
	gcc14 := project.Module{Name: "gcc/14.2.0", Seen: true, Provides: []project.Provided{{Tool: "Compiler", Name: "g++", Version: "14.2.0", Cpp: 26, C: 23}}}
	types, vars = lowered(t, `, "compiler": "gcc >= 14"`, []project.Installed{gcc13}, []project.Module{gcc14}, false)
	if !reflect.DeepEqual(types, []string{"ModuleLoad", "Uv", "Vars"}) || vars["CXX"] != "g++" {
		t.Errorf("one asked for, from a module: %v %v", types, vars)
	}
	if types, _ = lowered(t, `, "compiler": "clang"`, []project.Installed{gcc13}, []project.Module{gcc14}, false); types[0] != "Micromamba" {
		t.Errorf("a family the machine has not: %v", types)
	}
	if types, vars = lowered(t, "", []project.Installed{gcc13}, nil, true); types[0] != "Micromamba" || vars["CXX"] != nil {
		t.Errorf("in an image: %v %v", types, vars)
	}
}
