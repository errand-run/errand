package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeMark(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, MarkName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A `.errand` says what its directory is: kept here, or a zone; read at every load, the root's own ignored.
func TestMarks(t *testing.T) {
	root := t.TempDir()
	writeMark(t, root, "local\n") // the root's: for the project above
	writeMark(t, filepath.Join(root, "renders"), "# CAD and renders\nlocal   # 2 GB of .blend\n")
	writeMark(t, filepath.Join(root, "renders", "inner"), "bogus\n") // inside a local one: never read
	writeMark(t, filepath.Join(root, "work", "data-cache"), "\ncache\n")
	writeMark(t, filepath.Join(root, "node_modules", "x"), "bogus\n") // not walked
	writeMark(t, filepath.Join(root, "old"), "bogus\n")               // excluded by the root: not walked

	d := empty(root)
	d.Settings.Exclude = []string{"/old"}
	if err := d.marks(); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(d.Settings.Exclude, "/renders") || slices.Contains(d.Settings.Exclude, "/") {
		t.Errorf("excludes: %v", d.Settings.Exclude)
	}
	if d.Settings.Zones["/work/data-cache"] != "cache" {
		t.Errorf("zones: %v", d.Settings.Zones)
	}
	if d.AllZones()["/work/data-cache"] != "cache" {
		t.Errorf("all zones: %v", d.AllZones())
	}

	// a word errand does not know, two words, nothing: stopped, naming the file and the line
	_ = os.Remove(filepath.Join(root, "old", MarkName))
	for text, says := range map[string]string{"locall\n": "line 1", "local\ncache\n": "one word only", "# nothing\n": "says nothing"} {
		writeMark(t, filepath.Join(root, "work"), text)
		err := empty(root).marks()
		if err == nil || !strings.Contains(err.Error(), says) || !strings.Contains(err.Error(), filepath.Join("work", MarkName)) {
			t.Errorf("%q: %v", text, err)
		}
	}
	_ = os.Remove(filepath.Join(root, "work", MarkName))

	// the root naming the same directory as another kind of zone
	d = empty(root)
	d.Settings.Zones = map[string]string{"/work/data-cache": "back"}
	if err := d.marks(); err == nil || !strings.Contains(err.Error(), "says cache") {
		t.Errorf("conflict: %v", err)
	}
}
