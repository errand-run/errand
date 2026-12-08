package filesync

import (
	"os"
	"path/filepath"
	"testing"
)

// Two commands of one process ( a page's server runs several ): the first that ends does not let go of the tag the
// other still pushes from ( 2026-12-07: a grid launched by a page stopped on a file of its tag, removed meanwhile )
func TestTwoCommandsOfOneProcessHoldTheirTags(t *testing.T) {
	live, store := t.TempDir(), t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(live, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "1\n")
	sel, _ := NewSelection(nil, false, nil)
	first, err := TakeSnapshot(live, store, sel)
	if err != nil {
		t.Fatal(err)
	}
	second, err := TakeSnapshot(live, store, sel) // the same files: the same tag
	if err != nil || second.Tag != first.Tag {
		t.Fatalf("the second command: %v %v", second, err)
	}
	first.Release()
	write("a.txt", "2, another size\n")
	third, err := TakeSnapshot(live, store, sel) // another tag, and the store tidied
	if err != nil || third.Tag == second.Tag {
		t.Fatalf("the third command: %v %v", third, err)
	}
	if _, err := os.Stat(filepath.Join(second.holder("a.txt"), "a.txt")); err != nil {
		t.Errorf("a file of the tag the second command still uses is gone: %v", err)
	}
	second.Release()
	third.Release()
}
