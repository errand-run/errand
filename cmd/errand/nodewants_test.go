//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A node of a cluster with no way out, whose login node has none either ( Jean Zay ): what a run there asks for by its
// URL -- declared at launch, made while its environment is, or asked by the run itself -- is downloaded by whoever
// follows it and sent into the copies of the store they share. Before, nobody heard the node: the run waited until
// the allocation's time was up ( the wheels of a venv over a module of Jean Zay ).
func TestWhatANodeWithNoWayOutAsksForIsBroughtByWhoFollows(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.slurm()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("contents of " + r.URL.Path + "\n"))
	}))
	defer server.Close()
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "far" ] = stacks.Stack( [ errand.Ssh( host = "box" ), errand.Slurm( keep_alive = "30m" ) ] )
`)
	_ = os.WriteFile(filepath.Join(p.far, "offline"), nil, 0o644)
	declared, asked := server.URL+"/declared.txt", server.URL+"/asked.txt"
	o := p.errand("", "run", "--env", "far", "--data", declared, "sh", "-c",
		`cat "$("$ERRAND" download `+declared+`)" "$("$ERRAND" download `+asked+`)"`)
	if o.code != 0 || o.out != "contents of /declared.txt\ncontents of /asked.txt\n" {
		t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
	}
	for _, url := range []string{declared, asked} {
		if !strings.Contains(o.err, "has no way to "+url+" -- downloading it here") {
			t.Errorf("not said for %s:\n%s", url, o.err)
		}
	}
	farData := filepath.Join(p.farCache(), "held", "data")
	for _, name := range []string{"declared.txt", "asked.txt"} {
		if kept, _ := filepath.Glob(filepath.Join(farData, "*", name)); len(kept) != 1 {
			t.Errorf("%s, in the copies over there: %v", name, kept)
		}
	}
}

// Data at an errand:// address that a node with no way to its machine asks for, the login node having none either:
// the login node's agent copies it, offering whoever follows the run a way to it, onto the disk the node shares --
// bare on the node, and inside a container there. Before, the way offered went to the login node's agent, which
// nothing waited in: the run waited a day.
func TestDataANodeHasNoWayToIsPassedOnThroughItsLoginNode(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.slurm()
	p.apptainer()
	ssh := filepath.Join(filepath.Dir(p.root), "ssh-data")
	far := p.far
	_ = os.WriteFile(ssh, []byte(`#!/bin/sh
while [ $# -gt 0 ]; do case "$1" in -o|-p|-i|-J) shift 2;; -*) shift;; *) break;; esac; done
host="$1"; shift
[ -n "$ERRAND_FAR_SIDE" ] && [ "$host" = other ] && { echo "ssh: connect to host other port 22: Connection refused" >&2; exit 255; }
export ERRAND_TEST_FS=$host
mkdir -p `+far+`/$host/home `+far+`/$host/cache `+far+`/$host/queue
export HOME=`+far+`/$host/home ERRAND_CACHE_DIR=`+far+`/$host/cache XDG_RUNTIME_DIR=`+far+`/$host/queue SHELL=/bin/sh ERRAND_FAR_SIDE=1
cd "$HOME" && exec /bin/sh -c "$*"
`), 0o755)
	p.env = append(p.env, "ERRAND_SSH="+ssh)
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "other" ] = stacks.Stack( [ errand.Ssh( host = "other" ) ] )
errand.envs[ "far" ] = stacks.Stack( [ errand.Ssh( host = "box" ), errand.Slurm( keep_alive = "30m" ) ] )
errand.envs[ "farc" ] = stacks.Stack( [ errand.Ssh( host = "box" ), errand.Slurm( keep_alive = "30m" ), errand.Apptainer( image = "images/a.sif" ) ] )
`)
	p.write("images/a.sif", "an image\n")
	if o := p.errand("", "run", "-q", "--env", "other", "true"); o.code != 0 { // ( a machine this one knows: work was sent there )
		t.Fatalf("other: exit %d %q", o.code, o.err)
	}
	for _, env := range []string{"far", "farc"} {
		src := filepath.Join(far, "other", "home", env+".txt")
		_ = os.MkdirAll(filepath.Dir(src), 0o755)
		_ = os.WriteFile(src, []byte("from other, for "+env+"\n"), 0o644)
		o := p.errand("", "run", "--env", env, "sh", "-c", `cat "$("$ERRAND" local-path errand://other`+src+`)"`)
		if o.code != 0 || o.out != "from other, for "+env+"\n" || strings.Count(o.err, "passed on through") != 1 {
			t.Fatalf("%s: exit %d, %q %q", env, o.code, o.out, o.err)
		}
		if kept, _ := filepath.Glob(filepath.Join(far, "box", "cache", "main", "held", "data", "*", env+".txt")); len(kept) != 1 {
			t.Errorf("%s, in the copies over there: %v", env, kept)
		}
	}
}
