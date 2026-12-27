package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
)

// ADR 0054: where nobody declared an environment, the project's own files say it, here and on a machine
func TestAnEnvironmentIsDeducedFromTheProject(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	tools := p.uvTool()
	log := func() string { return read(t, filepath.Join(tools, "uv.log")) }
	if err := os.WriteFile(filepath.Join(filepath.Dir(p.root), "errand-conf.py"), []byte("import errand\nfrom errand import layers, stacks\nerrand.add_machine( 'box', access = errand.Ssh() )\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(p.root)
	p.write("pyproject.toml", "[project]\nname = 'it'\nversion = '0'\nrequires-python = '>=3.10'\ndependencies = [ 'scipy' ]\n")
	p.write("job.py", "pass\n")

	o := p.errand("", "run", "-q", "job.py")
	if o.code != 0 || !strings.HasPrefix(o.out, "the venv's python: ") || strings.Contains(o.err, "written into "+layer.LockName) || kit.IsFile(filepath.Join(p.root, layer.LockName)) {
		t.Fatalf("here: exit %d, %q %q", o.code, o.out, o.err)
	}
	if !strings.Contains(o.leaf, "-"+name+"@") {
		t.Errorf("filed under the project's name: %s", o.leaf)
	}
	if o = p.errand("", "envs"); !strings.Contains(o.out, "from pyproject.toml  <- default") || !strings.Contains(o.out, " ok ") {
		t.Errorf("envs: %q %q", o.out, o.err)
	}
	o = p.errand("", "run", "--on", "box", "job.py")
	if o.code != 0 || !strings.HasPrefix(o.out, "the venv's python: ") || !strings.Contains(o.leaf, "box-"+name+"@") {
		t.Fatalf("on a machine: exit %d, %q %q %s", o.code, o.out, o.err, o.leaf)
	}
	if got, _ := filepath.Glob(filepath.Join(p.farCache(), "envs", "uv", "*", "installed")); len(got) != 1 {
		t.Errorf("built over there: %v", got)
	}
	// this machine as it is, still
	if o = p.errand("", "run", "--env", "local", "sh", "-c", "echo hi"); o.code != 0 || o.out != "hi\n" {
		t.Errorf("local: exit %d, %q %q", o.code, o.out, o.err)
	}

	// a project below one that declares environments: its file is nearer, and its lock is beside it
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.envs[ 'top' ] = stacks.Stack( [ layers.Vars( { 'WHERE': 'top' } ) ] )\n")
	p.write("sub/pyproject.toml", "[project]\nname = 'sub'\nversion = '0'\ndependencies = [ 'sympy' ]\n[project.optional-dependencies]\ntest = [ 'pytest' ]\n")
	p.write("sub/uv.lock", "version = 1\n")
	before := p.root
	if o = p.errand("", "run", "sh", "-c", "echo $WHERE"); o.out != "top\n" {
		t.Errorf("the root's own: %q %q", o.out, o.err)
	}
	p.root = filepath.Join(before, "sub")
	p.write("job.py", "pass\n")
	o = p.errand("", "run", "-q", "job.py")
	p.root = before
	if o.code != 0 || !strings.HasPrefix(o.out, "the venv's python: ") || !strings.Contains(log(), "--extra test") {
		t.Errorf("the nearest file: exit %d, %q %q\n%s", o.code, o.out, o.err, log())
	}
}
