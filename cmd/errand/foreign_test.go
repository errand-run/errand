package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A place is errand's ( ADR 0046 ): what a run changed in it, in place or not, is undone by the next push into it, which
// never stops on it -- the run's own files went into its record ( ADR 0048 )
func TestWhatARunChangesInItsPlaceGoesWithTheNextPush(t *testing.T) {
	p := newPlace(t)
	p.write("errand-envs.py", `import errand
errand.envs[ "box" ] = errand.Env( [ errand.Ssh( host = "box" ) ] )
`)
	p.write("job.sh", "#!/bin/sh\ncat data.txt\n")
	p.write("data.txt", "d\n")
	p.write("changes.sh", "#!/bin/sh\necho w >> data.txt\n")
	run := func(script string) outcome {
		t.Helper()
		return p.errand("", "run", "--env", "box", script)
	}
	if o := run("./changes.sh"); o.code != 0 {
		t.Fatalf("exit %d, %q", o.code, o.err)
	}
	there := p.there()
	if read(t, filepath.Join(there, "data.txt")) != "d\nw\n" {
		t.Fatal("the run changed nothing in its place")
	}
	if read(t, filepath.Join(p.root, "data.txt")) != "d\n" {
		t.Error("what a run changed over there came here by itself")
	}
	o := run("./job.sh")
	if o.code != 0 || o.out != "d\n" && !strings.Contains(o.out, "d\n") || strings.Contains(o.out, "w") {
		t.Fatalf("the next push: exit %d, %q %q", o.code, o.out, o.err)
	}
	if p.there() != there || read(t, filepath.Join(there, "data.txt")) != "d\n" {
		t.Errorf("the place was not taken again, as it is here: %s", p.there())
	}
}

// What errand wrote, changed over there and brought back, is no change behind its back any more
func TestWhatIsBroughtBackIsNoObstacle(t *testing.T) {
	p := newPlace(t)
	p.write("errand-envs.py", "import errand\nerrand.envs[ \"box\" ] = errand.Env( [ errand.Ssh( host = \"box\", ) ] )\n")
	p.write("job.sh", "#!/bin/sh\n[ -n \"$1\" ] && echo \"$1\" > data/a.txt; echo ran\n")
	p.write("data/a.txt", "one\n")
	run := func(pull bool, arg string) outcome {
		t.Helper()
		words := []string{"run", "--env", "box"}
		if pull {
			words = append(words, "--pull", "data")
		}
		return p.errand("", append(words, "./job.sh", arg)...)
	}
	if o := run(true, "changed there"); o.code != 0 || read(t, filepath.Join(p.root, "data/a.txt")) != "changed there\n" {
		t.Fatalf("exit %d, %q", o.code, o.err)
	}
	p.write("data/a.txt", "changed here since\n")
	if o := run(false, ""); o.code != 0 {
		t.Fatalf("after it was brought back: exit %d, %q", o.code, o.err)
	}
	if o := run(false, "changed again"); o.code != 0 {
		t.Fatalf("exit %d, %q", o.code, o.err)
	}
	p.write("data/a.txt", "here too\n")
	if o := run(false, ""); o.code != 0 { // ( not brought back: a place is errand's all the same, ADR 0046 )
		t.Fatalf("and when it was not: exit %d, %q", o.code, o.err)
	}
}

// A push that is cut, its agent killed, leaves what it wrote errand's
func TestAPushThatIsCut(t *testing.T) {
	p := newPlace(t)
	p.write("errand-envs.py", "import errand\nerrand.envs[ \"box\" ] = errand.Env( [ errand.Ssh( host = \"box\", ) ] )\n")
	p.write("job.sh", "#!/bin/sh\necho ran\n")
	big := strings.Repeat("0123456789abcdef", 1<<12)
	for i := 0; i < 3000; i++ {
		p.write(fmt.Sprintf("many/%04d.txt", i), fmt.Sprint(i, big))
	}
	there := ""
	cmd := p.command("run", "--env", "box", "./job.sh")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if there == "" {
			there = p.there()
		}
		if _, err := os.Stat(filepath.Join(there, "many", "0200.txt")); there != "" && err == nil {
			break
		}
	}
	_ = exec.Command("pkill", "-9", "-f", filepath.Join(p.farCache(), "place")).Run()
	_ = cmd.Wait()
	_ = os.Remove(filepath.Join(there, ".errand-copy.lock"))
	if _, err := os.Stat(filepath.Join(there, ".errand-copy")); err == nil {
		t.Skip("it was through before it was cut")
	}
	if _, err := os.Stat(filepath.Join(there, "many", "0200.txt")); err != nil {
		t.Fatal("nothing was written before it was cut")
	}
	p.write("many/0100.txt", "changed here\n")
	_ = os.Remove(filepath.Join(p.root, "many", "0101.txt"))
	if o := p.errand("", "run", "--env", "box", "./job.sh"); o.code != 0 {
		t.Fatalf("the next push: exit %d, %q", o.code, o.err)
	}
	there = p.there() // ( the cut push's launch still holds its place: the next one may go to another, ADR 0046 )
	if _, err := os.Stat(filepath.Join(there, "many", "0101.txt")); err == nil || read(t, filepath.Join(there, "many", "0100.txt")) != "changed here\n" {
		t.Errorf("what errand wrote was not errand's")
	}
}

func TestWhatARunLeavesGoesIntoItsRecord(t *testing.T) {
	// ADR 0048: what a run leaves beside the sources, over there, is moved into its record, under left/, and comes back
	// with it; the run ends WARN, its code kept, and the next push finds nothing that is not errand's
	p := newPlace(t)
	p.write("errand-envs.py", `import errand
errand.envs[ "box" ] = errand.Env( [ errand.Ssh( host = "box" ) ] )
`)
	p.write("job.sh", "#!/bin/sh\necho ran\n")
	p.write("sub/keep.txt", "k\n")
	p.write("leaves.sh", "#!/bin/sh\necho w > rows.json; mkdir -p made; echo a > made/w_0.npy; echo b > sub/child_0.txt\n")
	run := func(script string) outcome {
		t.Helper()
		return p.errand("", "run", "--env", "box", script)
	}
	if o := run("./job.sh"); o.code != 0 {
		t.Fatalf("exit %d, %q", o.code, o.err)
	}
	o := run("./leaves.sh")
	there := p.there()
	if o.code != 0 || !strings.Contains(o.err, "left 3 files in the project's copy") {
		t.Fatalf("exit %d, %q", o.code, o.err)
	}
	if o.result.Status != "WARN" || len(o.result.Left) != 3 {
		t.Errorf("its record: %s %v", o.result.Status, o.result.Left)
	}
	for _, k := range []string{"rows.json", "made/w_0.npy", "sub/child_0.txt"} {
		if _, err := os.Stat(filepath.Join(there, filepath.FromSlash(k))); err == nil {
			t.Errorf("%s: still in the copy", k)
		}
		if _, err := os.Stat(filepath.Join(o.leaf, "left", filepath.FromSlash(k))); err != nil {
			t.Errorf("%s: not in its record here: %v", k, err)
		}
	}
	if read(t, filepath.Join(there, "sub", "keep.txt")) != "k\n" {
		t.Error("errand's own file was moved")
	}
	if o := run("./job.sh"); o.code != 0 || strings.Contains(o.err, "not written by errand") || o.result.Status != "PASS" {
		t.Errorf("the next push: exit %d, %s, %q", o.code, o.result.Status, o.err)
	}
}
