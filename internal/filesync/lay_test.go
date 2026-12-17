package filesync

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

type laid struct {
	t           *testing.T
	live, place string
	store       string
	sel         *Selection
}

func newLaid(t *testing.T) *laid {
	dir := t.TempDir()
	sel, err := NewSelection([]string{".git", "__pycache__", "/data"}, false, []Zone{{"errand-outputs", "errand"}, {"build", "build"}, {".venv", "build"}, {"/held", "cache"}})
	if err != nil {
		t.Fatal(err)
	}
	l := &laid{t: t, live: filepath.Join(dir, "p"), place: filepath.Join(dir, "places", "1", "p"), store: filepath.Join(dir, "snapshots"), sel: sel}
	for rel, text := range map[string]string{"a.py": "a", "sub/b.py": "b", ".git/HEAD": "h", "data/big": "big", ".venv/x": "x", "build/o": "o", "held/c": "c", "sub/__pycache__/z": "z"} {
		l.write(l.live, rel, text)
	}
	if err := os.MkdirAll(l.place, 0o755); err != nil {
		t.Fatal(err)
	}
	return l
}

func (l *laid) write(root, rel, text string) {
	at := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		l.t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		l.t.Fatal(err)
	}
}

func (l *laid) lay() Laid {
	l.t.Helper()
	s, err := TakeSnapshot(l.live, l.store, l.sel)
	if err != nil {
		l.t.Fatal(err)
	}
	defer s.Release()
	out, err := LayPlace(s, l.place, l.sel)
	if err != nil {
		l.t.Fatal(err)
	}
	return out
}

func (l *laid) is(rel, want string) {
	l.t.Helper()
	got, err := os.ReadFile(filepath.Join(l.place, rel))
	if want == "" && err != nil {
		return
	}
	if string(got) != want {
		l.t.Errorf("%s in the place: %q, not %q ( %v )", rel, got, want, err)
	}
}

func (l *laid) linked(rel string) bool {
	to, err := os.Readlink(filepath.Join(l.place, rel))
	return err == nil && to == filepath.Join(l.live, rel)
}

func TestAPlaceIsLaidFromALaunch(t *testing.T) {
	l := newLaid(t)
	if got := l.lay(); got.Copied != 2 {
		t.Errorf("%d files copied, not 2", got.Copied)
	}
	l.is("a.py", "a")
	l.is("sub/b.py", "b")
	for _, live := range []string{".git", "data", ".venv", "held"} {
		if !l.linked(live) {
			t.Errorf("%s is not a link to the project's", live)
		}
	}
	l.is("build/o", "") // a build knows where its sources are: the place has its own
	l.is("sub/__pycache__/z", "")
	if got := l.lay(); got.Copied != 0 || got.Removed != 0 {
		t.Errorf("nothing changed, and %+v", got)
	}
}

// What a run before left in the place goes, and so does what the project has no more; its build stays
func TestAPlaceLaidAgain(t *testing.T) {
	l := newLaid(t)
	l.lay()
	l.write(l.place, "a.py", "the run's")
	l.write(l.place, "made/by/run", "m")
	l.write(l.place, "build/mine", "o")
	l.write(l.live, "sub/b.py", "b2")
	if err := os.RemoveAll(filepath.Join(l.live, "data")); err != nil {
		t.Fatal(err)
	}
	l.lay()
	l.is("a.py", "a")
	l.is("sub/b.py", "b2")
	l.is("made/by/run", "")
	l.is("build/mine", "o")
	if _, err := os.Lstat(filepath.Join(l.place, "data")); err == nil {
		t.Error("a link to what the project has no more")
	}
	if got, _ := os.ReadFile(filepath.Join(l.live, "a.py")); string(got) != "a" {
		t.Errorf("the project's own file was written: %q", got)
	}
}

// An edit older than a build made in the place is newer than it once laid: make and ninja go by dates
func TestAFileIsDatedWhenItIsLaid(t *testing.T) {
	l := newLaid(t)
	l.lay()
	l.write(l.live, "a.py", "older edit")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(l.live, "a.py"), old, old); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-time.Minute)
	l.lay()
	l.is("a.py", "older edit")
	if st, _ := os.Stat(filepath.Join(l.place, "a.py")); !st.ModTime().After(before) {
		t.Errorf("dated %v", st.ModTime())
	}
}

// What was live and is copied now is not written through its link, and the other way round
func TestWhatIsLiveMayChange(t *testing.T) {
	l := newLaid(t)
	l.lay()
	all := l.sel
	l.sel, _ = NewSelection([]string{".git", "/sub"}, false, []Zone{{"errand-outputs", "errand"}, {"/held", "cache"}})
	l.lay()
	if l.linked("data") || !l.linked("sub") {
		t.Error("data is copied now, and sub live")
	}
	l.is("data/big", "big")
	l.write(l.place, "data/big", "the run's")
	if got, _ := os.ReadFile(filepath.Join(l.live, "data/big")); string(got) != "big" {
		t.Errorf("written through: %q", got)
	}
	l.sel = all
	l.lay()
	if !l.linked("data") || l.linked("sub") {
		t.Error("and back")
	}
	if got, _ := os.ReadFile(filepath.Join(l.live, "sub/b.py")); string(got) != "b" {
		t.Errorf("the project's: %q", got)
	}
}

func TestWhatARunMakesUnderALiveName(t *testing.T) {
	l := newLaid(t)
	_ = os.RemoveAll(filepath.Join(l.live, "data"))
	l.lay()
	l.write(l.place, "data/new", "n")
	l.write(l.place, "__pycache__/z", "z")
	if wrote := TakeWrote(l.place, t.TempDir(), l.live); len(wrote) != 0 {
		t.Errorf("said as written too: %+v", wrote)
	}
	if got, _ := os.ReadFile(filepath.Join(l.live, "data/new")); string(got) != "n" {
		t.Errorf("not in the project: %q", got)
	}
	if kit.Lexists(filepath.Join(l.live, "__pycache__/z")) {
		t.Error("what is nobody's work went to the project")
	}
}
