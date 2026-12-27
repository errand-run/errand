package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The runs of a command push the files of the command, whenever their turn comes: what changes meanwhile is for the
// next command ( ADR 0046 )
func TestARunPushesTheFilesOfItsCommand(t *testing.T) {
	p := newPlace(t)
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.project( exclude = [ "/.here" ] )
errand.envs[ "local" ] = stacks.Stack( [ ] )
errand.envs[ "box" ] = stacks.Stack( [ errand.Ssh( host = "box" ) ] )
`)
	// here, it changes the project's file, as the person would while the command goes on; there, it says what it sees
	p.write("job.sh", "#!/bin/sh\nw=there; [ -e .here ] && w=here\necho \"$w saw $( cat a.txt )\"\n[ $w = here ] && echo two, later > a.txt\nexit 0\n")
	p.write(".here", "")
	p.write("a.txt", "one\n")
	o := p.errand("", "run", "--grid=,", "--env", "local,box", "./job.sh")
	if o.code != 0 {
		t.Fatalf("exit %d %q %q", o.code, o.out, o.err)
	}
	if read(t, filepath.Join(p.root, "a.txt")) != "two, later\n" {
		t.Fatalf("the local run did not change it: %q", o.out)
	}
	there := p.there()
	if got := read(t, filepath.Join(there, "a.txt")); got != "one\n" {
		t.Errorf("pushed after the command: %q\n%s%s", got, o.out, o.err)
	}
	if strings.Count(o.out, "saw one") != 2 {
		t.Errorf("each run sees the files of the command: %q", o.out)
	}
	// the next command pushes what is there now
	o = p.errand("", "run", "--env", "box", "./job.sh")
	if o.code != 0 || read(t, filepath.Join(p.there(), "a.txt")) != "two, later\n" || !strings.Contains(o.out, "saw two, later") {
		t.Errorf("the next command: exit %d %q %q", o.code, o.out, o.err)
	}
	store := filepath.Join(p.outputs(), "state", "snapshots")
	tags, _ := filepath.Glob(filepath.Join(store, "20*"))
	var dirs []string
	for _, tag := range tags {
		if st, err := os.Stat(tag); err == nil && st.IsDir() && !strings.Contains(filepath.Base(tag), ".") {
			dirs = append(dirs, tag)
		}
	}
	// the latest holds what changed, the one before the rest: the second command copied a.txt alone
	if len(dirs) != 2 {
		t.Fatalf("tags: %v", dirs)
	}
	var held []string
	_ = filepath.Walk(dirs[1], func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			held = append(held, filepath.Base(path))
		}
		return nil
	})
	if len(held) != 1 || held[0] != "a.txt" {
		t.Errorf("the latest tag holds: %v", held)
	}
	// over there, both commands ran in one place: the first run left it free for the next push ( ADR 0046 )
	if places := p.places(); len(places) != 1 || p.there() != there {
		t.Errorf("places there: %v", places)
	}
	if o := p.errand("", "caches", "box"); o.code != 0 || !strings.Contains(o.out, "proj: 1 place, 0 held, 0 runs in them") {
		t.Errorf("errand caches: exit %d %q %q", o.code, o.out, o.err)
	}
	if o := p.errand("", "check", "box"); o.code != 0 {
		t.Errorf("errand check, with places: exit %d %q %q", o.code, o.out, o.err)
	}
}
