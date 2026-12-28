//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Runs that a node has room for go side by side, whatever the size of the allocation the first asked for: before, a second
// run waited for its turn in the first's, on a node almost empty. Past what the node has, a run waits in an allocation
// that is there, and asks for no more of the cluster.
func TestANodeIsFilledByAllocationsSideBySide(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	slurm := p.slurm()
	if err := os.WriteFile(filepath.Join(p.tools(), "scontrol"), []byte("#!/bin/sh\necho '   CPUAlloc=0 CPUTot=5 CPULoad=0.1'\necho '   Gres=(null)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.write("errand-conf.py", `import errand
errand.add_machine( "hpc", access = errand.Ssh( hostname = "box" ), computes = False )
errand.add_partition( "hpc-nodes", access = errand.Slurm( "hpc", keep_alive = "20s" ) )
errand.add_machine( "one", access = errand.Partition( "hpc-nodes" ), hardware = [ errand.Cpu( 5 ), errand.Gpu( 0 ) ] )
errand.add_env( "e", vars = { "A": "1" } )
`)
	gate := filepath.Join(filepath.Dir(p.root), "gate")
	p.write("long.sh", "#!/bin/sh\necho on job $SLURM_JOB_ID; while [ ! -e "+gate+" ]; do sleep 0.1; done\n")
	submitted := func() string { return read(t, filepath.Join(slurm, "submitted")) }
	launch := func(cpus string) string {
		o := p.errand("", "run", "--batch", "-q", "--env", "e", "--on", "one", "--cpus", cpus, "long.sh")
		if o.code != 0 {
			t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
		}
		return strings.Fields(o.out + " x")[0]
	}
	a, b, c := launch("2"), launch("2"), launch("2")
	if n := strings.Count(submitted(), "\n"); n != 2 || !strings.Contains(submitted(), "--nodes 1") {
		t.Errorf("%d submissions, for a node with room for two:\n%s", n, submitted())
	}
	said := ""
	for i := 0; i < 80 && strings.Count(said, "running  ( on node7 )") < 2; i++ {
		time.Sleep(100 * time.Millisecond)
		said = p.errand("", "status").out
	}
	if strings.Count(said, "running  ( on node7 )") < 2 { // ( three where this machine has the cores: this Slurm holds nobody to those it gave )
		t.Errorf("not two at once:\n%s", said)
	}
	_ = os.WriteFile(gate, nil, 0o644)
	where := map[string]int{}
	for _, id := range []string{a, b, c} {
		o := p.errand("", "attach", id)
		if o.code != 0 {
			t.Errorf("exit %d, %q %q", o.code, o.out, o.err)
		}
		where[o.out]++
	}
	if len(where) != 2 {
		t.Errorf("they ran in %v", where)
	}
}
