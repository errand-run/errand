//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An image after a batch system ( Jean Zay's `jz-*-sif` ): a login node may run no container, so the run is handed to
// the batch system as it is, and the job enters the image on its node -- by the path the site installs it at.
func TestAnImageAfterABatchSystemIsEnteredOnItsNode(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.slurm()
	entered := p.apptainer()
	// Jean Zay's: no container outside a job
	_ = os.WriteFile(filepath.Join(p.tools(), "singularity"), []byte("#!/bin/sh\n"+
		"[ -n \"$SLURM_JOB_ID\" ] || { echo 'FATAL:   container creation failed: no session directory' >&2; exit 255; }\n"+
		"exec apptainer \"$@\"\n"), 0o755)
	installed := filepath.Join(filepath.Dir(p.root), "allowed")
	_ = os.MkdirAll(installed, 0o755)
	_ = os.WriteFile(filepath.Join(installed, "a.sif"), []byte("an image\n"), 0o644)
	p.write("images/a.sif", "an image\n")
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "jz" ] = stacks.Stack( [ errand.Slurm( keep_alive = 0 ),
    errand.Apptainer( image = "images/a.sif", exe = "singularity", run_from = "`+installed+`/a.sif" ),
    layers.Vars( { "IN": "the node" } ) ] )
`)
	o := p.errand("", "run", "--env", "jz", "sh", "-c", "echo $IN_CONTAINER on $IN, job $SLURM_JOB_ID")
	if o.code != 0 || !strings.HasPrefix(o.out, "a.sif on the node, job 1") || o.result.Status != "PASS" {
		t.Fatalf("a run in an image on a node: exit %d, %q %q", o.code, o.out, o.err)
	}
	if said := read(t, entered); !strings.Contains(said, installed+"/a.sif") {
		t.Errorf("entered: %q", said)
	}
}
