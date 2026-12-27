//go:build !windows

package main

import (
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A run waiting its turn in an allocation that ends first ( a run ahead of it took it whole, until its time was up ):
// nothing of it ran, so it is not a run that failed -- it is handed to another allocation, and runs there.
func TestARunItsAllocationEndsBeforeIsHandedOn(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	slurm := p.slurm()
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "kept" ] = stacks.Stack( [ errand.Slurm( cpus = 4, keep_alive = "30s" ) ] )
`)
	p.write("forever.sh", "#!/bin/sh\necho ahead on job $SLURM_JOB_ID; while :; do sleep 0.1; done\n")
	ahead := strings.Fields(p.errand("", "run", "--batch", "-q", "-x", "--env", "kept", "forever.sh").out + " x")[0]
	behind := strings.Fields(p.errand("", "run", "--batch", "-q", "-x", "--env", "kept", "sh", "-c", "echo behind on job $SLURM_JOB_ID").out + " x")[0]
	said := ""
	for i := 0; i < 80 && !strings.Contains(said, "waiting: the machine to itself"); i++ {
		time.Sleep(100 * time.Millisecond)
		said = p.errand("", "status").out
	}
	if !strings.Contains(said, "waiting: the machine to itself") {
		t.Fatalf("not waiting behind the other:\n%s", said)
	}
	// the allocation ends: its time is up ( slurm's TERM to its step )
	_ = osexec.Command(filepath.Join(p.tools(), "scancel"), "101").Run()
	o := p.errand("", "attach", behind)
	if o.code != 0 || o.out != "behind on job 102\n" || !strings.Contains(o.err, "slurm job 101 ended before this run's turn came there: handed to slurm job 102") {
		t.Fatalf("handed on: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o.result.Status != "PASS" {
		t.Errorf("its record: %+v", o.result)
	}
	if o = p.errand("", "attach", ahead); o.code == 0 {
		t.Errorf("the one that ran, and was stopped with its allocation: exit %d", o.code)
	}
	if b, _ := os.ReadFile(filepath.Join(slurm, "submitted")); strings.Count(string(b), "\n") != 2 {
		t.Errorf("submitted: %s", b)
	}
}
