package filesync

import (
	"os"
	"path/filepath"

	"github.com/errand-run/errand/internal/dirlock"
	"github.com/errand-run/errand/internal/kit"
)

// Who holds a copy's lock: said in it, so that one its process died over is nobody's at once. One of another machine that
// shares the disk is nobody's once it has said nothing for a minute ( it says it is there every 10 s, dirlock ).

const lockOwner = "owner.json"

// StaleLock: why the lock of a copy is nobody's any more; "" when there is none, or when it may be held
func StaleLock(root string) string {
	return dirlock.Why(filepath.Join(root, lockName), dirlock.How{Owner: lockOwner})
}

// Locked: whether a copy is locked
func Locked(root string) bool { return kit.IsDir(filepath.Join(root, lockName)) }

// Unlock: the lock of a copy removed, when it is nobody's
func Unlock(root string) bool {
	return StaleLock(root) != "" && dirlock.Break(filepath.Join(root, lockName), dirlock.How{Owner: lockOwner})
}

// CopySeen: what is there to say of a copy, read from what errand keeps in it
type CopySeen struct {
	Path    string         `json:"path"`
	Gone    bool           `json:"gone,omitempty"`    // a record, and nothing there
	Bare    bool           `json:"bare,omitempty"`    // a directory without a manifest
	Old     bool           `json:"old,omitempty"`     // a manifest that does not say whose its files are
	Lock    string         `json:"lock,omitempty"`    // why its lock is nobody's
	Cut     bool           `json:"cut,omitempty"`     // a push was cut
	Aside   int            `json:"aside,omitempty"`   // how many pushes moved files aside
	Foreign int            `json:"foreign,omitempty"` // files errand did not write, that it knows of
	Origin  map[string]any `json:"origin,omitempty"`
}

func SeeCopy(root string) CopySeen {
	out := CopySeen{Path: root}
	if !kit.IsDir(root) {
		out.Gone = true
		return out
	}
	m := loadManifest(filepath.Join(root, CopyState))
	out.Bare = m == nil
	if m != nil {
		out.Old, out.Foreign = !m.owns, len(m.foreign)
	}
	out.Lock = StaleLock(root)
	out.Cut = kit.Exists(filepath.Join(root, writesName)) && !Locked(root)
	if kept, err := os.ReadDir(filepath.Join(root, spared)); err == nil {
		out.Aside = len(kept)
	}
	out.Origin = kit.ReadJSON(filepath.Join(root, CopyOrigin))
	return out
}
