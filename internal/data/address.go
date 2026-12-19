package data

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/system"
)

// Address is where a piece of data is, as it was written.
type Address struct {
	Raw     string
	Scheme  string // errand, http, https, file
	Machine string // errand://: the machine, as `errand machines` names it ( `here`: this one )
	Path    string // errand://, file://: absolute, on that machine, with / ( /C:/x for C:\x )
}

// Local: the path as the machine that holds it reads it
func (a Address) Local() string { return localPath(a.Path) }

// localPath: an address's path -> the path of this machine ( on Windows, /C:/x is C:\x )
func localPath(p string) string {
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// Parse: an address -> what it says. Later protocols ( s3://, ssh://, git+https:// ) are said to be later.
func Parse(raw string) (Address, error) {
	a := Address{Raw: raw}
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return a, fmt.Errorf("%s: an address ( errand://MACHINE/abs/path, http(s)://…, file:///abs/path )", raw)
	}
	a.Scheme = strings.ToLower(scheme)
	switch a.Scheme {
	case "http", "https":
		if _, err := url.Parse(raw); err != nil {
			return a, fmt.Errorf("%s: %v", raw, err)
		}
		return a, nil
	case "file":
		if !strings.HasPrefix(rest, "/") {
			return a, fmt.Errorf("%s: file:///abs/path, a path of the machine that asks", raw)
		}
		a.Path = cleanPath(rest)
		return a, nil
	case "errand":
		machine, p, _ := strings.Cut(rest, "/")
		if machine == "" || p == "" {
			return a, fmt.Errorf("%s: errand://MACHINE/abs/path", raw)
		}
		if un, err := url.PathUnescape(p); err == nil {
			p = un
		}
		a.Machine, a.Path = machine, cleanPath("/"+p)
		return a, nil
	case "git+https", "git+ssh", "git+file": // a commit of a repository, fetched as an archive of its files ( download.gitArchive )
		if _, err := download.ParseGit(raw); err != nil {
			return a, err
		}
		return a, nil
	case "s3", "ssh":
		return a, fmt.Errorf("%s: %s:// is not one errand reads yet ( errand://, http(s)://, git+https://, file:// )", raw, a.Scheme)
	}
	return a, fmt.Errorf("%s: %s:// is not an address errand reads ( errand://, http(s)://, file:// )", raw, a.Scheme)
}

func cleanPath(p string) string {
	if p = path.Clean(p); p == "." {
		return "/"
	}
	return p
}

// Name: what the copy is called -- the last part of the path, or of the URL's
func (a Address) Name() string {
	if a.Scheme == "http" || a.Scheme == "https" {
		return download.NameFromURL(a.Raw)
	}
	if download.IsGit(a.Raw) {
		return download.GitName(a.Raw)
	}
	if n := path.Base(a.Path); n != "/" && n != "." {
		return n
	}
	return "root"
}

// Key: a short name for the address as written, for the files kept about it
func (a Address) Key() string {
	sum := sha256.Sum256([]byte(a.Raw))
	return hex.EncodeToString(sum[:])[:32]
}

// Here: whether an errand:// address names this machine
func (a Address) Here() bool {
	m := strings.ToLower(a.Machine)
	if m == "here" || m == "localhost" {
		return true
	}
	for _, own := range []string{system.Hostname(), system.ShortHost(), reach.HereName()} {
		if own != "" && strings.EqualFold(own, a.Machine) {
			return true
		}
	}
	return false
}

// Route: how the machine an errand:// address names is reached from this one -- nil and true: it is this one; nil and
// false: this machine does not know it ( `errand machines` names those it knows )
func (a Address) Route() (*reach.HostSpec, bool) {
	ms := reach.Ledger(reach.HereName())
	for _, m := range ms { // the way of that name first: the ledger groups the ways that lead to one machine
		for _, n := range m.Notes {
			if n.Host == a.Machine || n.Label == a.Machine {
				spec := n.Spec()
				return &spec, false
			}
		}
	}
	for _, m := range ms {
		if m.Named(a.Machine) {
			return m.Spec(), m.Here()
		}
	}
	return nil, a.Here()
}

// Protocol is a way to the data of an address: what it holds, then each of its files, read from an offset ( reading
// by blocks, so that a cut costs only what was under way ). errand:// is one, through the agents; s3://, ssh:// and
// git+https:// will be others, with the credentials each tool already keeps.
type Protocol interface {
	// Look: what the address holds -- with each file's sha256 when `hashed`, else its size and mtime only
	Look(hashed bool) (*Manifest, error)
	// Read: one file, from `offset`, each block handed to `write` -> whether it was the same at the end as at the start
	Read(f FileEntry, offset int64, write func([]byte) error) (stable bool, err error)
	Close()
}
