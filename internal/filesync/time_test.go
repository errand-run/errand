package filesync

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A disk that keeps a file's date to the second ( Lustre, on Jean Zay ): what errand wrote there is still its own,
// and is neither "changed" when it is to be replaced, nor sent again.
func TestADiskThatKeepsTheSecond(t *testing.T) {
	sent := int64(1796125531043466367) // the date of the file here, to the nanosecond
	cases := []struct {
		disk int64
		same bool
	}{
		{sent, true},
		{sent - sent%100, true},           // to 100 ns ( Windows )
		{sent - sent%1_000, true},         // to the microsecond
		{sent - sent%1_000_000_000, true}, // to the second
		{sent - sent%1_000_000_000 + 1_000_000_000, false},
		{sent + 5_000, false}, // another write, a few microseconds later, on a disk that keeps them
	}
	for _, c := range cases {
		if got := sameTime(sent, c.disk); got != c.same {
			t.Errorf("sameTime(%d, %d) = %v", sent, c.disk, got)
		}
	}

	dir := t.TempDir()
	p := filepath.Join(dir, ".~pédalier.sc.lock")
	if err := os.WriteFile(p, make([]byte, 151), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Unix(0, sent-sent%1_000_000_000)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
	m := newManifest()
	m.owns = true
	m.entries[".~pédalier.sc.lock"] = entry{kind: "f", size: 151, mtimeNs: sent}
	st, _ := os.Lstat(p)
	if !m.asWritten(".~pédalier.sc.lock", p, st) {
		t.Fatal("a file errand wrote, dated to the second by its disk, is not taken for its own")
	}
	w := newWriter(dir, nil, m, spareDir())
	if lost := w.wouldLose([]string{".~pédalier.sc.lock"}, nil); len(lost) != 0 {
		t.Fatalf("replacing it would lose %v", lost)
	}
}
