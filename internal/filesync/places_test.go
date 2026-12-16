package filesync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlaceLayout(t *testing.T) {
	for _, c := range []struct {
		root string
		also []string
		want string
	}{
		{"/Users/h/Projects/errand", nil, "errand"},
		{"/Users/h/Projects/errand", []string{"../loom"}, "errand"},
		{"/Users/h/Projects/errand", []string{"../loom", "../../x"}, "Projects/errand"},
		{"/a", []string{"../../../b"}, "a"},
	} {
		if got := PlaceLayout(c.root, c.also); got != c.want {
			t.Errorf("PlaceLayout(%s, %v) = %s, not %s", c.root, c.also, got, c.want)
		}
	}
	if PlaceKey("m", "/a/b", "b", nil) == PlaceKey("m", "/a/b", "a/b", nil) || !strings.HasPrefix(PlaceKey("m", "/a/b", "b", nil), "b-") ||
		PlaceKey("m", "/a/b", "b", nil) == PlaceKey("m", "/a/b", "b", []string{"../c"}) {
		t.Error("PlaceKey")
	}
}

func TestPlaces(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	ask := PlaceAsk{Key: "proj-1", Layout: "proj", ID: "launch-1", Zones: []string{"/data-cache", "errand-cache"}}
	one, err := TakePlace(ask)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(one, filepath.Join("places", "proj-1", "1", "proj")) || !InPlace(one) || PlaceNumber(one) != "1" {
		t.Fatalf("the first place: %s", one)
	}
	for _, shared := range []string{"errand-outputs", "data-cache", "errand-cache"} { // what the places share, linked
		if target, err := os.Readlink(filepath.Join(one, shared)); err != nil || !strings.Contains(target, filepath.Join("proj-1", "shared")) {
			t.Errorf("%s is not shared: %q %v", shared, target, err)
		}
	}
	write := func(root, rel, text string) {
		t.Helper()
		p := filepath.Join(root, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(one, "run.py", "run 1\n")
	write(one, "src/a.py", "a 1\n")
	write(one, "data-cache/big.bin", "cached\n")
	_ = os.Symlink("src/a.py", filepath.Join(one, "link.py"))

	// a second launch while the first holds its place: a new place, filled from the first
	two, err := TakePlace(PlaceAsk{Key: "proj-1", Layout: "proj", ID: "launch-2", Zones: ask.Zones})
	if err != nil {
		t.Fatal(err)
	}
	if PlaceNumber(two) != "2" || read(t, filepath.Join(two, "src/a.py")) != "a 1\n" {
		t.Fatalf("the second place: %s", two)
	}
	if target, _ := os.Readlink(filepath.Join(two, "link.py")); target != filepath.FromSlash("src/a.py") {
		t.Errorf("a link not copied as a link: %q", target)
	}
	if read(t, filepath.Join(two, "data-cache/big.bin")) != "cached\n" {
		t.Error("the cache zone is not shared")
	}

	// two runs of the first launch wait in its place; the launch lets go
	jobA, jobB := t.TempDir(), t.TempDir() // their agent's records: running, as no `exit` is there
	WaitInPlace(one, "run-a", jobA)
	WaitInPlace(one, "run-b", jobB)
	ReleasePlace(one, "launch-1")
	// the first to go, others waiting: a place of its own, as the launch's
	a, err := RunInPlace(one, "run-a", jobA)
	if err != nil {
		t.Fatal(err)
	}
	if a == one || read(t, filepath.Join(a, "run.py")) != "run 1\n" {
		t.Fatalf("run-a, others waiting, ran in %s", a)
	}
	write(a, "run.py", "changed by a\n")
	write(a, "left.txt", "a's\n")
	// the last of the launch takes the launch's own
	b, err := RunInPlace(one, "run-b", jobB)
	if err != nil || b != one {
		t.Fatalf("run-b, the last, ran in %s ( %v )", b, err)
	}
	if read(t, filepath.Join(b, "run.py")) != "run 1\n" {
		t.Error("what run-a changed is seen by run-b")
	}

	// run-a ends: its place is free, and the next push takes it, the most recent free
	LeavePlace(a, "run-a")
	ReleasePlace(two, "launch-2")
	three, err := TakePlace(PlaceAsk{Key: "proj-1", Layout: "proj", ID: "launch-3"})
	if err != nil {
		t.Fatal(err)
	}
	if three != a && three != two {
		t.Errorf("a free place was not taken again: %s", three)
	}
	if LatestPlace("proj-1") != three {
		t.Errorf("the latest place: %s, not %s", LatestPlace("proj-1"), three)
	}
	seen := PlacesHere()
	if len(seen) != 1 || len(seen[0].Places) != 3 {
		t.Fatalf("PlacesHere: %+v", seen)
	}
	running := 0
	for _, p := range seen[0].Places {
		running += p.Runs
	}
	if running != 1 {
		t.Errorf("runs in the places: %d", running)
	}
}

func TestSyncTree(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	put := func(root, rel, text string) {
		p := filepath.Join(root, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(text), 0o644)
	}
	put(from, "a.txt", "a\n")
	put(from, "d/b.txt", "b\n")
	put(from, CopyState, "manifest\n")
	_ = os.MkdirAll(filepath.Join(from, lockName), 0o755)
	put(to, "gone.txt", "old\n")
	put(to, "d/b.txt", "other\n")
	put(to, CopyID, "its own\n")
	if err := syncTree(from, to); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(to, "a.txt")) != "a\n" || read(t, filepath.Join(to, "d/b.txt")) != "b\n" || read(t, filepath.Join(to, CopyState)) != "manifest\n" {
		t.Error("not made as `from`")
	}
	if _, err := os.Stat(filepath.Join(to, "gone.txt")); err == nil {
		t.Error("what `from` has not stayed")
	}
	if _, err := os.Stat(filepath.Join(to, lockName)); err == nil {
		t.Error("a lock was copied")
	}
	if read(t, filepath.Join(to, CopyID)) != "its own\n" {
		t.Error("a copy's id was replaced")
	}
}

func TestTidyPlaces(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	held, err := TakePlace(PlaceAsk{Key: "k", Layout: "p", ID: "launch"})
	if err != nil {
		t.Fatal(err)
	}
	free, err := TakePlace(PlaceAsk{Key: "k", Layout: "p", ID: "other"})
	if err != nil {
		t.Fatal(err)
	}
	ReleasePlace(free, "other")
	if got := TidyPlaces(0, true); len(got) != 1 || got[0] != free {
		t.Fatalf("a dry run: %v", got)
	}
	if _, err := os.Stat(free); err != nil {
		t.Fatal("a dry run removed it")
	}
	if got := TidyPlaces(1, false); len(got) != 0 {
		t.Errorf("a place pushed to today, removed: %v", got)
	}
	if got := TidyPlaces(0, false); len(got) != 1 {
		t.Errorf("removed: %v", got)
	}
	if _, err := os.Stat(free); err == nil {
		t.Error("still there")
	}
	if _, err := os.Stat(held); err != nil {
		t.Error("a held place was removed")
	}
}

// What a place held beside the project and is not asked for any more goes: a run would read it as it was then ( ADR 0056 )
func TestAPlaceHoldsOnlyTheNeighboursAsked(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	take := func(id string, beside ...string) string {
		t.Helper()
		at, err := TakePlace(PlaceAsk{Key: "proj-2", Layout: "up/proj", ID: id, Beside: beside})
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range beside { // ( what the push does )
			if err := os.MkdirAll(filepath.Join(at, b), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		return at
	}
	there := func(at, beside string) bool { _, err := os.Stat(filepath.Join(at, beside)); return err == nil }
	one := take("a", "../loom", "../../far/kit")
	two := take("b", "../loom", "../sdot") // a new place, filled from the first
	if !there(two, "../loom") || there(two, "../../far/kit") {
		t.Errorf("filled from another place, with what it held beside")
	}
	// a run that gets a place of its own has the same beside, and its place knows it
	WaitInPlace(two, "run", t.TempDir())
	own, err := RunInPlace(two, "run", t.TempDir())
	if err != nil || own == two || !there(own, "../sdot") {
		t.Fatalf("%s %v", own, err)
	}
	LeavePlace(own, "run")
	ReleasePlace(two, "b")
	ReleasePlace(one, "a")
	for i := 0; i < 3; i++ { // each is taken again, with nothing beside
		at := take("again" + string(rune('0'+i)))
		if there(at, "../loom") || there(at, "../sdot") || there(at, "../../far/kit") || !there(at, ".") {
			t.Errorf("%s holds what is not asked for", at)
		}
	}
	// nothing outside the place, nor the project itself
	if err := dropBeside(filepath.Dir(filepath.Dir(one)), "up/proj", []string{"../../..", "../../../x", "..", ".", "sub"}, nil); err != nil || !there(one, ".") {
		t.Errorf("%v", err)
	}
}
