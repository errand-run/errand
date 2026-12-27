package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ADR 0056: the working copies one declares are taken in place of what is published, here and on a machine
func TestARunTakesTheCheckoutsItNeeds(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	base := filepath.Dir(p.root)
	put := func(rel, text string) {
		t.Helper()
		at := filepath.Join(base, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(at), 0o755)
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", filepath.Join(base, "kit"), "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	put("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.add_machine( 'box', access = errand.Ssh() )\nerrand.checkout( './kit' )\nerrand.checkout( './other' )\n")
	put("kit/Cargo.toml", "[package]\nname = \"kit\"\n")
	put("kit/say.txt", "one\n")
	put("kit/build/big.o", "built here\n")
	put("kit/errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( exclude = [ 'private' ] )\n")
	put("kit/private/key", "mine\n")
	put("other/say.txt", "nobody asked\n")
	git("init", "-q")
	git("add", "say.txt")
	git("commit", "-qm", "one")
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( )\nerrand.uses( 'kit' )\nerrand.envs[ 'e' ] = stacks.Stack( [ layers.Vars( { 'A': '1' } ) ] )\n")
	cat := []string{"sh", "-c", "cd $ERRAND_CHECKOUT_KIT && cat say.txt && ls && ls .."}

	// here: where it is
	o := p.errand("", append([]string{"run"}, cat...)...)
	if o.code != 0 || !strings.HasPrefix(o.out, "one\n") || !strings.Contains(o.err, "checkout kit: ../kit ( ") || !strings.Contains(o.err, "changed since )") {
		t.Fatalf("here: exit %d, %q %q", o.code, o.out, o.err)
	}
	if got := o.result.Checkouts; len(got) != 1 || got[0].Name != "kit" || got[0].Commit == nil || !got[0].Dirty {
		t.Errorf("its record says which: %+v", got)
	}
	// over there: beside the project, as it is now, what is built or excluded left out; and nothing nobody asked
	put("kit/say.txt", "two\n")
	o = p.errand("", append([]string{"run", "--on", "box"}, cat...)...)
	if o.code != 0 || !strings.HasPrefix(o.out, "two\n") || strings.Contains(o.out, "private") || strings.Contains(o.out, "build") || strings.Contains(o.out, "other") {
		t.Fatalf("over there: exit %d, %q %q", o.code, o.out, o.err)
	}
	if got := o.result.Checkouts; len(got) != 1 || got[0].Commit == nil {
		t.Errorf("its record says which, over there: %+v", got)
	}
	// the published one
	if o = p.errand("", "run", "--no-checkout", "sh", "-c", "echo [$ERRAND_CHECKOUT_KIT]"); o.out != "[]\n" || len(o.result.Checkouts) != 0 {
		t.Errorf("--no-checkout: exit %d, %q %q", o.code, o.out, o.err)
	}
	// one nobody has is said, and the run goes
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( )\nerrand.uses( 'kit', 'nowhere' )\n")
	if o = p.errand("", "run", "sh", "-c", "cat $ERRAND_CHECKOUT_KIT/say.txt"); o.code != 0 || o.out != "two\n" || !strings.Contains(o.err, `errand.uses( "nowhere" )`) {
		t.Errorf("one that is not there, and this machine as it is: exit %d, %q %q", o.code, o.out, o.err)
	}
}

// ... a Python package goes in the overlay of the environment that needs it, and its needs in the environment
func TestAnEnvironmentInstallsTheCheckouts(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	tools := p.uvTool()
	base := filepath.Dir(p.root)
	_ = os.MkdirAll(filepath.Join(base, "kit"), 0o755)
	_ = os.WriteFile(filepath.Join(base, "kit", "pyproject.toml"), []byte("[project]\nname = 'kit-lib'\nversion = '0'\ndependencies = [ 'sympy' ]\n[build-system]\nrequires = [ 'hatchling' ]\n"), 0o644)
	_ = os.WriteFile(filepath.Join(base, "errand-conf.py"), []byte("import errand\nfrom errand import layers, stacks\nerrand.add_machine( 'box', access = errand.Ssh() )\nerrand.checkout( './kit' )\n"), 0o644)
	p.write("pyproject.toml", "[project]\nname = 'it'\nversion = '0'\ndependencies = [ 'scipy', 'kit-lib>=1' ]\n")
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( lock = True )\n") // ( what the environment came to is read there )
	p.write("job.py", "pass\n")
	for _, where := range [][]string{{}, {"--on", "box"}} {
		o := p.errand("", append(append([]string{"run"}, where...), "job.py")...)
		if o.code != 0 || !strings.Contains(o.err, "checkout kit-lib: ../kit") || len(o.result.Checkouts) != 1 {
			t.Fatalf("%v: exit %d, %q %q", where, o.code, o.out, o.err)
		}
	}
	log := read(t, filepath.Join(tools, "uv.log"))
	if !strings.Contains(log, "sympy") && !strings.Contains(read(t, filepath.Join(p.root, "errand-envs.lock")), "sympy") {
		t.Errorf("what the checkout needs is in the environment: %s", log)
	}
	if !strings.Contains(log, "/kit") {
		t.Errorf("the checkout is installed over it: %s", log)
	}
	if o := p.errand("", "envs"); !strings.Contains(o.out, "checkouts kit-lib") || !strings.Contains(o.out, " ok ") {
		t.Errorf("envs: %q %q", o.out, o.err)
	}
}

// The lock keeps what each environment came to, with its checkouts and without; and an environment declared above is taken as the
// lock there says it
func TestTheLockAndTheCheckouts(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	tools := p.uvTool()
	base := filepath.Dir(p.root)
	_ = os.MkdirAll(filepath.Join(base, "kit"), 0o755)
	_ = os.WriteFile(filepath.Join(base, "kit", "pyproject.toml"), []byte("[project]\nname = 'kit-lib'\nversion = '0'\ndependencies = [ 'sympy' ]\n"), 0o644)
	_ = os.WriteFile(filepath.Join(base, "errand-conf.py"), []byte("import errand\nfrom errand import layers, stacks\nerrand.checkout( './kit' )\n"), 0o644)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( lock = True )\nfor n in ( 'a', 'b' ):\n    errand.envs[ n ] = stacks.Stack( [ layers.Uv( n, python = '3.12', pip = [ 'kit-lib', 'numpy' if n == 'a' else 'scipy' ] ) ] )\n")
	p.write("job.py", "pass\n")
	resolved := func() int { return strings.Count(read(t, filepath.Join(tools, "uv.log")), "pip compile") }
	run := func(more ...string) {
		t.Helper()
		if o := p.errand("", append(append([]string{"run"}, more...), "job.py")...); o.code != 0 {
			t.Fatalf("%v: exit %d, %q %q", more, o.code, o.out, o.err)
		}
	}
	run("--env", "a")
	run("--env", "b")
	run("--env", "a", "--no-checkout")
	once := resolved()
	run("--env", "a")
	run("--env", "b")
	run("--env", "a", "--no-checkout")
	if got := resolved(); got != once {
		t.Errorf("resolved again: %d, then %d\n%s", once, got, read(t, filepath.Join(p.root, "errand-envs.lock")))
	}
	// a project below: `a` as it is locked above
	up := p.root
	p.write("sub/pyproject.toml", "[project]\nname = 'sub'\n")
	p.write("sub/errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( lock = True )\n")
	p.root = filepath.Join(up, "sub")
	p.write("job.py", "pass\n")
	if o := p.errand("", "envs"); o.code != 0 {
		t.Errorf("envs: %d %q", o.code, o.err)
	}
	if _, err := os.Stat(filepath.Join(p.root, "errand-envs.lock")); err == nil {
		t.Error("a command that only looks wrote a lock")
	}
	run("--env", "a")
	if got := resolved(); got != once {
		t.Errorf("an environment of the directory above, resolved again below: %d, then %d", once, got)
	}
	if !strings.Contains(read(t, filepath.Join(p.root, "errand-envs.lock")), "sympy") {
		t.Error("the project below has no lock to take to another machine")
	}
}
