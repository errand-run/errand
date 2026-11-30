package system

import (
	"os"
	"path/filepath"
)

// WriteWhole: `data` at `path`, whole or not at all -- written beside it under a name of its own and renamed. The name
// is this writer's alone: two processes that write the same file at once ( two pushes of one project, two runs reading
// one declaration ) each rename their own, and the last one wins, never "no such file".
func WriteWhole(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.part")
	if err != nil {
		return err
	}
	part := f.Name()
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Chmod(part, perm)
	}
	if err == nil {
		err = os.Rename(part, path)
	}
	if err != nil {
		_ = os.Remove(part)
	}
	return err
}
