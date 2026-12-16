package project

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func put(t *testing.T, at, text string) string {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(at), 0o755)
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return at
}

func TestWhatAProjectNeedsToBeWorkedOn(t *testing.T) {
	p, err := ReadPyproject(put(t, filepath.Join(t.TempDir(), "pyproject.toml"), `[build-system]
requires = [ "hatchling" ]
[project]
name = "My_Lib"
requires-python = ">=3.11"
dependencies = [
  "numpy>=2",   # a comment
  "tomli; python_version < '3.11'",
]
[project.optional-dependencies]
test = [ "pytest" ]
dev  = [ "my-lib[test]", "ruff" ]
viz  = [ "matplotlib" ]
[dependency-groups]
lint = [ "mypy" ]
dev  = [ { include-group = "lint" }, "ipython" ]
[tool.errand]
env = "gpu"
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"numpy>=2", "tomli; python_version < '3.11'", "pytest", "ruff", "ipython", "mypy", "hatchling"}
	if got := p.ToWorkOnIt(); !reflect.DeepEqual(got, want) {
		t.Errorf("what it needs: %q", got)
	}
	if p.Requires != ">=3.11" || !p.Package || p.Env != "gpu" {
		t.Errorf("%+v", p)
	}
}

func TestACondaFileIsRead(t *testing.T) {
	dir := t.TempDir()
	c, err := readCondaEnv(put(t, filepath.Join(dir, "environment.yml"), `name: x   # a label
channels:
  - conda-forge
  - nodefaults
dependencies:
- python=3.12
- "numpy>=2"
- pip
- pip:
  - rich
  - -e ./lib
  - -r more.txt
- scipy
variables:
  A: "1"
`))
	if err != nil {
		t.Fatal(err)
	}
	if want := (condaEnv{channels: []string{"conda-forge"}, packages: []string{"numpy>=2", "python=3.12", "scipy"}, pip: []string{"rich"},
		develop: []string{"./lib"}, requirements: "more.txt", variables: map[string]string{"A": "1"}}); !reflect.DeepEqual(c, want) {
		t.Errorf("%+v", c)
	}
	if _, err := readCondaEnv(put(t, filepath.Join(dir, "odd.yml"), "dependencies: &a\n  - x\n")); err == nil || !strings.Contains(err.Error(), "odd.yml:1") {
		t.Errorf("what is not read is refused: %v", err)
	}
}

func TestTheNearestFileSaysTheEnvironment(t *testing.T) {
	root := t.TempDir()
	py := func(name string) string { return "[project]\nname = \"" + name + "\"\n" }
	put(t, filepath.Join(root, "a", "pyproject.toml"), py("a"))
	put(t, filepath.Join(root, "a", "src", "x.py"), "")
	put(t, filepath.Join(root, "mine", "pyproject.toml"), py("mine"))
	put(t, filepath.Join(root, "tools", "pyproject.toml"), "[tool.ruff]\nline-length = 120\n")
	put(t, filepath.Join(root, "here", "pyproject.toml"), py("here")+"[tool.errand]\nenv = \"local\"\n")
	put(t, filepath.Join(root, "odd", "pyproject.toml"), py("odd")+"[tool.errand]\nenv = \"mars\"\n")
	for _, c := range []struct{ cwd, dflt, from string }{
		{".", "jax", ""},
		{"a/src", "a", "a/pyproject.toml"},     // nearer than what the root declares
		{"mine", "jax", "mine/pyproject.toml"}, // the default already installs it: it is there, by its name
		{"tools", "jax", ""},                   // a file that only configures tools
		{"here", "local", ""},                  // the project says which
	} {
		d := empty(root)
		d.DefaultEnv = "jax"
		d.Envs["jax"] = Env{Stack: []Layer{{"type": "Micromamba", "name": "jax", "develop": []any{"mine[test]"}}}}
		if err := d.Deduce(filepath.Join(root, c.cwd)); err != nil {
			t.Fatal(c.cwd, err)
		}
		if d.DefaultEnv != c.dflt {
			t.Errorf("%s: the default is %s", c.cwd, d.DefaultEnv)
		}
		if c.from != "" && d.Envs[filepath.Base(filepath.Dir(c.from))].From != c.from {
			t.Errorf("%s: %+v", c.cwd, d.Envs)
		}
	}
	if err := empty(root).Deduce(filepath.Join(root, "odd")); err == nil || !strings.Contains(err.Error(), `no environment "mars"`) {
		t.Errorf("an environment nobody declared: %v", err)
	}
	// the project's own files declare where it runs: nothing is deduced
	d := empty(filepath.Join(root, "a"))
	d.DefaultEnv, d.Envs["gpu"] = "gpu", Env{}
	if err := d.Deduce(d.Root); err != nil || d.DefaultEnv != "gpu" || len(d.Envs) != 1 {
		t.Errorf("%v %+v", err, d.Envs)
	}
	// and no file declares anything: its directory is the root
	if got, declared := FindRoot(filepath.Join(root, "a", "src")); got != filepath.Join(root, "a") || declared {
		t.Errorf("the root: %s %v", got, declared)
	}
}
