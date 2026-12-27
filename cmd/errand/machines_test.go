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
	if err := os.WriteFile(filepath.Join(user, "errand-conf.py"), []byte(`import errand
from errand import layers, stacks
errand.add_machine( "box", access = errand.Ssh( hostname = "nowhere" ) )
errand.add_machine( "far", access = errand.Ssh( hostname = "nowhere" ) )
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "errand-conf.py"), []byte(`import errand
from errand import layers, stacks
errand.add_machine( "box", access = errand.Ssh() )
`), 0o644); err != nil {
		t.Fatal(err)
	}
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "plain" ] = stacks.Stack( [ layers.Vars( { "WHERE": "plain" } ) ] )
errand.envs[ "there" ] = stacks.Stack( [ errand.Ssh( host = "box" ) ] )
errand.project( default_env = "plain" )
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
	if err := os.WriteFile(filepath.Join(base, "errand-conf.py"), []byte("import errand\nfrom errand import layers, stacks\nerrand.add_machine( 'box', access = errand.Ssh() )\n"), 0o644); err != nil {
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

// ADR 0053: a run asked to be scratch leaves no directory when nothing came of it but what it printed
func TestAScratchRunLeavesNoDirectory(t *testing.T) {
	p := newPlace(t)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.envs[ 'box' ] = stacks.Stack( [ errand.Ssh( host = 'box' ) ] )\nerrand.project( default_env = 'local' )\n")
	over := func() int { // the directories of runs over there
		n := 0
		_ = filepath.Walk(p.far, func(path string, info os.FileInfo, err error) error {
			if err == nil && info.Name() == "launch.json" && strings.Contains(path, "/runs/") {
				n++
			}
			return nil
		})
		return n
	}
	leaves := func() int {
		n := 0
		_ = filepath.Walk(filepath.Join(p.outputs(), "runs"), func(path string, info os.FileInfo, err error) error {
			if err == nil && info.Name() == "launch.json" {
				n++
			}
			return nil
		})
		return n
	}
	keep := p.errand("", "run", "sh", "-c", "echo kept")
	if keep.code != 0 || leaves() != 1 {
		t.Fatalf("a run: exit %d, %d directories, %q", keep.code, leaves(), keep.err)
	}
	// what it printed, and nothing else: no directory, and the code is the run's
	if o := p.errand("", "run", "--scratch", "sh", "-c", "echo hi"); o.code != 0 || o.out != "hi\n" || leaves() != 1 {
		t.Errorf("scratch: exit %d, %q %q, %d directories", o.code, o.out, o.err, leaves())
	}
	if o := p.errand("", "run", "--scratch", "sh", "-c", "echo bad >&2; exit 3"); o.code != 3 || !strings.Contains(o.err, "bad") || leaves() != 1 {
		t.Errorf("scratch, failing: exit %d, %q %q, %d directories", o.code, o.out, o.err, leaves())
	}
	// elsewhere, the one over there goes too, and one that is not scratch is there on both sides
	if o := p.errand("", "run", "--env", "box", "sh", "-c", "echo there"); o.code != 0 || o.out != "there\n" || leaves() != 2 || over() != 1 {
		t.Fatalf("a run on a machine: exit %d, %q %q, %d here, %d there", o.code, o.out, o.err, leaves(), over())
	}
	if o := p.errand("", "run", "--scratch", "--env", "box", "sh", "-c", "echo gone"); o.code != 0 || o.out != "gone\n" || leaves() != 2 || over() != 1 {
		t.Errorf("scratch on a machine: exit %d, %q %q, %d here, %d there", o.code, o.out, o.err, leaves(), over())
	}
	// a file in its outputs is something came of it
	if o := p.errand("", "run", "--scratch", "-o", "sh", "-c", `echo x > "$ERRAND_OUT_DIR/f.txt"`); o.code != 0 || leaves() != 3 {
		t.Errorf("scratch, with a file: exit %d, %q %q, %d directories", o.code, o.out, o.err, leaves())
	}
	// nobody follows a batch run to see that nothing came of it
	if o := p.errand("", "run", "--scratch", "--batch", "true"); o.code != 2 || !strings.Contains(o.err+o.out, "--scratch with --batch") {
		t.Errorf("scratch, batch: exit %d, %q %q", o.code, o.out, o.err)
	}
	// and the siblings' summary and `latest` say what is left
	if _, err := os.Stat(keep.leaf); err != nil {
		t.Errorf("the run before it is still there: %v", err)
	}
}
