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

func TestAManifestThatDoesNotSayWhose(t *testing.T) {
	p := newPlace(t)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.envs[ \"box\" ] = stacks.Stack( [ errand.Ssh( host = \"box\" ) ] )\n")
	p.write("job.sh", "#!/bin/sh\necho ran\n")
	p.write("a.txt", "a\n")
	if o := p.errand("", "run", "--env", "box", "./job.sh"); o.code != 0 {
		t.Fatalf("exit %d %q", o.code, o.err)
	}
	there := p.there()
	// as the errand of before wrote it
	m := read(t, filepath.Join(there, ".errand-copy"))
	old := strings.Replace(m, `"foreign":[],`, "", 1)
	if old == m {
		t.Fatal("no `foreign` in the manifest")
	}
	_ = os.WriteFile(filepath.Join(there, ".errand-copy"), []byte(old), 0o644)
	p.write("a.txt", "changed\n")
	if o := p.errand("", "run", "--env", "box", "./job.sh"); o.code != 0 { // ( a place is errand's all the same, ADR 0046 )
		t.Errorf("exit %d %q", o.code, o.err)
	}
}

func TestACopyRemovedByHand(t *testing.T) {
	for _, alive := range []bool{true, false} {
		t.Run(fmt.Sprint("agent alive ", alive), func(t *testing.T) {
			p := newPlace(t)
			p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.envs[ \"box\" ] = stacks.Stack( [ errand.Ssh( host = \"box\" ) ] )\n")
			p.write("job.sh", "#!/bin/sh\necho ran\n")
			if o := p.errand("", "run", "--env", "box", "./job.sh"); o.code != 0 {
				t.Fatalf("exit %d %q", o.code, o.err)
			}
			there := p.there()
			o := p.errand("", "run", "--env", "box", "--batch", "-q", "./job.sh")
			id := strings.Fields(o.out)[0]
			time.Sleep(1500 * time.Millisecond)
			if !alive {
				_ = exec.Command("pkill", "-f", filepath.Join(p.farCache(), "place")).Run()
				time.Sleep(300 * time.Millisecond)
			}
			if err := os.RemoveAll(there); err != nil {
				t.Fatal(err)
			}
			// the runs' records are not in the place ( ADR 0046 ): the run that was not brought back yet is not lost
			if o := p.errand("", "status"); o.code != 0 || strings.Contains(o.out, id[:8]+"  gone") {
				t.Errorf("errand status: exit %d %q %q", o.code, o.out, o.err)
			}
			if o := p.errand("", "run", "--env", "box", "./job.sh"); o.code != 0 || o.out != "ran\n" || strings.Contains(o.err, "removed on") {
				t.Errorf("the next run: exit %d %q %q", o.code, o.out, o.err)
			}
			if _, err := os.Stat(filepath.Join(there, ".errand-copy")); err != nil {
				t.Errorf("the copy was not made again: %v", err)
			}
		})
	}
}
