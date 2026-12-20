package means

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/queue"
)

// a project that runs on Windows: the Windows a machine with QEMU boots, its Python, what pip installs in its image, what is worked
// on on PYTHONPATH, the norm of C++ as Visual Studio reads it; what cannot be there is left out, when it may be
func TestAnEnvironmentOnWindows(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := envOf(t, `{ "system": "windows", "tools": [
		{ "tool": "Python", "said": "Python( '3.13' )", "python": "3.13", "pip": [ "numpy", "jax>=0.7" ], "develop": [ ".", "../sviz[view]" ] },
		{ "tool": "Cpp", "said": "Cpp( 23 )", "packages": [ "cxx-compiler" ], "vars": { "CXXFLAGS": "-std=c++23" } },
		{ "tool": "Cuda", "said": "Cuda( optional = True )", "optional": true, "needs": "gpu", "gpu": true, "packages": [ "cuda-nvcc" ] } ],
		"vars": { "A": "1" } }`)
	e.Stack = []project.Layer{{"type": "Ssh", "host": "lmo"}}
	booting := place(Facts{System: "linux", Arch: "x86_64", Qemu: true, Internet: true}, "lmo")
	booting.Root, booting.Vars = root, map[string]any{"OF_LMO": "1"}
	got, err := Lower("win", e, booting)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Stack) != 3 || got.Stack[1].Type() != "Windows" || got.Stack[1]["python"] != project.GuestPython {
		t.Fatalf("%v", got.Stack)
	}
	provision := got.Stack[1].Strings("provision")
	if len(provision) != 1 || !strings.Contains(provision[0], `'C:\Program Files\Python313\python.exe' -m pip install --no-warn-script-location 'numpy' 'jax>=0.7'`) {
		t.Errorf("pip: %v", provision)
	}
	if !reflect.DeepEqual(got.Stack[1].Strings("also"), []string{"../sviz"}) {
		t.Errorf("also: %v", got.Stack[1]["also"])
	}
	vars, _ := got.Stack[2]["values"].(map[string]any)
	if !reflect.DeepEqual(vars, map[string]any{"PYTHONPATH": `{root}\src;{root}\..\sviz`, "CXXFLAGS": "/std:c++latest", "A": "1"}) {
		t.Errorf("vars: %v", vars)
	}
	if len(got.Without) != 1 || !strings.HasPrefix(got.Without[0], "Cuda( optional = True )") {
		t.Errorf("without: %v", got.Without)
	}
	if err := Suits(e, booting); err != nil {
		t.Errorf("suits: %v", err)
	}
	// a machine that cannot boot one, a module errand does not install there, a Python it does not know
	if _, err := Lower("win", e, none); !Unsuited(err) || !strings.Contains(err.Error(), "errand.Qemu()") {
		t.Errorf("no qemu: %v", err)
	}
	julia := envOf(t, `{ "system": "windows", "tools": [ { "tool": "Julia", "said": "Julia( )", "archive": { "url": "x" } } ] }`)
	if err := Suits(julia, booting); !Unsuited(err) || !strings.Contains(err.Error(), "not install on Windows yet") {
		t.Errorf("julia: %v", err)
	}
	if _, err := windowsPython("3.12"); err == nil {
		t.Error("3.12: a release is to be said")
	}
	if _, said := got.Stack[1]["cpus"]; said {
		t.Errorf("unsaid, the size is half of the machine that boots it, there: %v", got.Stack[1])
	}
	// asked by the command, of an environment that does not say it; the size the run asks
	e.Asks.System, booting.System, booting.Run = "", "windows", queue.Needs{CPUs: 8, RAM: 16384}
	if got, err = Lower("win", e, booting); err != nil || got.Stack[1].Type() != "Windows" || got.Stack[1]["cpus"] != 8.0 || got.Stack[1]["ram"] != "16384M" {
		t.Errorf("--system windows: %v %v", got.Stack, err)
	}
}

// clang on Windows: llvm-mingw installed in its image, the run told its compilers, the norm as clang reads it
func TestClangOnWindows(t *testing.T) {
	e := envOf(t, `{ "system": "windows", "tools": [
		{ "tool": "Python", "said": "Python( '3.13' )", "python": "3.13", "pip": [ "numpy" ] },
		{ "tool": "Cpp", "said": "Cpp( 23, compiler = 'clang' )", "compiler": "clang", "packages": [ "cxx-compiler" ], "vars": { "CXXFLAGS": "-std=c++23" } } ] }`)
	e.Stack = []project.Layer{{"type": "Ssh", "host": "lmo"}}
	got, err := Lower("win", e, place(Facts{System: "linux", Arch: "x86_64", Qemu: true, Internet: true}, "lmo"))
	if err != nil {
		t.Fatal(err)
	}
	provision := got.Stack[1].Strings("provision")
	if len(provision) != 2 || !strings.Contains(provision[0], "llvm-mingw-20261006-ucrt-x86_64.zip") || !strings.Contains(provision[1], "pip install") {
		t.Errorf("provision: %v", provision)
	}
	vars, _ := got.Stack[2]["values"].(map[string]any)
	if vars["CXX"] != `C:\errand\llvm-mingw\llvm-mingw-20261006-ucrt-x86_64\bin\clang++.exe` || vars["CXXFLAGS"] != "-std=c++23" || vars["ERRAND_CXX_KIND"] != "clang" {
		t.Errorf("vars: %v", vars)
	}
	gcc := envOf(t, `{ "system": "windows", "tools": [ { "tool": "Cpp", "said": "Cpp( 23, compiler = 'gcc' )", "compiler": "gcc" } ] }`)
	gcc.Stack = e.Stack
	if _, err := Lower("win", gcc, place(Facts{System: "linux", Arch: "x86_64", Qemu: true, Internet: true}, "lmo")); err == nil {
		t.Error("gcc on Windows")
	}
}

// the variants of an environment for Windows ( what the lock of micromamba holds ): none, and no panic -- there is no machine to ask
func TestNoVariantOfWindows(t *testing.T) {
	e := envOf(t, `{ "system": "windows", "tools": [ { "tool": "Python", "said": "Python( '3.13' )", "python": "3.13", "pip": [ "numpy" ] } ] }`)
	e.Stack = []project.Layer{{"type": "Ssh", "host": "lmo"}}
	if got, known := Variants("win", e); !known || len(got) != 0 {
		t.Errorf("%v %v", got, known)
	}
}
