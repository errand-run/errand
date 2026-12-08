package data

import (
	"crypto/sha256"
	"encoding"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/caches"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/system"
)

const (
	heldName   = "held"              // errand's own caches, in its directory
	cacheName  = "data"              // the copies
	workName   = ".errand-work"      // what is under way ( the download's word, ADR 0013 )
	writerMark = "errand-data"       // in the cache: its writer is errand
	saveEvery  = 8 << 20             // a part's hash is written down every so many bytes: what a cut costs at most
	block      = 1 << 20             // what crosses in one frame
	lockStale  = 2 * time.Minute     // a transfer's lock not touched for that long was left by an agent that is gone
	partsDays  = 14 * 24 * time.Hour // a part nobody took up for that long can serve nobody: removed ( a dead entry )
)

func heldDir() string { return filepath.Join(kit.LocalCache(), heldName) }

// copiesAt: where the copies are, made or not -- what only reads them does not make them, nor write them down
func copiesAt() string { return filepath.Join(heldDir(), cacheName) }

var registered sync.Map // the directories made and written down by this process

// Dir: the copies of this machine's file system ( the one errand's directory is on ), made, and written down in
// the registry of caches ( ADR 0022 ) so that `errand caches` and the storage tab show them
func Dir() string {
	d := filepath.Join(heldDir(), cacheName)
	if _, done := registered.Load(d); done && kit.IsDir(d) {
		return d
	}
	registered.Store(d, true)
	{
		_ = os.MkdirAll(filepath.Join(d, "errand-cache-journal"), 0o755)
		if !kit.Exists(filepath.Join(d, writerMark)) {
			_ = os.WriteFile(filepath.Join(d, writerMark), []byte("the copies of data at an address ( ADR 0045 ): <sha256>/<name>\n"), 0o644)
		}
		tag := filepath.Join(heldDir(), "CACHEDIR.TAG")
		if !kit.Exists(tag) {
			_ = os.WriteFile(tag, []byte("Signature: 8a477f597d28d172789f06886806bc55\n# made by errand: copies of data, made again from their source\n"), 0o644)
		}
		register(heldDir())
	}
	return d
}

// register: errand's caches directory, in this machine's registry of caches, as a run's `$ERRAND_CACHES` is
func register(where string) {
	ident := filepath.Join(where, caches.CachesIdent)
	said := caches.CachesIdentOf(where)
	if said == nil {
		body, _ := json.Marshal(map[string]any{"id": kit.RandomID(), "host": system.Hostname(), "made": caches.NowIso(caches.Clock())})
		if f, err := os.OpenFile(ident, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
			_, _ = f.Write(body)
			f.Close()
		}
		said = caches.CachesIdentOf(where)
	}
	rec := filepath.Join(kit.LocalCache(), "caches", keyOf(where)[:16]+".json")
	_ = os.MkdirAll(filepath.Dir(rec), 0o755)
	_ = caches.WriteObject(rec, map[string]any{"path": where, "id": said["id"], "host": said["host"], "views": []string{""},
		"project": "every project", "seen": caches.NowIso(caches.Clock())}, false)
}

// ── the cache's entries ──────────────────────────────────────────────────────

func journal(line map[string]any) {
	host := strings.SplitN(system.Hostname(), ".", 2)[0]
	line["at"] = caches.NowIso(caches.Clock())
	_ = kit.AppendLine(filepath.Join(Dir(), "errand-cache-journal", fmt.Sprintf("%s-%d-errand.jsonl", host, os.Getpid())), line)
}

// noteMade: a copy laid out -- an entry of the cache, named by what it holds, with what it is a copy of
func noteMade(sha, label string, size int64) {
	journal(map[string]any{"op": "create", "entry": sha, "product": []string{sha}, "intermediate": []string{}, "needs": []string{},
		"shared": false, "size": size, "cost_s": 0, "deps": map[string]any{}, "label": label})
}

// noteUsed: a copy served
func noteUsed(sha string) { journal(map[string]any{"op": "use", "entries": []string{sha}}) }

// haveCopy: the copy under `sha`, when it is here -> its path ( by its name, else the one thing it holds )
func haveCopy(sha, name string) string {
	if sha == "" {
		return ""
	}
	d := filepath.Join(copiesAt(), sha)
	if name != "" {
		if kit.Lexists(filepath.Join(d, name)) {
			return filepath.Join(d, name)
		}
	}
	listed, err := os.ReadDir(d)
	if err != nil {
		return ""
	}
	for _, e := range listed {
		if !strings.HasPrefix(e.Name(), ".") {
			return filepath.Join(d, e.Name())
		}
	}
	return ""
}

// Known is what an address gave last, on this file system.
type Known struct {
	Address string      `json:"address"`
	FS      string      `json:"fs,omitempty"` // the address resolved: the file system, and the path on it
	Path    string      `json:"path,omitempty"`
	SHA256  string      `json:"sha256"`
	Kind    string      `json:"kind"`
	Name    string      `json:"name"`
	Size    int64       `json:"size"`
	At      float64     `json:"at"`
	Files   []FileEntry `json:"files,omitempty"` // what it held: a later version takes from it what did not change
}

func knownPath(a Address) string { return filepath.Join(copiesAt(), "by-address", a.Key()+".json") }

// known: what the address gave last, when its copy is still here
func known(a Address) *Known {
	var k Known
	data, err := os.ReadFile(knownPath(a))
	if err != nil || kit.JsonUnmarshal(data, &k) != nil || k.SHA256 == "" {
		return nil
	}
	if haveCopy(k.SHA256, k.Name) == "" {
		_ = os.Remove(knownPath(a)) // its copy was removed: an index of nothing is dead
		return nil
	}
	return &k
}

func remember(a Address, k Known) {
	k.Address, k.At = a.Raw, kit.Seconds(time.Now())
	_ = os.MkdirAll(filepath.Dir(knownPath(a)), 0o755)
	_ = kit.WriteRecord(knownPath(a), k)
}

// ── a file on its way ────────────────────────────────────────────────────────

func workDir(parts ...string) string {
	return filepath.Join(append([]string{copiesAt(), workName}, parts...)...)
}

// whole: a file arrived whole and checked, by its hash, until its copy is laid out
func whole(sha string) string { return workDir("files", sha) }

type partState struct {
	Offset int64  `json:"offset"`
	Hash   string `json:"hash"` // sha256's state at that offset
}

// part is a file on its way: what came so far, and the hash of it, written down every few blocks.
type part struct {
	sha, path string
	f         *os.File
	h         hash.Hash
	off       int64
	saved     int64
}

// openPart: the part of the file whose hash is `sha` -> where it stands: what came before a cut is kept, up to the
// last point its hash was written down
func openPart(sha string) (*part, error) {
	dir := workDir("parts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	p := &part{sha: sha, path: filepath.Join(dir, sha), h: sha256.New()}
	var st partState
	if data, err := os.ReadFile(p.path + ".state"); err == nil && kit.JsonUnmarshal(data, &st) == nil && st.Offset > 0 {
		raw, err := base64.StdEncoding.DecodeString(st.Hash)
		if err == nil && p.h.(encoding.BinaryUnmarshaler).UnmarshalBinary(raw) == nil {
			if info, err := os.Stat(p.path); err == nil && info.Size() >= st.Offset {
				p.off = st.Offset
			}
		}
	}
	if p.off == 0 {
		p.h = sha256.New()
	}
	f, err := os.OpenFile(p.path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := f.Truncate(p.off); err != nil {
		f.Close()
		return nil, err
	}
	if _, err := f.Seek(p.off, io.SeekStart); err != nil {
		f.Close()
		return nil, err
	}
	p.f, p.saved = f, p.off
	return p, nil
}

func (p *part) write(b []byte) error {
	if _, err := p.f.Write(b); err != nil {
		return err
	}
	p.h.Write(b)
	p.off += int64(len(b))
	if p.off-p.saved >= saveEvery {
		return p.save()
	}
	return nil
}

// save: where it stands, written down once what came is on the disk
func (p *part) save() error {
	if err := p.f.Sync(); err != nil {
		return err
	}
	raw, err := p.h.(encoding.BinaryMarshaler).MarshalBinary()
	if err != nil {
		return err
	}
	p.saved = p.off
	return kit.WriteRecord(p.path+".state", partState{Offset: p.off, Hash: base64.StdEncoding.EncodeToString(raw)})
}

// keep: a cut -- what came stays, for the next try
func (p *part) keep() {
	_ = p.save()
	p.f.Close()
}

// drop: what came is not the file asked for
func (p *part) drop() {
	p.f.Close()
	_ = os.Remove(p.path)
	_ = os.Remove(p.path + ".state")
}

var errNotIt = errors.New("not what was asked")

// finish: the file arrived -> kept whole under its hash, if it is the one asked for
func (p *part) finish() error {
	if err := p.f.Sync(); err != nil {
		p.f.Close()
		return err
	}
	p.f.Close()
	if got := fmt.Sprintf("%x", p.h.Sum(nil)); got != p.sha {
		_ = os.Remove(p.path)
		_ = os.Remove(p.path + ".state")
		return errNotIt
	}
	_ = os.MkdirAll(workDir("files"), 0o755)
	if err := os.Rename(p.path, whole(p.sha)); err != nil {
		return err
	}
	_ = os.Remove(p.path + ".state")
	return nil
}

// ── laid out ─────────────────────────────────────────────────────────────────

// layOut: the files of `m`, arrived whole, put together under its hash -> the copy's path. Read-only: a run that
// changes it makes a copy of its own ( a file's mode, not its directory's: the copy can be removed ).
func layOut(m *Manifest) (string, error) {
	final := filepath.Join(Dir(), m.SHA256)
	if p := haveCopy(m.SHA256, m.Name); p != "" {
		return p, nil
	}
	tmp := filepath.Join(Dir(), workName, "laying-"+kit.RandomID())
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	top := filepath.Join(tmp, m.Name)
	var modes []func(at string) // ( once laid out, at its final place: see below )
	place := func(f FileEntry, to string) error {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		from := whole(f.SHA256)
		if err := os.Link(from, to); err != nil { // ( one file twice in a directory: a link each, removed after )
			if err := copyFile(from, to); err != nil {
				return err
			}
		}
		mode := os.FileMode(0o444)
		if f.Exec {
			mode = 0o555
		}
		_ = os.Chmod(to, mode)
		_ = os.Chtimes(to, time.Now(), time.Unix(0, f.Mtime))
		rel, _ := filepath.Rel(tmp, to)
		modes = append(modes, func(at string) { _ = os.Chmod(filepath.Join(at, rel), mode) })
		return nil
	}
	if m.Kind == "file" {
		if err := place(m.Files[0], top); err != nil {
			return "", err
		}
	} else {
		for _, d := range m.Dirs {
			if err := os.MkdirAll(filepath.Join(top, filepath.FromSlash(d)), 0o755); err != nil {
				return "", err
			}
		}
		_ = os.MkdirAll(top, 0o755)
		for _, f := range m.Files {
			if err := place(f, filepath.Join(top, filepath.FromSlash(f.Key))); err != nil {
				return "", err
			}
		}
	}
	if err := os.Rename(tmp, final); err != nil {
		if p := haveCopy(m.SHA256, m.Name); p != "" { // laid out meanwhile, by another
			return p, nil
		}
		return "", err
	}
	for _, f := range m.Files { // ( what was only kept until then )
		_ = os.Remove(whole(f.SHA256))
	}
	for _, set := range modes { // read-only again: on Windows, removing a file one links to makes them both writable
		set(final)
	}
	noteMade(m.SHA256, m.Name, m.Size)
	return filepath.Join(final, m.Name), nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Tidy: what can serve nobody any more -- parts nobody took up for two weeks, and the record of what an address gave
// when its copy was removed by hand. A copy itself is never removed here ( ADR 0045 ): by hand only.
func Tidy(now time.Time) []string {
	var gone []string
	parts, _ := filepath.Glob(workDir("parts", "*"))
	for _, p := range parts {
		if st, err := os.Stat(p); err == nil && now.Sub(st.ModTime()) > partsDays {
			if os.Remove(p) == nil {
				gone = append(gone, p)
			}
		}
	}
	laid, _ := filepath.Glob(workDir("laying-*"))
	for _, p := range laid {
		if st, err := os.Stat(p); err == nil && now.Sub(st.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(p)
		}
	}
	indexes, _ := filepath.Glob(filepath.Join(copiesAt(), "by-address", "*.json"))
	for _, f := range indexes {
		var k Known
		if data, err := os.ReadFile(f); err == nil && kit.JsonUnmarshal(data, &k) == nil && haveCopy(k.SHA256, k.Name) == "" {
			_ = os.Remove(f)
		}
	}
	return gone
}
