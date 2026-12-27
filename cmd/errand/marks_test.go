package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A directory whose `.errand` says `local` stays here: the push leaves it out, and a run there does not see it ( ADR 0047 ).
func TestDotErrandLocal(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "box" ] = stacks.Stack( [ errand.Ssh( host = "box" ) ] )
`)
	p.write("job.sh", "#!/bin/sh\ntest -e renders/scene.blend && echo seen || echo unseen\n")
	p.write("renders/.errand", "local   # CAD and renders\n")
	p.write("renders/scene.blend", "big\n")
	p.write("src/a.py", "a = 1\n")
	o := p.errand("", "run", "--env", "box", "./job.sh")
	if o.code != 0 {
		t.Fatalf("exit %d %q %q", o.code, o.out, o.err)
	}
	there := p.there()
	if _, err := os.Stat(filepath.Join(there, "src", "a.py")); err != nil {
		t.Errorf("the rest not pushed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(there, "renders")); err == nil {
		t.Error("a local directory was pushed")
	}

	// a word errand does not know stops the command, before anything is pushed
	p.write("src/.errand", "locall\n")
	if o := p.errand("", "run", "--env", "box", "./job.sh"); o.code == 0 {
		t.Errorf("a .errand of an unknown word went through: %q", o.out)
	}
}
