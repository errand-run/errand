package filesync

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// What stayed in a run's `left/` because this side had changed too, settled by the person ( ADR 0046, `errand merge` ): the
// run's version taken, the one here kept, or the two merged over what both started from.

const BaseDir = "base" // in a run's directory: what a file kept in `left/` was at the launch, for a merge

const (
	Merged = "merged"
	Theirs = "theirs" // the run's
	Mine   = "mine"   // the one here
)

// keepBase: what a file was at the launch, put beside the run's version while a snapshot of the project still holds it
func (c Coming) keepBase(w Wrote) {
	if w.Was == "" || w.Was == unknownState {
		return
	}
	held, _ := filepath.Glob(filepath.Join(c.State, "snapshots", "*"))
	for _, tag := range held {
		at := filepath.Join(tag, filepath.FromSlash(w.Path))
		if st, err := os.Lstat(at); err != nil || !st.Mode().IsRegular() || stateOf(at) != w.Was {
			continue
		}
		to := filepath.Join(c.Leaf, BaseDir, filepath.FromSlash(w.Path))
		if os.MkdirAll(filepath.Dir(to), 0o755) == nil {
			_ = copyTree(at, to)
		}
		return
	}
}

// Settle: one file a run left, settled `how` -> how many conflicts a merge left marked in it. What it replaces here goes to
// the run's `before/` first.
func (c Coming) Settle(w Wrote, how string) (conflicts int, err error) {
	if how == Mine {
		return 0, nil
	}
	at, ok := c.at(w.Path)
	if !ok {
		return 0, errors.New("a link is on its way here: nothing is written through it")
	}
	rel := filepath.FromSlash(w.Path)
	left, text := filepath.Join(c.Leaf, LeftDir, rel), []byte(nil)
	if how == Merged {
		if text, conflicts, err = c.merge(w, at, left); err != nil {
			return 0, err
		}
	}
	if stateOf(at) != "" {
		before := filepath.Join(c.Leaf, BeforeDir, rel)
		_ = os.RemoveAll(before)
		if err := os.MkdirAll(filepath.Dir(before), 0o755); err != nil {
			return 0, err
		}
		if err := copyTree(at, before); err != nil {
			return 0, err
		}
	}
	switch {
	case how == Theirs && w.Now == "":
		return 0, os.Remove(at)
	case how == Theirs:
		return 0, replace(left, at)
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(at); err == nil {
		mode = st.Mode().Perm()
	}
	part := at + partSuffix
	if err := os.WriteFile(part, text, mode); err != nil {
		return 0, err
	}
	return conflicts, replace(part, at)
}

// merge: the file here and the run's, over what both started from, by git's own merge of a file
func (c Coming) merge(w Wrote, here, left string) ([]byte, int, error) {
	base := filepath.Join(c.Leaf, BaseDir, filepath.FromSlash(w.Path))
	switch {
	case w.Now == "" || stateOf(here) == "":
		return nil, 0, errors.New("removed on one side: --theirs or --mine")
	case w.Was == "":
		base = os.DevNull // ( made on both sides )
	case stateOf(base) != w.Was:
		return nil, 0, errors.New("what both started from is not kept any more: --theirs or --mine")
	}
	for _, f := range []string{here, left} {
		if st, err := os.Lstat(f); err != nil || !st.Mode().IsRegular() || binary(f) {
			return nil, 0, errors.New("not a text: --theirs or --mine")
		}
	}
	var out, said bytes.Buffer
	cmd := exec.Command("git", "merge-file", "-p", "-L", "here", "-L", "at the launch", "-L", "the run's", here, base, left)
	cmd.Stdout, cmd.Stderr = &out, &said
	err := cmd.Run()
	var ended *exec.ExitError
	switch {
	case err == nil:
		return out.Bytes(), 0, nil
	case errors.As(err, &ended) && ended.ExitCode() > 0 && ended.ExitCode() < 128: // ( how many conflicts )
		return out.Bytes(), ended.ExitCode(), nil
	}
	return nil, 0, fmt.Errorf("git could not merge it ( %v %s ): --theirs or --mine", err, bytes.TrimSpace(said.Bytes()))
}

// binary: as git tells one: a zero byte near its beginning
func binary(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer f.Close()
	buf := make([]byte, 8000)
	n, _ := f.Read(buf)
	return bytes.IndexByte(buf[:n], 0) >= 0
}

// RunsKept: the runs whose files came back to this project lately, as its state knows them
func RunsKept(state string) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range loadHome(state) {
		for _, f := range l.Files {
			if !seen[f.Leaf] {
				seen[f.Leaf] = true
				out = append(out, f.Leaf)
			}
		}
	}
	return out
}
