package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Data at an address on another machine ( ADR 0045 ): straight from that machine when the one that asks reaches it;
// through the machine that follows the run when it does not; not copied at all where the source is seen as it is;
// declared at launch; its last copy given when its source is out of reach; listed, and removed by hand.
func TestDataFromAnotherMachine(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	// machines of their own: a home, errand's directory and a queue each; `twin` sees this machine's file system, the
	// others each their own; a machine over there cannot reach `other`, which this one reaches
	ssh := filepath.Join(filepath.Dir(p.root), "ssh-data")
	far := p.far
	_ = os.WriteFile(ssh, []byte(`#!/bin/sh
while [ $# -gt 0 ]; do case "$1" in -o|-p|-i|-J) shift 2;; -*) shift;; *) break;; esac; done
host="$1"; shift
echo "$host: $*" >> `+far+`/log
[ -f `+far+`/$host-off ] && { echo "ssh: connect to host $host port 22: Connection refused" >&2; exit 255; }
[ -n "$ERRAND_FAR_SIDE" ] && [ "$host" = other ] && { echo "ssh: connect to host other port 22: Connection refused" >&2; exit 255; }
if [ "$host" = twin ]; then export ERRAND_TEST_FS=; else export ERRAND_TEST_FS=$host; fi
mkdir -p `+far+`/$host/home `+far+`/$host/cache `+far+`/$host/queue
export HOME=`+far+`/$host/home ERRAND_CACHE_DIR=`+far+`/$host/cache XDG_RUNTIME_DIR=`+far+`/$host/queue SHELL=/bin/sh ERRAND_FAR_SIDE=1
cd "$HOME" && exec /bin/sh -c "$*"
`), 0o755)
	p.env = append(p.env, "ERRAND_SSH="+ssh)
	p.write("errand-conf.py", `import errand
from errand import layers, stacks
errand.envs[ 'local' ] = stacks.Stack( [ ] )
for h in ( 'box', 'other', 'twin' ):
    errand.envs[ h ] = stacks.Stack( [ errand.Ssh( host = h ) ] )
`)
	for _, h := range []string{"box", "other", "twin"} { // ( the machines this one knows: work was sent there )
		if o := p.errand("", "run", "-q", "--env", h, "true"); o.code != 0 {
			t.Fatalf("%s: exit %d %q", h, o.code, o.err)
		}
	}
	src := filepath.Join(far, "other", "home", "petsc-systems")
	for rel, text := range map[string]string{"a.txt": "A from other\n", "sub/b.txt": "B\n"} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(src, rel)), 0o755)
		_ = os.WriteFile(filepath.Join(src, rel), []byte(text), 0o644)
	}
	address := "errand://other" + src
	read := `d="$("$ERRAND" local-path ` + address + `)" && cat "$d/a.txt" "$d/sub/b.txt" && echo "$d"`

	// straight from the machine that holds it: a copy here, in the copies of this file system
	o := p.errand("", "run", "-q", "sh", "-c", read)
	lines := strings.Split(strings.TrimSpace(o.out), "\n")
	copies := filepath.Join(p.cache(), "held", "data")
	if o.code != 0 || len(lines) != 3 || lines[0] != "A from other" || !strings.HasPrefix(lines[2], copies+"/") || !strings.HasSuffix(lines[2], "/petsc-systems") {
		t.Fatalf("straight: exit %d %q %q", o.code, o.out, o.err)
	}
	if len(o.result.Data) != 1 || o.result.Data[0]["kind"] != "copy" || len(o.result.Data[0]["sha256"].(string)) != 64 {
		t.Errorf("the run's record: %v", o.result.Data)
	}
	path := lines[2]
	// from Python, the same copy
	p.write("job.py", "import errand\nfrom errand import layers, stacks\np = errand.local_path( "+pyQuote(address)+" )\nprint( p )\nprint( ( p / 'a.txt' ).read_text(), end = '' )\n")
	if o = p.errand("", "run", "-q", "job.py"); o.code != 0 || o.out != path+"\nA from other\n" {
		t.Errorf("from Python: exit %d %q %q", o.code, o.out, o.err)
	}

	// a machine that sees this one's file system: the path as it is, nothing copied
	shared := p.write("shared/x.txt", "shared\n")
	if o = p.errand("", "run", "-q", "sh", "-c", `"$ERRAND" local-path errand://twin`+shared); o.code != 0 || strings.TrimSpace(o.out) != shared {
		t.Errorf("a shared file system: exit %d %q %q", o.code, o.out, o.err)
	} else if o.result.Data[0]["kind"] != "source" {
		t.Errorf("a shared file system: %v", o.result.Data)
	}

	// a machine that has no way to the source: through the machine that follows the run
	o = p.errand("", "run", "--env", "box", "sh", "-c", `cat "$("$ERRAND" local-path `+address+`)/a.txt"`)
	if o.code != 0 || o.out != "A from other\n" || !strings.Contains(o.err, "passed on through") {
		t.Fatalf("through this machine: exit %d %q %q", o.code, o.out, o.err)
	}
	boxCopies := filepath.Join(far, "box", "cache", "main", "held", "data")
	if kept, _ := filepath.Glob(filepath.Join(boxCopies, "*", "petsc-systems", "sub", "b.txt")); len(kept) != 1 {
		t.Errorf("the copy over there: %v", kept)
	}

	// declared at launch: copied before the run takes its turn, found there by the run
	other2 := filepath.Join(far, "other", "home", "mesh.bin")
	_ = os.WriteFile(other2, []byte("a mesh\n"), 0o644)
	o = p.errand("", "run", "--env", "box", "--data", "errand://other"+other2, "sh", "-c", `cat "$("$ERRAND" local-path errand://other`+other2+`)"`)
	if o.code != 0 || o.out != "a mesh\n" || strings.Count(o.err, "passed on through") != 1 {
		t.Errorf("--data: exit %d %q %q", o.code, o.out, o.err)
	}

	// its source out of reach: the last copy known, said so
	_ = os.WriteFile(filepath.Join(far, "other-off"), nil, 0o644)
	_ = exec.Command("pkill", "-f", filepath.Join(far, "other", "cache")).Run()
	o = p.errand("", "run", "--env", "box", "sh", "-c", `cat "$("$ERRAND" local-path `+address+`)/a.txt"`)
	if o.code != 0 || o.out != "A from other\n" || !strings.Contains(o.err, "the copy of") {
		t.Errorf("out of reach, over there: exit %d %q %q", o.code, o.out, o.err)
	}
	by := p.command("local-path", address) // ( typed here, not in a run: the same )
	if out, err := by.Output(); err != nil || strings.TrimSpace(string(out)) != path {
		t.Errorf("out of reach, typed here: %v %q", err, out)
	}

	// listed with the caches, removed by hand only
	if o = p.errand("", "caches"); !strings.Contains(o.out, "data: 1 entries, 15 B") || !strings.Contains(o.out, "every project") {
		t.Errorf("errand caches: %q %q", o.out, o.err)
	}
	if o = p.errand("", "caches", "--unused", "0"); o.code != 0 || !strings.Contains(o.out, "removed") {
		t.Errorf("errand caches --unused 0: %q %q", o.out, o.err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Errorf("still there: %s", path)
	}
}

func pyQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `\'`) + "'" }
