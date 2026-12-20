package filesync

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PullHere: what is under `paths` in a run's place `root`, into the project `live` it was laid from, as a pull from another
// machine brings it ( `--pull` ): a file that differs here is replaced, nothing here is deleted. A link of the place is
// skipped: it leads to the project already. -> the paths brought, from the root.
func PullHere(root, live string, paths []string) (brought []string, err error) {
	for _, p := range paths {
		p = strings.Trim(filepath.FromSlash(p), string(filepath.Separator))
		if p == "" || p == "." || strings.HasPrefix(p, "..") {
			continue
		}
		walked := filepath.WalkDir(filepath.Join(root, p), func(at string, d fs.DirEntry, werr error) error {
			if werr != nil {
				if errors.Is(werr, fs.ErrNotExist) {
					return nil
				}
				return werr
			}
			if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() {
				return nil
			}
			rel, _ := filepath.Rel(root, at)
			to := filepath.Join(live, rel)
			if sameFile(at, to) {
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return err
			}
			if err := copyFile(at, to); err != nil {
				return err
			}
			brought = append(brought, filepath.ToSlash(rel))
			return nil
		})
		if walked != nil && err == nil {
			err = walked
		}
	}
	sort.Strings(brought)
	return brought, err
}

// sameFile: whether `to` is there with the size and the date of `from` ( a copy keeps the date )
func sameFile(from, to string) bool {
	a, err := os.Stat(from)
	if err != nil {
		return false
	}
	b, err := os.Stat(to)
	return err == nil && b.Mode().IsRegular() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
