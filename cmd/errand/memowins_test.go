package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A memo both sides computed, with other bytes ( a GPU, threads ), is not kept two ways for good: the one computed first
// wins, on both sides, and the other is set aside in the memo zone's `.errand-work` ( Hugo, 2026-12-08 )
func TestTheMemoComputedFirstWins(t *testing.T) {
	p := newPlace(t)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.envs[ \"box\" ] = stacks.Stack( [ errand.Ssh( host = \"box\" ) ] )\n")
	memo := func(key, value string, at time.Time) {
		dir := filepath.Join(p.root, "errand-cache", "memo", "bench.reference", key)
		_ = os.MkdirAll(dir, 0o755)
		for name, text := range map[string]string{"value.pkl": value, "meta.json": `{"host": "here"}`} {
			f := filepath.Join(dir, name)
			_ = os.WriteFile(f, []byte(text), 0o644)
			_ = os.Chtimes(f, at, at)
		}
	}
	// over there, the run computes it again, an hour after this one: it comes back, and this one stays
	memo("k1", "here, first", time.Now().Add(-2*time.Hour))
	there := `d=errand-cache/memo/bench.reference/k1; rm -rf $d; mkdir -p $d; echo "there, later" > $d/value.pkl; echo '{"host": "there"}' > $d/meta.json; touch -t ` +
		time.Now().Add(-1*time.Hour).Format("200601021504") + ` $d/value.pkl $d/meta.json`
	o := p.errand("", "run", "--env", "box", "sh", "-c", there)
	if o.code != 0 {
		t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
	}
	if got := read(t, filepath.Join(p.root, "errand-cache/memo/bench.reference/k1/value.pkl")); got != "here, first" || strings.Contains(o.err, "not the same") {
		t.Errorf("the memo computed first, replaced here by a later one, or said a conflict: %q\n%s", got, o.err)
	}
	// the next push takes the first one there, the later one set aside
	o = p.errand("", "run", "--env", "box", "cat", "errand-cache/memo/bench.reference/k1/value.pkl")
	if o.code != 0 || o.out != "here, first" || !strings.Contains(o.err, "1 memo computed here first replaces the one on box") {
		t.Errorf("the next push: exit %d, %q %q", o.code, o.out, o.err)
	}
	if aside, _ := filepath.Glob(filepath.Join(p.there(), "errand-cache/memo/.errand-work/replaced/*/bench.reference/k1/value.pkl")); len(aside) != 1 {
		t.Errorf("the later one, set aside there: %v", aside)
	}
	// computed there first: it replaces the one here when it comes back
	memo("k2", "here, later", time.Now().Add(-1*time.Hour))
	there = `d=errand-cache/memo/bench.reference/k2; rm -rf $d; mkdir -p $d; printf "there, first" > $d/value.pkl; echo '{"host": "there"}' > $d/meta.json; touch -t ` +
		time.Now().Add(-3*time.Hour).Format("200601021504") + ` $d/value.pkl $d/meta.json`
	o = p.errand("", "run", "--env", "box", "sh", "-c", there)
	if got := read(t, filepath.Join(p.root, "errand-cache/memo/bench.reference/k2/value.pkl")); o.code != 0 || got != "there, first" ||
		!strings.Contains(o.err, "first replaces the one here") {
		t.Errorf("computed there first: exit %d, %q\n%s", o.code, got, o.err)
	}
	if aside, _ := filepath.Glob(filepath.Join(p.root, "errand-cache/memo/.errand-work/replaced/*/bench.reference/k2/value.pkl")); len(aside) != 1 {
		t.Errorf("the later one, set aside here: %v", aside)
	}
	if strings.Contains(o.err, "not the same here and on") {
		t.Errorf("a memo said as a conflict: %q", o.err)
	}
	// anything else of a cache zone is never replaced: two, said
	_ = os.WriteFile(filepath.Join(p.root, "errand-cache", "table.txt"), []byte("here"), 0o644)
	o = p.errand("", "run", "--env", "box", "sh", "-c", "echo there > errand-cache/other.txt; cp errand-cache/other.txt errand-cache/table.txt")
	if got := read(t, filepath.Join(p.root, "errand-cache/table.txt")); got != "here" || !strings.Contains(o.err, "errand-cache/table.txt not the same here and on") {
		t.Errorf("a file of a cache, not a memo: %q\n%s", got, o.err)
	}
	if got := read(t, filepath.Join(p.root, "errand-cache/other.txt")); got != "there\n" {
		t.Errorf("what a run adds to a cache over there comes back: %q", got)
	}
}

// A run's record says the memos it used: which reference it ran against
func TestARunSaysTheMemosItUsed(t *testing.T) {
	p := newPlace(t)
	p.env = append(p.env, python(t)...)
	p.write("errand-conf.py", "import errand\nfrom errand import layers, stacks\nerrand.project( )\n")
	p.write("ref.py", `import errand
from errand import layers, stacks
@errand.memo
def reference( n ): return n * 2
reference( 3 ); reference( 3 ); reference( 4 )
`)
	o := p.errand("", "run", "python3", "ref.py")
	if o.code != 0 || len(o.result.Memos) != 2 || o.result.Memos[0]["how"] != "computed" || o.result.Memos[0]["host"] == nil {
		t.Fatalf("first: exit %d, %v %q", o.code, o.result.Memos, o.err)
	}
	if o = p.errand("", "run", "python3", "ref.py"); len(o.result.Memos) != 2 || o.result.Memos[0]["how"] != "cache" || !strings.HasSuffix(fmt.Sprint(o.result.Memos[0]["function"]), "reference") {
		t.Errorf("again: %v %q", o.result.Memos, o.err)
	}
}
