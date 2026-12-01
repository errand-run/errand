package system

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// many writers of one file at once: each succeeds, the file is one of theirs, whole, and nothing is left beside it
func TestWriteWholeAtOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	var wg sync.WaitGroup
	errs := make([]error, 32)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for range 20 {
				if err := WriteWhole(path, []byte(fmt.Sprintf(`{"writer":%d}`, i)), 0o644); err != nil {
					errs[i] = err
				}
			}
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("writer %d: %v", i, err)
		}
	}
	var n int
	if b, err := os.ReadFile(path); err != nil || func() bool { _, e := fmt.Sscanf(string(b), `{"writer":%d}`, &n); return e != nil }() {
		t.Fatalf("not whole: %q %v", b, err)
	}
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o644 { // Windows has no such modes
		t.Errorf("mode %v", st.Mode().Perm())
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("left beside it: %d entries", len(left))
	}
}
