package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// An allocation declared longer than the runs ask ( `allocation = { "time": … }` ) lasts that long, and the runs after
// the first fit in it: one that lasted exactly what the first run asked was never reused ( Jean Zay, 2026-12-08:
// `page.py --time 4:00:00`, one allocation per run ) -- ( the fake squeue says 9 min left )
func TestAnAllocationOutlastsTheTimeOfARun(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	slurm := p.slurm()
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "kept" ] = stacks.Stack( [ errand.Slurm( cpus = 2, keep_alive = "1m", allocation = { "time": "2:00:00" } ) ] )
`)
	for _, w := range []string{"first", "second"} {
		if o := p.errand("", "run", "-q", "--time", "0:05:00", "--env", "kept", "sh", "-c", "echo "+w+" in $SLURM_JOB_ID"); o.code != 0 || o.out != w+" in 101\n" {
			t.Fatalf("%s: exit %d, %q %q", w, o.code, o.out, o.err)
		}
	}
	if submitted := read(t, filepath.Join(slurm, "submitted")); strings.Count(submitted, "\n") != 1 || !strings.Contains(submitted, "2:00:00") {
		t.Errorf("submitted: %q", submitted)
	}
}
