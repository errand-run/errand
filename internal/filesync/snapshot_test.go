package filesync

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshot(t *testing.T) {
	live, store := t.TempDir(), filepath.Join(t.TempDir(), "snapshots")
	put := func(rel, text string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(filepath.Join(live, rel)), 0o755)
		if err := os.WriteFile(filepath.Join(live, rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("src/a.py", "a = 1\n")
	put("src/b.py", "b = 1\n")
	put("data-cache/big.bin", "cached\n")
	put("out/x.txt", "an output\n")
	_ = os.Symlink("src/a.py", filepath.Join(live, "link.py"))
	sel, err := NewSelection([]string{"/out"}, false, []Zone{{Pattern: "/data-cache", Kind: "cache"}})
	if err != nil {
		t.Fatal(err)
	}
	one, err := TakeSnapshot(live, store, sel)
	if err != nil {
		t.Fatal(err)
	}
	if !one.New || one.Sent != 2 {
		t.Errorf("first: %+v", one)
	}
	if read(t, filepath.Join(one.holder("src/a.py"), "src", "a.py")) != "a = 1\n" {
		t.Error("a file not in it")
	}
	if one.files.entries["link.py"].target != "src/a.py" {
		t.Errorf("a link: %+v", one.files.entries["link.py"])
	}
	for _, rel := range []string{"data-cache", "data-cache/big.bin", "out", "out/x.txt"} { // a cache zone is live, what is excluded is not pushed
		if _, in := one.files.entries[rel]; in {
			t.Errorf("%s in it", rel)
		}
	}
	// the same files: the same tag
	same, err := TakeSnapshot(live, store, sel)
	if err != nil || same.Tag != one.Tag || same.New {
		t.Fatalf("the same files: %+v %v", same, err)
	}
	// one changed: a new tag, the rest linked to the one before, which stays while a command uses it
	time.Sleep(10 * time.Millisecond)
	put("src/a.py", "a = 22\n")
	two, err := TakeSnapshot(live, store, sel)
	if err != nil || !two.New || two.Tag == one.Tag || two.Sent != 1 {
		t.Fatalf("one change: %+v %v", two, err)
	}
	if read(t, filepath.Join(two.holder("src/a.py"), "src", "a.py")) != "a = 22\n" || read(t, filepath.Join(one.holder("src/a.py"), "src", "a.py")) != "a = 1\n" {
		t.Error("the change, or the tag before")
	}
	if two.holder("src/b.py") != one.holder("src/b.py") {
		t.Error("an unchanged file is not held by the tag before")
	}
	if _, err := os.Stat(filepath.Join(store, two.Tag, "src", "b.py")); err == nil {
		t.Error("an unchanged file copied again")
	}
	// the tag before goes once no command uses it
	one.Release()
	same.Release()
	if _, err := os.Stat(filepath.Join(store, one.Tag)); err != nil {
		t.Fatal("gone too soon")
	}
	put("src/b.py", "b = 333\n")
	three, err := TakeSnapshot(live, store, sel)
	if err != nil {
		t.Fatal(err)
	}
	// one holds b.py for two, which a command uses: it stays; once two goes, it goes
	if _, err := os.Stat(filepath.Join(store, one.Tag)); err != nil {
		t.Error("a tag that holds files of a tag in use is gone")
	}
	if _, err := os.Stat(filepath.Join(store, two.Tag)); err != nil {
		t.Error("a tag a command still uses is gone")
	}
	two.Release()
	three.Release()
	if again, err := TakeSnapshot(live, store, sel); err != nil || again.Tag != three.Tag {
		t.Fatalf("again: %+v %v", again, err)
	}
	// three, the latest, holds b.py; two holds a.py for it, and stays; one holds nothing of it, and goes
	if three.holder("src/a.py") != filepath.Join(store, two.Tag) || three.holder("src/b.py") != filepath.Join(store, three.Tag) {
		t.Errorf("held: %s %s", three.holder("src/a.py"), three.holder("src/b.py"))
	}
	if _, err := os.Stat(filepath.Join(store, two.Tag)); err != nil {
		t.Error("a tag that holds files of the latest is gone")
	}
	if _, err := os.Stat(filepath.Join(store, one.Tag)); err == nil {
		t.Error("released, not the latest, holding nothing of it: it stays")
	}
	if _, err := os.Stat(filepath.Join(store, one.Tag+".json")); err == nil {
		t.Error("its list stays")
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
