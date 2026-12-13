package chanlib

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The two files are chan's Go port as it is ( ADR 0051 ), when chan is beside: what is drawn is its own.
func TestItIsChansPort(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	beside := filepath.Join(home, "Projects", "chan", "go")
	for _, name := range []string{"chan.go", "render.go"} {
		theirs, err := os.ReadFile(filepath.Join(beside, name))
		if err != nil {
			t.Skip("chan is not beside: ", err)
		}
		ours, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(ours, theirs) {
			t.Errorf("internal/chanlib/%s is not chan's go/%s: copy it again", name, name)
		}
	}
}
