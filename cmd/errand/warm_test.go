package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWarmStarts(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ "warm" ] = stacks.Stack( [ layers.Vars( { "V": "1" } ), layers.Preload( "slowlib" ) ] )
errand.envs[ "not" ] = stacks.Stack( [ errand.Ssh( host = "nowhere" ) ] )
errand.project( default_env = "warm" )
`)
	libs := filepath.Join(filepath.Dir(p.root), "libs")
	imported := filepath.Join(libs, "imported")
	_ = os.MkdirAll(libs, 0o755)
	_ = os.WriteFile(filepath.Join(libs, "slowlib.py"), []byte("import os\nopen( '"+imported+"', 'a' ).write( str( os.getpid() ) + ' ' )\n"), 0o644)
	p.env = append(p.env, "PYTHONPATH="+libs)
	p.write("w.py", "import sys, os, slowlib\nprint( 'ran', os.environ[ 'V' ], sys.argv[ 1 : ], os.getcwd(), __name__, sys.stdin.read() )\nsys.exit( int( sys.argv[ 1 ] ) )\n")
	for i, want := range []string{"0", "3", "0"} {
		o := p.errand("typed", "run", "-q", "w.py", want, "a b")
		if strconv.Itoa(o.code) != want || !strings.Contains(o.out, "ran 1 ['"+want+"', 'a b'] "+p.root+" __main__ typed") {
			t.Fatalf("a warm run ( %d ): exit %d %q %q", i, o.code, o.out, o.err)
		}
		if i == 0 { // ( what is named is imported once nothing is asked of it )
			time.Sleep(2500 * time.Millisecond)
			_ = os.WriteFile(imported, nil, 0o644)
		}
	}
	if got := read(t, imported); got != "" {
		logs, _ := filepath.Glob(filepath.Join(p.cache(), "place", "*", "*", "warm", "*", "log"))
		said := ""
		for _, l := range logs {
			said += read(t, l)
		}
		t.Errorf("a run imported again what was imported ahead: %q ( %q %s )", got, logs, said)
	}
	p.env = append(p.env, "ERRAND_WARM=0")
	if o := p.errand("", "run", "-q", "w.py", "0"); o.code != 0 || read(t, imported) == "" {
		t.Errorf("ERRAND_WARM=0 starts cold: exit %d %q", o.code, o.err)
	}
	// one of several runs not started: the summary says so, as the exit code does
	if o := p.errand("", "run", "--grid=,", "--env", "warm,not", "w.py", "0"); o.code == 0 || strings.Contains(o.out+o.err, "all good") ||
		!strings.Contains(o.out+o.err, "NOT RUN w.py 0  ") {
		t.Errorf("a run that was not started is not one that passed: exit %d %q %q", o.code, o.out, o.err)
	}
}
