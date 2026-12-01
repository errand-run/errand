package data

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/errand-run/errand/internal/caches"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/system"
)

// FileEntry is one file of what an address holds.
type FileEntry struct {
	Key    string `json:"key"` // from the address's path, `/` between parts; "" when the address is the file
	Size   int64  `json:"size"`
	Mtime  int64  `json:"mtime_ns"`
	Exec   bool   `json:"exec,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// Manifest is what an address holds, as its machine's agent sees it.
type Manifest struct {
	Kind   string      `json:"kind"` // file | dir
	Name   string      `json:"name"`
	Path   string      `json:"path"`             // on its machine
	FS     string      `json:"fs"`               // the file system it is on ( below )
	Net    bool        `json:"net,omitempty"`    // a network file system: other machines may see it
	Host   string      `json:"host,omitempty"`   // the machine that looked
	SHA256 string      `json:"sha256,omitempty"` // a file's, or a directory's manifest's; "" when not hashed
	Size   int64       `json:"size"`
	Files  []FileEntry `json:"files"`
	Dirs   []string    `json:"dirs,omitempty"` // the directories, so that an empty one is laid out too
}

// fsOf: the file system that holds `path`, as errand names it across machines ( ADR 0028 ): a network one by its
// source, a local one by its machine and its device. ADR 0028's ids are files errand writes in its own directories;
// a source is not errand's to write in, so its file system is named by its mount ( see ADR 0045 ). Tests make two
// errands of one machine two machines ( ERRAND_TEST_FS ).
func fsOf(path string) (string, bool) {
	m, key, ok := caches.MountOf(path)
	if !ok {
		key = "?:" + system.ShortHost()
	}
	if salt := os.Getenv("ERRAND_TEST_FS"); salt != "" {
		key = salt + "/" + key
	}
	return key, ok && m.Network
}

// LookPath: what `path` holds on this machine -- each file hashed when `hashed`, once per size and mtime ( kept in
// `<held>/hashes` ). Links to files are followed; links to directories are not ( a loop is not walked ).
func LookPath(path string, hashed bool) (*Manifest, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	m := &Manifest{Path: path, Name: filepath.Base(path), Host: system.Hostname()}
	m.FS, m.Net = fsOf(path)
	if st.Mode().IsRegular() {
		m.Kind = "file"
		m.Files = []FileEntry{{Size: st.Size(), Mtime: st.ModTime().UnixNano(), Exec: st.Mode()&0o111 != 0}}
	} else if st.IsDir() {
		m.Kind = "dir"
		err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(path, p)
			key := filepath.ToSlash(rel)
			if key == "." {
				return nil
			}
			if d.IsDir() {
				m.Dirs = append(m.Dirs, key)
				return nil
			}
			info, err := os.Stat(p) // ( a link: what it leads to )
			if err != nil || info.IsDir() || !info.Mode().IsRegular() {
				return nil
			}
			m.Files = append(m.Files, FileEntry{Key: key, Size: info.Size(), Mtime: info.ModTime().UnixNano(), Exec: info.Mode()&0o111 != 0})
			return nil
		})
		if err != nil {
			return nil, err
		}
		sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Key < m.Files[j].Key })
		sort.Strings(m.Dirs)
	} else {
		return nil, fmt.Errorf("%s: neither a file nor a directory", path)
	}
	for _, f := range m.Files {
		m.Size += f.Size
	}
	if hashed {
		if err := hashFiles(path, m); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// hashFiles: each file's sha256, kept with its size and mtime: computed again only when they changed
func hashFiles(root string, m *Manifest) error {
	keptAt := filepath.Join(heldDir(), "hashes", keyOf(root)+".json")
	kept := map[string]FileEntry{}
	if data, err := os.ReadFile(keptAt); err == nil {
		var was struct {
			Path  string      `json:"path"`
			Files []FileEntry `json:"files"`
		}
		if kit.JsonUnmarshal(data, &was) == nil && was.Path == root {
			for _, f := range was.Files {
				kept[f.Key] = f
			}
		}
	}
	changed := false
	for i := range m.Files {
		f := &m.Files[i]
		if k, ok := kept[f.Key]; ok && k.Size == f.Size && k.Mtime == f.Mtime && k.SHA256 != "" {
			f.SHA256 = k.SHA256
			continue
		}
		sum, err := hashOf(filepath.Join(root, filepath.FromSlash(f.Key)))
		if err != nil {
			return err
		}
		f.SHA256, changed = sum, true
	}
	if changed || len(kept) != len(m.Files) {
		_ = os.MkdirAll(filepath.Dir(keptAt), 0o755)
		_ = kit.WriteRecord(keptAt, map[string]any{"path": root, "files": m.Files})
	}
	m.SHA256 = m.identity()
	return nil
}

// identity: a file's hash; a directory's, the hash of its manifest ( each file's path, size and hash; its directories )
func (m *Manifest) identity() string {
	if m.Kind == "file" {
		return m.Files[0].SHA256
	}
	h := sha256.New()
	for _, f := range m.Files {
		fmt.Fprintf(h, "f\t%s\t%d\t%s\t%v\n", f.Key, f.Size, f.SHA256, f.Exec)
	}
	for _, d := range m.Dirs {
		fmt.Fprintf(h, "d\t%s\n", d)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func hashOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func keyOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:32]
}

// sameFiles: whether what this machine sees at the manifest's path is what its machine said, file by file ( size and
// mtime ): the same bytes, seen through another mount
func sameFiles(m *Manifest) bool {
	here, err := LookPath(m.Path, false)
	if err != nil || here.Kind != m.Kind || len(here.Files) != len(m.Files) {
		return false
	}
	for i, f := range here.Files {
		o := m.Files[i]
		if f.Key != o.Key || f.Size != o.Size || f.Mtime != o.Mtime {
			return false
		}
	}
	return true
}

// SeenFromHere: whether this machine sees the source of `m` as it is -- the same file system ( ADR 0028's grouping ),
// or a network one on which every file is there, with the size and mtime the source's agent said
func SeenFromHere(m *Manifest) bool {
	if _, err := os.Stat(m.Path); err != nil {
		return false
	}
	fs, net := fsOf(m.Path)
	if fs == m.FS && m.FS != "" && !strings.HasPrefix(fs, "?:") {
		return true
	}
	return (net || m.Net) && sameFiles(m)
}

var hashing sync.Mutex // one hashing of a large tree at a time on a machine is enough for its disk

// LookHashed: LookPath with hashes, one such look at a time in this process
func LookHashed(path string) (*Manifest, error) {
	hashing.Lock()
	defer hashing.Unlock()
	return LookPath(path, true)
}
