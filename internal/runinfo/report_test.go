package runinfo

import (
	"os"
	"path/filepath"
	"testing"
)

// what `cargo test` prints on a terminal is coloured: its tests are read all the same
func TestCargoOnATerminal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stdout.txt")
	text := "\x1b[1m\x1b[92m     Running\x1b[0m unittests src/lib.rs\n\nrunning 3 tests\n" +
		"test tests::many ... \x1b[33mignored\x1b(B\x1b[m, slow\n" +
		"test tests::touching ... \x1b[32mok\x1b(B\x1b[m\n" +
		"test tests::apart ... \x1b[31mFAILED\x1b(B\x1b[m\n\n" +
		"test result: \x1b[31mFAILED\x1b(B\x1b[m. 1 passed; 1 failed; 1 ignored\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got := cargoEntries(path)
	want := []entryResult{{Name: "tests::many", Status: "SKIP", Message: "slow"}, {Name: "tests::touching", Status: "PASS"}, {Name: "tests::apart", Status: "FAIL"}}
	if len(got) != len(want) {
		t.Fatalf("%d entries read, %d printed: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].Status != want[i].Status || got[i].Message != want[i].Message {
			t.Errorf("entry %d: %+v, not %+v", i, got[i], want[i])
		}
	}
}

// a result on a line is short, the record keeping every digit; a parameter names a directory as it was typed
func TestNumbersAsTheySay(t *testing.T) {
	for v, want := range map[any]string{0.00012006216541993187: "0.0001201", 0.11788653643680345: "0.1179", 1e6: "1000000", 3.0: "3", "x": "x", true: "true"} {
		if got := Short(v); got != want {
			t.Errorf("Short(%v): %q, not %q", v, got, want)
		}
	}
	if got := paramsName(map[string]any{"n": 1e6, "tol": 1e-6, "x": 0.5}); got != "n=1000000,tol=1e-06,x=0.5" {
		t.Errorf("a run's parameters name it %q", got)
	}
}
