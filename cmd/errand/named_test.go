package main

import (
	"strings"
	"testing"
)

// ADR 0057: a project says what it needs in named fields, a machine what it allows; what changes from one place to another is
// answered where the run goes
func TestAnEnvironmentSaidByItsNeeds(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-conf.py", `import errand
errand.machines[ "box" ] = errand.Machine( ssh = "box", cuda = "13", vars = { "OF": "the machine", "BOTH": "machine" } )
errand.machines[ "hpc" ] = errand.Machine( ssh = "box", slurm = errand.Slurm(), nodes = { "front": errand.Node( ssh = "box" ), "big": errand.Node( "n1", gpus = 2, cuda = "12" ) } )
errand.envs[ "e" ] = errand.Env( vars = { "BOTH": "env", "WHERE": errand.when( "machine = box", "box", "machine = hpc", "hpc", otherwise = "here" ),
                                          "CARD": errand.when( "cuda >= 13", "new" ), "SYSTEM": errand.when( "windows", "w", "not windows", "unix" ) } )
`)
	say := []string{"sh", "-c", "echo $OF/$BOTH/$WHERE/$CARD/$SYSTEM"}
	if o := p.errand("", append([]string{"run"}, say...)...); o.code != 0 || !strings.HasPrefix(o.out, "/env/here/") || !strings.HasSuffix(o.out, "/unix\n") {
		t.Errorf("here: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o := p.errand("", append([]string{"run", "--on", "box"}, say...)...); o.code != 0 || o.out != "the machine/env/box/new/unix\n" || !strings.Contains(o.leaf, "box-e@") {
		t.Errorf("on a machine: exit %d, %q %q %s", o.code, o.out, o.err, o.leaf)
	}
	// a cluster: the first node that suits, and the machine's name is true of it
	if o := p.errand("", append([]string{"run", "--on", "hpc"}, say...)...); o.code != 0 || !strings.HasPrefix(o.out, "/env/hpc/") || !strings.Contains(o.leaf, "front-e@") {
		t.Errorf("on a cluster: exit %d, %q %q %s", o.code, o.out, o.err, o.leaf)
	}
	if o := p.errand("", append([]string{"run", "--on", "hpc", "--gpus", "4"}, say...)...); o.code == 0 || !strings.Contains(o.err, "no node of hpc has what the run takes, 4 gpus") {
		t.Errorf("more than there is: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o := p.errand("", "envs"); o.code != 0 || !strings.Contains(o.out, "front") {
		t.Errorf("envs: exit %d, %q %q", o.code, o.out, o.err)
	}
}
