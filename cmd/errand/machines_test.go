package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ADR 0052: machines are declared once, by the user and in the directories above a project; `--on` puts an environment on them
func TestAnEnvironmentRunsOnAMachine(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	base := filepath.Dir(p.root)
	user := filepath.Join(base, "config", "errand")
	_ = os.MkdirAll(user, 0o755)
	// the user's file: two machines, one of them the same machine the directory above says differently
	if err := os.WriteFile(filepath.Join(user, "errand-machines.py"), []byte(`import errand
errand.machines[ "box" ] = [ errand.Ssh( host = "nowhere" ) ]
errand.machines[ "far" ] = [ errand.Ssh( host = "nowhere" ) ]
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "errand-machines.py"), []byte(`import errand
errand.machines[ "box" ] = [ errand.Ssh( host = "box" ) ]
`), 0o644); err != nil {
		t.Fatal(err)
	}
	p.write("errand-envs.py", `import errand
errand.envs[ "plain" ] = errand.Env( [ errand.Vars( { "WHERE": "plain" } ) ] )
errand.envs[ "there" ] = errand.Env( [ errand.Ssh( host = "box" ) ] )
errand.default_env = "plain"
`)

	// the nearest declaration of a machine wins: `box` is the directory's, not the user's
	o := p.errand("", "run", "--env", "plain", "--on", "box", "sh", "-c", "echo $WHERE")
	if o.code != 0 || o.out != "plain\n" {
		t.Fatalf("an environment on a machine: exit %d, %q %q", o.code, o.out, o.err)
	}
	if !strings.Contains(o.leaf, "box-plain@") {
		t.Errorf("the run is filed under the pair's name: %s", o.leaf)
	}
	if got := read(t, filepath.Join(p.far, "log")); !strings.Contains(got, "box:") {
		t.Errorf("it went to the machine of the directory above: %q", got)
	}

	// without an environment, the project's default
	if o := p.errand("", "run", "--on", "box", "sh", "-c", "echo $WHERE"); o.code != 0 || o.out != "plain\n" || !strings.Contains(o.leaf, "box-plain@") {
		t.Errorf("the default environment: exit %d, %q %q, %s", o.code, o.out, o.err, o.leaf)
	}

	// a machine nobody declared says which are
	if o := p.errand("", "run", "--on", "mars", "true"); o.code == 0 || !strings.Contains(o.err+o.out, `no machine "mars": declared are box, far`) {
		t.Errorf("an unknown machine: exit %d, %q %q", o.code, o.out, o.err)
	}
	// an environment that already says where it runs is not put somewhere else
	if o := p.errand("", "run", "--env", "there", "--on", "box", "true"); o.code == 0 || !strings.Contains(o.err+o.out, "already says where it runs") {
		t.Errorf("an environment with its own machine: exit %d, %q %q", o.code, o.out, o.err)
	}
	// and the machine alone is this machine as it is there
	if o := p.errand("", "run", "--env", "local", "--on", "box", "sh", "-c", "echo [$WHERE]"); o.code != 0 || o.out != "[]\n" {
		t.Errorf("the machine alone: exit %d, %q %q", o.code, o.out, o.err)
	}

	// `envs` lists the machines, and what is on one
	if o := p.errand("", "envs"); o.code != 0 || !strings.Contains(o.out, "machines, for `--on NAME`") || !strings.Contains(o.out, "box") || !strings.Contains(o.out, "far") {
		t.Errorf("envs: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o := p.errand("", "envs", "--on", "box"); o.code != 0 || !strings.Contains(o.out, "box-plain") || strings.Contains(o.out, "box-there") {
		t.Errorf("envs --on box: exit %d, %q %q", o.code, o.out, o.err)
	}
}

// a directory above that only holds machines is not a project: what is below it keeps its own root; and a command that
// asks for a machine reads them where no project file is
func TestMachinesAloneMakeNoProject(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	base := filepath.Dir(p.root)
	if err := os.WriteFile(filepath.Join(base, "errand-machines.py"), []byte("import errand\nerrand.machines[ 'box' ] = [ errand.Ssh( host = 'box' ) ]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.write("a.sh", "echo hi\n")
	if o := p.errand("", "run", "--on", "box", "sh", "a.sh"); o.code != 0 || o.out != "hi\n" {
		t.Fatalf("on a machine, with no project file: exit %d, %q %q", o.code, o.out, o.err)
	}
	if got := read(t, filepath.Join(p.far, "log")); !strings.Contains(got, "box:") {
		t.Errorf("it reached the machine: %q", got)
	}
	// the project is the directory it was typed in, not the one with the machines
	if o := p.errand("", "run", "sh", "a.sh"); o.code != 0 || !strings.Contains(o.leaf, filepath.Base(p.root)) && !strings.Contains(o.leaf, "proj") {
		t.Errorf("the root: exit %d, %q %q, %s", o.code, o.out, o.err, o.leaf)
	}
}
