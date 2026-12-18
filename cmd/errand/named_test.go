package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// ADR 0057: a project says what it needs by modules, a machine what it allows; what changes from one place to another is
// answered where the run goes
func TestAnEnvironmentSaidByItsNeeds(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-conf.py", `import errand
card = errand.Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" )
errand.add_machine( "box", access = errand.Ssh(), hardware = [ card ], vars = { "OF": "the machine", "BOTH": "machine" } )
errand.add_machine( "hpc", access = errand.Ssh( hostname = "box" ), computes = False )
errand.add_machine( "front", access = errand.Ssh( hostname = "box", jump = "hpc" ), hardware = [ errand.Gpu( 0 ) ] )
errand.add_partition( "hpc-nodes", access = errand.Slurm( "hpc" ) )
errand.add_machine( "n1", access = errand.Partition( "hpc-nodes" ), hardware = [ card ] )
errand.add_env( "e", errand.Gpu( optional = True ), vars = { "BOTH": "env", "WHERE": errand.when( "machine = box", "box", "machine = hpc", "hpc", otherwise = "here" ),
                                          "CARD": errand.when( "cuda >= 13, sm >= 80", "new" ), "SYSTEM": errand.when( "windows", "w", "not windows", "unix" ) } )
errand.add_env( "old", errand.Gpu( arch = "sm70" ) )
`)
	say := []string{"sh", "-c", "echo $OF/$BOTH/$WHERE/$CARD/$SYSTEM"}
	if o := p.errand("", append([]string{"run", "--gpus", "0"}, say...)...); o.code != 0 || !strings.HasPrefix(o.out, "/env/here/") || !strings.HasSuffix(o.out, "/unix\n") {
		t.Errorf("here: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o := p.errand("", append([]string{"run", "--on", "box", "--gpus", "0"}, say...)...); o.code != 0 || o.out != "the machine/env/box/new/unix\n" || !strings.Contains(o.leaf, "box-e@") {
		t.Errorf("on a machine: exit %d, %q %q %s", o.code, o.out, o.err, o.leaf)
	}
	// a front where nothing runs: the first machine reached through it that suits, and the front's name is true of it
	if o := p.errand("", append([]string{"run", "--on", "hpc"}, say...)...); o.code != 0 || !strings.HasPrefix(o.out, "/env/hpc/") || !strings.Contains(o.leaf, "front-e@") {
		t.Errorf("on a cluster: exit %d, %q %q %s", o.code, o.out, o.err, o.leaf)
	}
	if o := p.errand("", append([]string{"run", "--on", "hpc", "--gpus", "4"}, say...)...); o.code == 0 || !strings.Contains(o.err, "no node of hpc suits it:") ||
		!strings.Contains(o.err, "n1: the run takes 4 gpus, it has 2") {
		t.Errorf("more than there is: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o := p.errand("", append([]string{"run", "--on", "box", "--env", "old"}, say...)...); o.code == 0 || !strings.Contains(o.err, "Gpu( arch = 'sm70' ) needs `sm = 70` ( there: ") {
		t.Errorf("a card it cannot do without: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o := p.errand("", "envs"); o.code != 0 || !strings.Contains(o.out, "front") {
		t.Errorf("envs: exit %d, %q %q", o.code, o.out, o.err)
	}
}

// a node behind a scheduler is seen as a run arrives there: what it has is written where it is declared, and the run goes on as
// it should have
func TestANodeSeenForTheFirstTime(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.slurm()
	if err := os.WriteFile(filepath.Join(p.tools(), "scontrol"), []byte("#!/bin/sh\necho '   CPUAlloc=0 CPUTot=12 CPULoad=0.1'\necho '   Gres=(null)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	absent := map[bool]string{true: "avx2", false: "neon"}[runtime.GOARCH == "arm64"]
	mine := filepath.Join(filepath.Dir(p.root), "config", "errand", "errand-conf.py")
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	machines := `from errand import add_machine, add_partition, Ssh, Slurm, Partition
add_machine( "hpc", access = Ssh( hostname = "box" ), computes = False )
add_partition( "hpc-nodes", access = Slurm( "hpc" ) )
add_machine( "one", access = Partition( "hpc-nodes" ) )   # the first
add_machine( "two", access = Partition( "hpc-nodes" ) )
`
	write := func() {
		if err := os.WriteFile(mine, []byte(machines), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write()
	p.write("errand-conf.py", `import errand
errand.project( )
errand.add_env( "may",  errand.Cpu( "`+absent+`", optional = True ), vars = { "A": "1", "FAST": errand.when( "`+absent+`", "fast", otherwise = "slow" ) } )
errand.add_env( "must", errand.Cpu( "`+absent+`" ) )
`)
	o := p.errand("", "run", "--env", "may", "--on", "hpc", "sh", "-c", "echo $A $FAST")
	if o.code != 0 || !strings.HasSuffix(o.out, "1 slow\n") || !strings.Contains(o.err, "one is not what the environment one-may was made for: "+absent) ||
		!strings.Contains(o.err, "one-may is made without Cpu( '"+absent+"', optional = True )") {
		t.Errorf("made otherwise: exit %d, %q %q", o.code, o.out, o.err)
	}
	said := read(t, mine)
	if !strings.Contains(said, "add_machine( \"one\", access = Partition( \"hpc-nodes\" ), hardware = [\n    # ---- written by errand ----\n    Cpu( 12") ||
		!strings.Contains(said, "    # ---- end ----\n] )   # the first\n") || !strings.Contains(said, `add_machine( "two", access = Partition( "hpc-nodes" ) )`) ||
		!strings.Contains(said, "from errand import add_machine, add_partition, Ssh, Slurm, Partition, ") || !strings.Contains(said, ", Cpu\n") {
		t.Errorf("what was seen is not written:\n%s\n%s", said, o.err)
	}
	// known from now on: it goes at once where it suits, as it should be
	if o = p.errand("", "run", "--env", "may", "--on", "hpc", "sh", "-c", "echo $A $FAST"); o.code != 0 || o.out != "1 slow\n" || strings.Contains(o.err, "run again") {
		t.Errorf("once known: exit %d, %q %q", o.code, o.out, o.err)
	}
	// one that cannot do without goes to the next node, and says so when there is none left
	write()
	if o = p.errand("", "run", "--env", "must", "--on", "hpc", "true"); o.code == 0 || !strings.Contains(o.err, "run again: two-must") || !strings.Contains(o.err, "no node of hpc suits it:") ||
		strings.Count(read(t, mine), "\n    Cpu( ") != 3 { // ( the front, seen for its modules, and both nodes )
		t.Errorf("no node: exit %d, %q %q\n%s", o.code, o.out, o.err, read(t, mine))
	}
}

// a name with a `*` stands for each node it matches, a partition for nodes alike its scheduler chooses among; what errand sees of
// a machine it reaches goes between its marks, and a "?" is replaced by what it sees
func TestMachinesByTheirNames(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	slurm := p.slurm()
	if err := os.WriteFile(filepath.Join(p.tools(), "scontrol"), []byte("#!/bin/sh\necho '   CPUAlloc=0 CPUTot=12 CPULoad=0.1'\necho '   Gres=(null)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(filepath.Dir(p.root), "config", "errand", "errand-conf.py")
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte(`from errand import add_machine, add_partition, Ssh, Slurm, Partition, Cpu
add_machine( "box", access = Ssh(), hardware = [ Cpu( "?" ) ] )
add_machine( "hpc", access = Ssh( hostname = "box" ), computes = False )
add_partition( "hpc-nodes", access = Slurm( "hpc", keep_alive = 0 ) )
add_machine( "n*", access = Partition( "hpc-nodes" ) )
add_partition( "big", access = Slurm( "hpc", partition = "big", keep_alive = 0 ) )
`), 0o644); err != nil {
		t.Fatal(err)
	}
	p.write("errand-conf.py", "import errand\nerrand.project( )\n")
	if o := p.errand("", "run", "--on", "box", "true"); o.code != 0 {
		t.Fatalf("box: exit %d, %q %q", o.code, o.out, o.err)
	}
	said := read(t, mine)
	if strings.Contains(said, `"?"`) || !strings.Contains(said, "hardware = [ Cpu( "+fmt.Sprint(runtime.NumCPU())) || !strings.Contains(said, "    # ---- written by errand ----\n    Cpu(") {
		t.Errorf("what is seen of a machine reached by ssh:\n%s", said)
	}
	if o := p.errand("", "run", "--on", "n7", "true"); o.code != 0 || !strings.Contains(read(t, filepath.Join(slurm, "submitted")), "--nodelist n7") {
		t.Errorf("a node a name with `*` stands for: exit %d, %q %q\n%s", o.code, o.out, o.err, read(t, filepath.Join(slurm, "submitted")))
	}
	if said := read(t, mine); !strings.Contains(said, "Partition( \"hpc-nodes\" ) )\nadd_machine( \"n7\", hardware = [\n    # ---- written by errand ----\n") {
		t.Errorf("n7 is written under its name, after the name that stands for it:\n%s", said)
	}
	if o := p.errand("", "run", "--on", "big", "--nodes", "2", "true"); o.code != 0 || !strings.Contains(read(t, filepath.Join(slurm, "submitted")), "--nodes 2") {
		t.Errorf("two nodes of a partition: exit %d, %q %q\n%s", o.code, o.out, o.err, read(t, filepath.Join(slurm, "submitted")))
	}
	if o := p.errand("", "run", "--on", "box", "--nodes", "2", "true"); o.code == 0 || !strings.Contains(o.err, "--nodes 2: box is not reached through a scheduler") {
		t.Errorf("nodes of no scheduler: exit %d, %q %q", o.code, o.out, o.err)
	}
}
