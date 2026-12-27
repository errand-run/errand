package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
)

// A run of this machine sees the files of its launch, and writes as if it were in the project ( ADR 0046, step 7 )

func herePlace(t *testing.T) *scene {
	p := newPlace(t)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( exclude = [ '/data' ] )\n")
	p.write("data.txt", "d\n")
	p.write("old.txt", "o\n")
	p.write("data/big", "big\n")
	return p
}

func TestARunHereIsInAPlace(t *testing.T) {
	p := herePlace(t)
	p.write("writes.sh", "#!/bin/sh\npwd; basename $(dirname $(dirname $(dirname $PWD))); cat data/big; echo n > data/new; echo w >> data.txt; mkdir -p made; echo a > made/w; rm old.txt; echo kept > $ERRAND_OUT_DIR/k\n")
	o := p.errand("", "run", "./writes.sh")
	if o.code != 0 || o.result.Status != "PASS" {
		t.Fatalf("exit %d, %s, %q", o.code, o.result.Status, o.err)
	}
	if o.out != p.root+"\nplaces\nbig\n" { // it is in a place, and says the project's path
		t.Errorf("where it ran, and what it read: %q", o.out)
	}
	if o.result.Project != p.root {
		t.Errorf("its record names %s, not the project", o.result.Project)
	}
	if got := became(o.result.Wrote); got != "data.txt changed written, made/w made written, old.txt removed written" {
		t.Errorf("its record: %s", got)
	}
	for rel, want := range map[string]string{"data.txt": "d\nw\n", "made/w": "a\n", "data/new": "n\n"} {
		if got := read(t, filepath.Join(p.root, rel)); got != want {
			t.Errorf("%s: %q here", rel, got)
		}
	}
	if p.has("old.txt") || read(t, filepath.Join(o.leaf, "k")) != "kept\n" {
		t.Error("not as if it had run here")
	}
}

// What is edited while it runs is not seen by it, and not lost
func TestARunHereSeesItsLaunch(t *testing.T) {
	p := herePlace(t)
	p.write("reads.sh", "#!/bin/sh\necho edited > '"+p.root+"/data.txt'; cat data.txt; echo run > data.txt\n")
	o := p.errand("", "run", "./reads.sh")
	if o.code != 0 || !strings.HasPrefix(o.out, "d\n") {
		t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
	}
	if read(t, filepath.Join(p.root, "data.txt")) != "edited\n" || !strings.Contains(o.err, "1 file changed here since the launch") {
		t.Errorf("%q", o.err)
	}
	if read(t, filepath.Join(o.leaf, filesync.LeftDir, "data.txt")) != "run\n" {
		t.Error("what the run wrote is lost")
	}
	if m := p.errand("", "merge", filepath.Join("reads.sh", filepath.Base(o.leaf)), "--theirs"); m.code != 0 || read(t, filepath.Join(p.root, "data.txt")) != "run\n" {
		t.Errorf("settled: %d %q", m.code, m.err)
	}
}

func TestWhatIsAroundTheProjectIsThere(t *testing.T) {
	p := herePlace(t)
	around := filepath.Join(filepath.Dir(p.root), "around.txt")
	if err := os.WriteFile(around, []byte("there\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.write("sub/reads.sh", "#!/bin/sh\ncat ../around.txt\n")
	if o := p.errand("", "run", "sub/reads.sh"); o.code != 0 || o.out != "there\n" {
		t.Errorf("exit %d, %q %q", o.code, o.out, o.err)
	}
}

// A run left to itself brings its files as it ends, and two at once have a place each
func TestRunsHereSideBySide(t *testing.T) {
	p := herePlace(t)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project()\nfor w in 'ab': errand.envs[ w ] = stacks.Stack( [ layers.Vars( { 'WHO': w } ) ] )\n")
	p.write("writes.sh", "#!/bin/sh\npwd > own-$WHO.txt; echo $WHO > both.txt; sleep 1; cat both.txt\n")
	o := p.errand("", "run", "--env", "a,b", "--grid=,", "-j", "2", "./writes.sh")
	if o.code != 0 || !strings.Contains(o.out, "a\n") || !strings.Contains(o.out, "b\n") {
		t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
	}
	if read(t, filepath.Join(p.root, "own-a.txt")) == read(t, filepath.Join(p.root, "own-b.txt")) {
		t.Error("one place for two runs at once")
	}
	if p.has("both.txt") {
		t.Error("one of the two was chosen")
	}
}

// A command typed by a run is in the run's place: it sees what the run wrote
func TestARunWithinARun(t *testing.T) {
	p := herePlace(t)
	p.write("in.sh", "#!/bin/sh\ncat fresh.txt; basename $(dirname $PWD)\n")
	p.write("out.sh", "#!/bin/sh\necho fresh > fresh.txt; basename $(dirname $PWD); $ERRAND run -q ./in.sh\n")
	o := p.errand("", "run", "./out.sh")
	lines := strings.Split(strings.TrimSpace(o.out), "\n")
	if o.code != 0 || len(lines) != 3 || lines[1] != "fresh" || lines[0] != lines[2] {
		t.Errorf("exit %d, %q %q", o.code, o.out, o.err)
	}
}

// A directory nobody said is a project may hold anything: a run there is in it
func TestNoProjectNoPlace(t *testing.T) {
	p := newPlace(t)
	p.write("where.sh", "#!/bin/sh\npwd\n")
	if o := p.errand("", "run", "./where.sh"); o.code != 0 || strings.TrimSpace(o.out) != p.root {
		t.Errorf("exit %d, %q %q", o.code, o.out, o.err)
	}
}

// An environment built for one place is the project's: `errand envs` says so, and a run in another place finds it
func TestAnEnvironmentIsThePlacesAndTheProjects(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.uvTool()
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.envs[ 'v' ] = stacks.Stack( [ layers.Uv( name = 'v', python = '3.12', pip = [ 'numpy' ] ) ] )\nerrand.project( default_env = 'v' )\n")
	p.write("held.sh", "#!/bin/sh\ntouch \"$1/started\"; while [ ! -e \"$1/through\" ]; do sleep 0.05; done\n")
	p.write("job.py", "pass\n")
	if o := p.errand("", "run", "-q", "job.py"); o.code != 0 {
		t.Fatalf("built: exit %d, %q %q", o.code, o.out, o.err)
	}
	signs, held := t.TempDir(), make(chan outcome, 1)
	go func() { held <- p.errand("", "run", "-q", "./held.sh", signs) }()
	for i := 0; i < 400 && !kit.Exists(filepath.Join(signs, "started")); i++ {
		time.Sleep(25 * time.Millisecond)
	}
	if o := p.errand("", "run", "-q", "--no-setup", "job.py"); o.code != 0 || !strings.HasPrefix(o.out, "the venv's python: ") {
		t.Errorf("in a second place: exit %d, %q %q", o.code, o.out, o.err)
	}
	_ = os.WriteFile(filepath.Join(signs, "through"), nil, 0o644)
	if o := <-held; o.code != 0 {
		t.Errorf("the first: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o := p.errand("", "envs"); !strings.Contains(o.out, " ok ") {
		t.Errorf("envs: %q", o.out)
	}
}
