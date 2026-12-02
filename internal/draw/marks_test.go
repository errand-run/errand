package draw

import (
	"bytes"
	"testing"
)

// Off a terminal, a row reads as its line alone: its mark is left out, wherever the writes cut it.
func TestARowOffATerminalIsItsLine(t *testing.T) {
	said := "before\n\x1b]errand-row;[\"adjust\", [[\"pts=6250\"]]]\x07adjust  pts=6250\nafter \x1b[1mbold\x1b[0m\n"
	want := "before\nadjust  pts=6250\nafter \x1b[1mbold\x1b[0m\n"
	for cut := 1; cut <= len(said); cut++ {
		var got bytes.Buffer
		w := WithoutMarks(&got)
		for at := 0; at < len(said); at += cut {
			_, _ = w.Write([]byte(said[at:min(at+cut, len(said))]))
		}
		if got.String() != want {
			t.Fatalf("written %d bytes at a time: %q", cut, got.String())
		}
	}
}
