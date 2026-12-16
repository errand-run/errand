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

func TestTheProjectsFilesSayItsEnvironment(t *testing.T) {
	py := func(name, more string) string { return "[project]\nname = \"" + name + "\"\n" + more }
	above := func(root string) *Document { // what a directory above declares is there by its name
		d := empty(root)
		d.Envs["jax"] = Env{Above: filepath.Dir(root)}
		return d
	}
	for _, c := range []struct{ name, text, dflt, from string }{
		{"a", py("a", ""), "a", "pyproject.toml"},
		{"tools", "[tool.ruff]\nline-length = 120\n", "", ""}, // a file that only configures tools
		{"says", py("says", "[tool.errand]\nenv = \"jax\"\n"), "jax", ""},
	} {
		root := filepath.Join(t.TempDir(), c.name)
		put(t, filepath.Join(root, "pyproject.toml"), c.text)
		put(t, filepath.Join(root, "src", "x.py"), "")
		d := above(root)
		if err := d.Deduce(filepath.Join(root, "src")); err != nil || d.DefaultEnv != c.dflt {
			t.Errorf("%s: the default is %q ( %v )", c.name, d.DefaultEnv, err)
		}
		if c.from != "" && d.Envs[c.name].From != c.from {
			t.Errorf("%s: %+v", c.name, d.Envs)
		}
	}
	odd := t.TempDir()
	put(t, filepath.Join(odd, "pyproject.toml"), py("odd", "[tool.errand]\nenv = \"mars\"\n"))
	if err := empty(odd).Deduce(odd); err == nil || !strings.Contains(err.Error(), `no environment "mars"`) {
		t.Errorf("an environment nobody declared: %v", err)
	}
	// its errand-conf.py says where it runs: nothing is deduced
	put(t, filepath.Join(odd, "pyproject.toml"), py("odd", ""))
	d := empty(odd)
	d.DefaultEnv, d.Envs["gpu"] = "gpu", Env{}
	if err := d.Deduce(d.Root); err != nil || d.DefaultEnv != "gpu" || len(d.Envs) != 1 {
		t.Errorf("%v %+v", err, d.Envs)
	}
}
