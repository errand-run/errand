package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/filesync"
)

// What a run writes of the project comes back where it would be had it run here ( ADR 0046, step 4 )

func homePlace(t *testing.T) *scene {
	p := newPlace(t)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.envs[ 'box' ] = stacks.Stack( [ errand.Ssh( host = 'box' ) ] )\n")
	p.write("data.txt", "d\n")
	p.write("sub/keep.txt", "k\n")
	p.write("old.txt", "o\n")
	return p
}

func (p *scene) has(rel string) bool {
	_, err := os.Lstat(filepath.Join(p.root, filepath.FromSlash(rel)))
	return err == nil
}

func became(wrote []filesync.Wrote) string {
	var out []string
	for _, w := range wrote {
		out = append(out, w.Path+" "+w.How+" "+w.Here)
	}
	return strings.Join(out, ", ")
}

func TestWhatARunWritesComesHome(t *testing.T) {
	p := homePlace(t)
	p.write("writes.sh", "#!/bin/sh\necho w >> data.txt; mkdir -p made; echo a > made/w.npy; echo b > sub/child.txt; rm old.txt; touch sub/keep.txt\n")
	o := p.errand("", "run", "--env", "box", "./writes.sh")
	if o.code != 0 || o.result.Status != "PASS" || !strings.Contains(o.err, "4 files of the project written by the run") {
		t.Fatalf("exit %d, %s, %q", o.code, o.result.Status, o.err)
	}
	if got := became(o.result.Wrote); got != "data.txt changed written, made/w.npy made written, old.txt removed written, sub/child.txt made written" {
		t.Errorf("its record: %s", got)
	}
	for rel, want := range map[string]string{"data.txt": "d\nw\n", "made/w.npy": "a\n", "sub/child.txt": "b\n", "sub/keep.txt": "k\n"} {
		if got := read(t, filepath.Join(p.root, filepath.FromSlash(rel))); got != want {
			t.Errorf("%s: %q here", rel, got)
		}
	}
	if p.has("old.txt") {
		t.Error("removed over there, still here")
	}
	if got := read(t, filepath.Join(o.leaf, filesync.BeforeDir, "data.txt")); got != "d\n" {
		t.Errorf("what it replaced here is not kept: %q", got)
	}
	if _, err := os.Stat(filepath.Join(o.leaf, filesync.LeftDir)); err == nil {
		t.Error("what came home is still in left/")
	}
}

func TestWhatChangedHereIsNotTouched(t *testing.T) {
	p := homePlace(t)
	// the run changes the file here itself, once it was launched: what a person does meanwhile
	p.write("writes.sh", "#!/bin/sh\necho mine > '"+p.root+"/data.txt'; echo w >> data.txt; echo n > new.txt\n")
	o := p.errand("", "run", "--env", "box", "./writes.sh")
	if o.code != 0 || !strings.Contains(o.err, "1 file changed here since the launch, left as here: data.txt") {
		t.Fatalf("exit %d, %q", o.code, o.err)
	}
	if got := became(o.result.Wrote); got != "data.txt changed kept, new.txt made written" {
		t.Errorf("its record: %s", got)
	}
	if read(t, filepath.Join(p.root, "data.txt")) != "mine\n" || read(t, filepath.Join(o.leaf, filesync.LeftDir, "data.txt")) != "d\nw\n" {
		t.Error("not left as here, or the run's lost")
	}
}

// Two runs of one command write one file: neither is here, whichever came back first, and each has its own
func TestTwoRunsWriteOneFile(t *testing.T) {
	for _, words := range [][]string{{}, {"-j", "2"}} {
		p := homePlace(t)
		p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nfor w in 'ab': errand.envs[ w ] = stacks.Stack( [ errand.Ssh( host = 'box' ), layers.Vars( { 'WHO': w } ) ] )\n")
		p.write("writes.sh", "#!/bin/sh\nw=$WHO; echo $w >> data.txt; echo $w > made.txt; echo same > same.txt; echo $w > own-$w.txt\n")
		args := append([]string{"run", "--env", "a,b", "--grid=,"}, words...)
		o := p.errand("", append(args, "./writes.sh")...)
		if o.code != 0 {
			t.Fatalf("%v: exit %d, %q", words, o.code, o.err)
		}
		if got := read(t, filepath.Join(p.root, "data.txt")); got != "d\n" || p.has("made.txt") {
			t.Errorf("%v: one of the two was chosen: %q, made.txt here: %v", words, got, p.has("made.txt"))
		}
		if !p.has("same.txt") || !p.has("own-a.txt") || !p.has("own-b.txt") {
			t.Errorf("%v: what they agree on, or wrote alone, is not here", words)
		}
		left, _ := filepath.Glob(filepath.Join(filepath.Dir(o.leaf), "*", filesync.LeftDir, "data.txt"))
		texts := map[string]bool{}
		for _, f := range left {
			texts[read(t, f)] = true
		}
		if !texts["d\na\n"] || !texts["d\nb\n"] {
			t.Errorf("%v: the two are not both kept: %v", words, texts)
		}
	}
}

func TestMergeWhatARunWrote(t *testing.T) {
	p := homePlace(t)
	lines := func(first, last string) string { return first + "\n1\n2\n3\n4\n5\n" + last + "\n" }
	p.write("both.txt", lines("a", "z"))
	p.write("clash.txt", "one\n")
	p.write("pick.txt", "one\n")
	p.write("writes.sh", `#!/bin/sh
h='`+p.root+`'
printf 'HERE\n1\n2\n3\n4\n5\nz\n' > "$h/both.txt"; echo here > "$h/clash.txt"; echo here > "$h/pick.txt"
printf 'a\n1\n2\n3\n4\n5\nRUN\n' > both.txt; echo run > clash.txt; echo run > pick.txt
`)
	o := p.errand("", "run", "--env", "box", "./writes.sh")
	if o.code != 0 || !strings.Contains(o.err, "to settle: errand merge 'writes.sh/") {
		t.Fatalf("exit %d, %q", o.code, o.err)
	}
	if l := p.errand("", "merge"); l.code != 0 || !strings.Contains(l.out, "both.txt") || !strings.Contains(l.out, "writes.sh/") {
		t.Errorf("listed: %d %q %q", l.code, l.out, l.err)
	}
	run := "writes.sh/" + filepath.Base(o.leaf)
	if m := p.errand("", "merge", run, "pick.txt", "--theirs"); m.code != 0 || read(t, filepath.Join(p.root, "pick.txt")) != "run\n" {
		t.Errorf("the run's: %d %q", m.code, m.err)
	}
	if read(t, filepath.Join(o.leaf, filesync.BeforeDir, "pick.txt")) != "here\n" {
		t.Error("what was here is not kept")
	}
	if m := p.errand("", "merge", run, "both.txt"); m.code != 0 || read(t, filepath.Join(p.root, "both.txt")) != lines("HERE", "RUN") {
		t.Errorf("merged: %d %q %q", m.code, m.err, read(t, filepath.Join(p.root, "both.txt")))
	}
	if m := p.errand("", "merge", run); m.code != 1 || !strings.Contains(m.err, "1 conflict") || !strings.Contains(read(t, filepath.Join(p.root, "clash.txt")), "<<<<<<< here") {
		t.Errorf("a conflict: %d %q", m.code, m.err)
	}
	if l := p.errand("", "merge"); l.code != 0 || !strings.Contains(l.err, "no run wrote a file that changed here too") {
		t.Errorf("settled: %q %q", l.out, l.err)
	}
}

// A cache both sides have with the same contents and two dates is compared once; one that changed since, again
func TestACacheIsNotReadAgain(t *testing.T) {
	p := homePlace(t)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( zones = { '/kept': 'cache' } )\nerrand.envs[ 'box' ] = stacks.Stack( [ errand.Ssh( host = 'box' ) ] )\n")
	p.write("kept/a.bin", "same")
	p.write("job.sh", "#!/bin/sh\nrm -f kept/a.bin; printf same > kept/a.bin; touch -d '2020-01-01 00:00:00' kept/a.bin 2>/dev/null || touch -t 202001010000 kept/a.bin\n")
	known := func() string {
		t.Helper()
		found, _ := filepath.Glob(filepath.Join(p.cache(), "projects", "*", "state", "sync", "*.same.json"))
		if len(found) != 1 {
			return ""
		}
		return read(t, found[0])
	}
	if o := p.errand("", "run", "--env", "box", "./job.sh"); o.code != 0 {
		t.Fatalf("exit %d, %q", o.code, o.err)
	}
	if !strings.Contains(known(), "kept/a.bin") {
		t.Fatalf("what was compared is not written down: %q", known())
	}
	p.write("job.sh", "#!/bin/sh\nrm -f kept/a.bin; printf more > kept/a.bin\n")
	if o := p.errand("", "run", "--env", "box", "./job.sh"); o.code != 0 || !strings.Contains(o.err, "kept/a.bin") {
		t.Errorf("changed over there, and not said: exit %d, %q", o.code, o.err)
	}
}
