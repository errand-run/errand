//go:build !windows

package main

import (
	"os/exec"
	"strings"
	"testing"
)

// A store over there that refuses writes ( full: seen on Jean Zay, a grid of 39 runs that hung for two hours ): the run
// whose end its node cannot write fails, its allocation is given back, the runs after it are not run, and the command
// ends, saying why for each.
func TestAFullStoreOverThereEndsTheCommand(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.slurm()
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "far" ] = stacks.Stack( [ errand.Ssh( host = "box" ), errand.Slurm( keep_alive = "30m" ) ] )
`)
	t.Cleanup(func() { _ = exec.Command("chmod", "-R", "u+w", p.far).Run() })
	p.write("a.sh", "#!/bin/sh\necho a\nchmod -R a-w "+p.farCache()+"\n") // ( the store full from here on, files and directories )
	p.write("b.sh", "#!/bin/sh\necho b\n")
	o := p.errand("", "run", "--env", "far", "a.sh,b.sh")
	if o.code != 1 || o.out != "a\n" {
		t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
	}
	for _, said := range []string{"the allocation ended before the run said how it ended", "and the login node cannot be told",
		"FAILED a.sh  no record of how it ended came back", "NOT RUN b.sh  no place for the project on box"} {
		if !strings.Contains(o.err, said) {
			t.Errorf("not said: %q\n%s", said, o.err)
		}
	}
	if ps := p.processes(); strings.Contains(ps, "place --alloc") {
		t.Errorf("the allocation's agent stays:\n%s", ps)
	}
}
