package filesync

import (
	"os"
	"path/filepath"
	"testing"
)

// ADR 0048: runs that overlap in a copy -- the first to end only says what appeared, the last takes it into its record
func TestLeaveCopyWaitsForTheLastRun(t *testing.T) {
	root, recs := t.TempDir(), t.TempDir()
	write := func(rel, s string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "a")
	write("d/b.txt", "b")
	sel, _ := NewSelection([]string{"/skipped"}, false, []Zone{{"/cache", "cache"}})
	known := scanOr(root, sel, nil, false)
	known.owns = true
	if err := saveManifest(filepath.Join(root, trustedName), known); err != nil {
		t.Fatal(err)
	}
	saveSelection(root, sel)
	job1, job2 := filepath.Join(recs, "job1"), filepath.Join(recs, "job2")
	for _, j := range []string{job1, job2} {
		if err := os.MkdirAll(j, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	EnterCopy(root, "r1", job1)
	EnterCopy(root, "r2", job2)
	write("new.txt", "n")
	write("d/x.txt", "x")
	write("skipped/s.txt", "s")
	write("cache/c.txt", "c")

	first := LeaveCopy(root, "r1", filepath.Join(recs, "rec1"))
	if len(first.Moved) != 0 || len(first.Held) != 2 {
		t.Fatalf("the first to end: %+v", first)
	}
	if err := os.WriteFile(filepath.Join(job1, "exit"), []byte("0"), 0o644); err != nil {
		t.Fatal(err)
	}
	last := LeaveCopy(root, "r2", filepath.Join(recs, "rec2"))
	if len(last.Moved) != 2 || last.Moved[0] != "d/x.txt" || last.Moved[1] != "new.txt" {
		t.Fatalf("the last to end: %+v", last)
	}
	for _, k := range []string{"new.txt", "d/x.txt"} {
		if _, err := os.Stat(filepath.Join(recs, "rec2", LeftDir, filepath.FromSlash(k))); err != nil {
			t.Errorf("%s: not in the last run's record: %v", k, err)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(k))); err == nil {
			t.Errorf("%s: still in the copy", k)
		}
	}
	for _, k := range []string{"a.txt", "d/b.txt", "skipped/s.txt", "cache/c.txt"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(k))); err != nil {
			t.Errorf("%s: moved, though errand's, excluded or a cache's", k)
		}
	}
	if _, err := os.Stat(filepath.Join(root, runsName, "since")); err == nil {
		t.Error("the stretch of runs is not over")
	}
}

// A copy without errand's manifest ( a project's own tree ) is never touched
func TestLeaveCopyLeavesAProjectAlone(t *testing.T) {
	root, rec := t.TempDir(), t.TempDir()
	EnterCopy(root, "r", rec)
	_ = os.WriteFile(filepath.Join(root, "x.txt"), []byte("x"), 0o644)
	if got := LeaveCopy(root, "r", rec); len(got.Moved)+len(got.Held) != 0 {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(filepath.Join(root, "x.txt")); err != nil {
		t.Fatal(err)
	}
}
