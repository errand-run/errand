package filesync

import (
	"strings"
	"testing"
)

// a zone of memos that differs by dozens of files is said in one line, not one line a file
func TestConflictsAreSaidOncePerZone(t *testing.T) {
	var said []string
	conflicts := [][2]string{
		{"errand-cache/memo/a/value.npz", "errand-cache ( cache zone )"},
		{"errand-cache/memo/b/value.npz", "errand-cache ( cache zone )"},
		{"errand-cache/memo/c/value.npz", "errand-cache ( cache zone )"},
		{"data-cache/x.bin", "data-cache ( cache zone )"},
	}
	sayConflicts(conflicts, "lmo", func(s string) { said = append(said, s) })
	if len(said) != 2 {
		t.Fatalf("%d lines, want 2: %q", len(said), said)
	}
	if !strings.Contains(said[0], "3 files ( errand-cache/memo/a/value.npz, … )") || !strings.Contains(said[0], "on lmo") {
		t.Errorf("the memo zone: %q", said[0])
	}
	if !strings.Contains(said[1], ": data-cache/x.bin not the same") {
		t.Errorf("one file: %q", said[1])
	}
}
