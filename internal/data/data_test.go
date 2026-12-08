package data

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/caches"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
)

// a machine of its own: errand's directory in a temporary one
func place(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ERRAND_CACHE_DIR", filepath.Join(dir, "cache"))
	t.Setenv("ERRAND_INSTANCE", "")
	t.Setenv("ERRAND_TEST_FS", "")
	return dir
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func shaOf(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestAddresses(t *testing.T) {
	for raw, want := range map[string]Address{
		"errand://lmo/data/petsc-systems": {Scheme: "errand", Machine: "lmo", Path: "/data/petsc-systems"},
		"errand://lmo//data/x/":           {Scheme: "errand", Machine: "lmo", Path: "/data/x"},
		"file:///tmp/a b":                 {Scheme: "file", Path: "/tmp/a b"},
		"https://example.org/a.tar.gz":    {Scheme: "https"},
	} {
		got, err := Parse(raw)
		want.Raw = raw
		if err != nil || got != want {
			t.Errorf("%s: %+v %v", raw, got, err)
		}
	}
	for _, raw := range []string{"lmo:/data", "errand://lmo", "file://rel", "s3://bucket/key", "ftp://x/y"} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("%s: read", raw)
		}
	}
	if a, _ := Parse("https://x.org/dl/a%20b.bin?x=1"); a.Name() != "a_b.bin" {
		t.Errorf("a URL's name: %q", a.Name())
	}
}

// A directory crosses file by file, under the hash of its manifest; read-only; an entry of the cache, with its name and
// size; asked again, nothing is read.
func TestADirectoryIsCopiedOnce(t *testing.T) {
	dir := place(t)
	src := filepath.Join(dir, "src", "petsc-systems")
	write(t, filepath.Join(src, "a.bin"), []byte("A"))
	write(t, filepath.Join(src, "sub", "b.bin"), []byte("BB"))
	write(t, filepath.Join(src, "sub", "same.bin"), []byte("A")) // ( one file twice )
	_ = os.MkdirAll(filepath.Join(src, "empty"), 0o755)
	a, _ := Parse("errand://lmo" + src)
	reads := 0
	counted := &wrapped{Protocol: LocalSource{Path: src}, read: func(FileEntry, int64) { reads++ }}
	m, path, err := copyFrom(a, counted, "", &Transfer{}, func(*Transfer) {}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(Dir(), m.SHA256, "petsc-systems") || reads != 2 {
		t.Fatalf("%s, %d reads ( %s )", path, reads, m.SHA256)
	}
	for rel, text := range map[string]string{"a.bin": "A", "sub/b.bin": "BB", "sub/same.bin": "A"} {
		if got, err := os.ReadFile(filepath.Join(path, rel)); err != nil || string(got) != text {
			t.Errorf("%s: %q %v", rel, got, err)
		}
		if st, _ := os.Stat(filepath.Join(path, rel)); st.Mode().Perm()&0o222 != 0 {
			t.Errorf("%s: writable ( %v )", rel, st.Mode())
		}
	}
	if !kit.IsDir(filepath.Join(path, "empty")) {
		t.Error("an empty directory is part of it")
	}
	remember(a, Known{SHA256: m.SHA256, Kind: m.Kind, Name: m.Name, Files: m.Files})
	if _, again, err := copyFrom(a, counted, "", &Transfer{}, func(*Transfer) {}, nil); err != nil || again != path || reads != 2 {
		t.Errorf("asked again: %s %v, %d reads", again, err, reads)
	}
	// one file of it changes: a new copy, and only that file crosses
	write(t, filepath.Join(src, "a.bin"), []byte("A2"))
	m2, path2, err := copyFrom(a, counted, "", &Transfer{}, func(*Transfer) {}, nil)
	if err != nil || m2.SHA256 == m.SHA256 || path2 == path || reads != 3 {
		t.Errorf("one file changed: %s %v, %d reads", path2, err, reads)
	}
}

type wrapped struct {
	Protocol
	read func(FileEntry, int64)
	cut  int64 // a cut after so many bytes, when not 0
}

func (w *wrapped) Read(f FileEntry, offset int64, write func([]byte) error) (bool, error) {
	if w.read != nil {
		w.read(f, offset)
	}
	n := offset
	return w.Protocol.Read(f, offset, func(b []byte) error {
		if w.cut > 0 && n+int64(len(b)) > w.cut {
			return errors.New("the connection was lost")
		}
		n += int64(len(b))
		return write(b)
	})
}

// A cut keeps what came, up to where its hash was last written down; the next try goes on from there.
func TestACutIsTakenUpAgainByBlocks(t *testing.T) {
	dir := place(t)
	big := bytes.Repeat([]byte("0123456789abcdef"), 20<<16) // 20 MiB
	src := filepath.Join(dir, "big.bin")
	write(t, src, big)
	a, _ := Parse("errand://lmo" + src)
	cutting := &wrapped{Protocol: LocalSource{Path: src}, cut: 12 << 20}
	if _, _, err := copyFrom(a, cutting, "", &Transfer{}, func(*Transfer) {}, nil); err == nil {
		t.Fatal("not cut")
	}
	var st partState
	data, _ := os.ReadFile(filepath.Join(workDir("parts"), shaOf(big)+".state"))
	if kit.JsonUnmarshal(data, &st) != nil || st.Offset != 12<<20 { // ( a cut said is written down where it is; an agent
		// killed outright loses at most what came since the last 8 MiB )
		t.Fatalf("where it stands: %+v ( %s )", st, data)
	}
	var from []int64
	again := &wrapped{Protocol: LocalSource{Path: src}, read: func(_ FileEntry, off int64) { from = append(from, off) }}
	tr := &Transfer{}
	m, path, err := copyFrom(a, again, "", tr, func(*Transfer) {}, nil)
	if err != nil || len(from) != 1 || from[0] != 12<<20 {
		t.Fatalf("taken up from %v: %v", from, err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, big) || m.SHA256 != shaOf(big) || tr.Done != int64(len(big)) {
		t.Errorf("not the same bytes ( %d of %d )", tr.Done, len(big))
	}
	if left, _ := filepath.Glob(filepath.Join(workDir("parts"), "*")); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
	// a part that is not what its hash says is read again from the start
	write(t, filepath.Join(workDir("parts"), "0000"), []byte("x"))
}

// A file the source's agent sees change while it is read is read again, with what it is then; three times running,
// and the copy fails, naming it. Nothing is locked at the source.
func TestASourceThatChangesIsReadAgain(t *testing.T) {
	dir := place(t)
	src := filepath.Join(dir, "d")
	write(t, filepath.Join(src, "still.bin"), []byte("still"))
	write(t, filepath.Join(src, "moving.bin"), []byte("moving"))
	a, _ := Parse("errand://lmo" + src)
	// changed between the look and the read: read again, with the new look
	changes := 2
	moving := &wrapped{Protocol: LocalSource{Path: src}, read: func(f FileEntry, _ int64) {
		if f.Key == "moving.bin" && changes > 0 {
			changes--
			later := time.Now().Add(time.Duration(changes+1) * time.Minute)
			_ = os.Chtimes(filepath.Join(src, "moving.bin"), later, later)
		}
	}}
	if _, path, err := copyFrom(a, moving, "", &Transfer{}, func(*Transfer) {}, nil); err != nil || changes != 0 {
		t.Fatalf("twice changed, then still: %v ( %d )", err, changes)
	} else if got, _ := os.ReadFile(filepath.Join(path, "moving.bin")); string(got) != "moving" {
		t.Errorf("%q", got)
	}
	changes = 5
	write(t, filepath.Join(src, "moving.bin"), []byte("moving on"))
	_, _, err := copyFrom(a, moving, "", &Transfer{}, func(*Transfer) {}, nil)
	var changed *ChangedError
	if !errors.As(err, &changed) || len(changed.Keys) != 1 || changed.Keys[0] != "moving.bin" || changes != 5-tries {
		t.Errorf("always changing: %v ( %d left )", err, changes)
	}
	// the source's agent says so itself: what it reads is not what it was at the start
	fe := FileEntry{Key: "still.bin", Size: 5, Mtime: 1}
	if stable, err := readFile(src, fe, 0, func([]byte) error { return nil }); stable || err != nil {
		t.Errorf("another mtime than the look's: stable %v, %v", stable, err)
	}
}

// Where this machine sees the source itself, nothing is copied: its path, as it is; its hash checked when one is asked.
func TestASharedFileSystemIsNotCopied(t *testing.T) {
	dir := place(t)
	src := filepath.Join(dir, "shared", "x.bin")
	write(t, src, []byte("shared"))
	m, err := LookPath(src, false)
	if err != nil || !SeenFromHere(m) {
		t.Fatalf("the same file system: %v %+v", err, m)
	}
	other := *m
	other.FS, other.Net = "elsewhere:/dev/sda1", false
	if SeenFromHere(&other) {
		t.Error("another machine's local disk, taken for this one's")
	}
	other.Net = true // a network file system seen from both: the files say whether they are the same
	if !SeenFromHere(&other) {
		t.Error("a network file system, the same files: not seen")
	}
	other.Files = []FileEntry{{Size: 6, Mtime: 1}}
	if SeenFromHere(&other) {
		t.Error("a network file system, other files: taken for the same")
	}
	at := asAddressed(src)
	for _, address := range []string{"errand://here" + at, "file://" + at} {
		s, err := Ensure(Request{Address: address}, Hooks{})
		if err != nil || s.Path != src || s.Kind != "source" || s.SHA256 != "" {
			t.Errorf("%s: %+v %v", address, s, err)
		}
	}
	if s, err := Ensure(Request{Address: "errand://here" + at, SHA256: shaOf([]byte("shared"))}, Hooks{}); err != nil || s.SHA256 != shaOf([]byte("shared")) {
		t.Errorf("checked: %+v %v", s, err)
	}
	if _, err := Ensure(Request{Address: "errand://here" + at, SHA256: strings.Repeat("0", 64)}, Hooks{}); err == nil || !strings.Contains(err.Error(), "as asked") {
		t.Errorf("another hash: %v", err)
	}
	if kit.IsDir(filepath.Join(Dir(), shaOf([]byte("shared")))) {
		t.Error("copied")
	}
	// a machine nobody knows from here, and no copy: said, not waited for
	if _, err := Ensure(Request{Address: "errand://nowhere-known" + at}, Hooks{}); err == nil || !strings.Contains(err.Error(), "no way from") {
		t.Errorf("unknown machine: %v", err)
	}
}

// asAddressed: a path of this machine as an address writes it ( /C:/x for C:\x )
func asAddressed(p string) string {
	if p = filepath.ToSlash(p); !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

// Over the agents' frames: the source's agent looks and reads; the copy is made here. Its source gone, the last copy
// known is given, and said so.
func TestThroughALink(t *testing.T) {
	dir := place(t)
	src := filepath.Join(dir, "far", "data")
	write(t, filepath.Join(src, "one.bin"), bytes.Repeat([]byte("1"), 3<<20))
	write(t, filepath.Join(src, "two.bin"), []byte("2"))
	nearR, farW := io.Pipe()
	farR, nearW := io.Pipe()
	go reach.ServeLink(farR, farW, func(req map[string]any, f *reach.FarChan) {
		switch kit.Text(req["op"]) {
		case "data_look": // ( seen from another file system )
			m, err := LookPath(kit.Text(req["path"]), req["hashed"] == true)
			if err != nil {
				f.Fail("%v", err)
				return
			}
			m.FS = "far:" + m.FS
			f.Reply(map[string]any{"ok": true, "manifest": m})
		case "data_read":
			ServeRead(req, f)
		}
	})
	if err := reach.AwaitHello(nearR); err != nil {
		t.Fatal(err)
	}
	l := reach.NewLink(nearR, nearW, "far")
	defer l.Close()
	a, _ := Parse("errand://far" + src)
	tr := &Transfer{}
	rec := &recorder{a: a}
	s, err := fromSource(a, LinkSource{L: l, Path: src}, "", tr, rec, Hooks{})
	if err != nil || s.Kind != "copy" || !strings.HasPrefix(s.Path, Dir()) {
		t.Fatalf("%+v %v", s, err)
	}
	if got, _ := os.ReadFile(filepath.Join(s.Path, "one.bin")); len(got) != 3<<20 {
		t.Errorf("%d bytes", len(got))
	}
	_ = os.RemoveAll(src)
	if s2, ok := lastKnown(a, "", "its source is not there"); !ok || s2.Path != s.Path || s2.Kind != "last" || !strings.Contains(s2.Said, "the copy of") {
		t.Errorf("its source gone: %+v", s2)
	}
}

// The copies are a cache of ADR 0020's format: `errand caches` and the storage tab list them, with what they are a copy
// of, their size and last use; nothing goes by itself; by hand, they go.
func TestTheCopiesAreListedAndRemovedByHand(t *testing.T) {
	dir := place(t)
	src := filepath.Join(dir, "x.bin")
	write(t, src, []byte("contents"))
	a, _ := Parse("errand://lmo" + src)
	m, path, err := copyFrom(a, LocalSource{Path: src}, "", &Transfer{}, func(*Transfer) {}, nil)
	if err != nil {
		t.Fatal(err)
	}
	remember(a, Known{SHA256: m.SHA256, Kind: m.Kind, Name: m.Name})
	noteUsed(m.SHA256)
	found := false
	for _, rec := range caches.RegisteredCaches() {
		if rec["path"] == heldDir() {
			found = true
		}
	}
	if !found {
		t.Fatalf("not in the registry: %v", caches.RegisteredCaches())
	}
	s := caches.CacheSummary(Dir(), 30, true, true, caches.Clock())
	list, _ := s["list"].(map[string]any)
	e, _ := list[m.SHA256].(map[string]any)
	if s["entries"] != 1 || e == nil || e["label"] != "x.bin" || e["size"] != int64(8) || e["used"] == nil {
		t.Fatalf("%v", s)
	}
	// a year later, the machine's own round removes nothing of it: it is only unused
	if r := caches.PurgeCache(Dir(), caches.Clock()+365*86400, false, 1, "", nil); len(r["removed"].([]string)) != 0 || !kit.Exists(path) {
		t.Errorf("removed by itself: %v", r)
	}
	// asked by hand
	unused := 30.0
	if r := caches.PurgeCache(Dir(), caches.Clock()+40*86400, false, 1, "", &unused); len(r["removed"].([]string)) != 1 || kit.Exists(path) {
		t.Errorf("by hand: %v", r)
	}
	if known(a) != nil {
		t.Error("what an address gave, still said once its copy went")
	}
	// a part nobody took up for two weeks can serve nobody: it goes by itself
	stale := filepath.Join(workDir("parts"), strings.Repeat("a", 64))
	write(t, stale, []byte("x"))
	old := time.Now().Add(-15 * 24 * time.Hour)
	_ = os.Chtimes(stale, old, old)
	if gone := Tidy(time.Now()); len(gone) != 1 || kit.Exists(stale) {
		t.Errorf("a dead part: %v", gone)
	}
}
