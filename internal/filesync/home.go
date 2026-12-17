package filesync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/system"
)

// What a run wrote in its place, back in the project it was launched from ( ADR 0046, "What comes back" ). Three states are
// compared: what a file was at the launch, what it is here now, what the run left. Where it did not change here, the run's is
// written, as if it had run here; otherwise it stays in the run's `left/`, and nothing is touched.
//
// What is replaced here is kept first, in the run's `before/`. So two runs of one command that wrote one file differently can
// be told apart when the second comes back: what the first wrote here is taken back, and both stay in their `left/`.

const (
	BeforeDir = "before"    // in a run's directory: what was here in place of what it wrote
	homeName  = "home.json" // in the project's state: which run of a launch wrote what here
	homeLasts = 30 * 24 * time.Hour
)

// Coming is a run whose files come back
type Coming struct {
	Project string // the project here
	State   string // where errand keeps its state for it
	Leaf    string // the run's directory, here
	Launch  string // the command it was launched by: the runs it may have written the same file as
	Wrote   []Wrote
}

// cameHome: a file a run of a launch wrote here
type cameHome struct {
	Leaf     string `json:"leaf"`
	Now      string `json:"now"`
	Was      string `json:"was,omitempty"`
	Written  bool   `json:"written,omitempty"`
	Disputed bool   `json:"disputed,omitempty"` // two runs wrote it: neither is here
}

type launchHome struct {
	At    float64              `json:"at"`
	Files map[string]*cameHome `json:"files"`
}

// BackOut is a file another run had written here, taken back: its record is to say so
type BackOut struct{ Leaf, Path string }

// ComeHome: what a run wrote, put where it goes here -> the same list, each saying what became of it, and what was taken back
// of other runs of its launch
func ComeHome(c Coming) (out []Wrote, backed []BackOut, err error) {
	if len(c.Wrote) == 0 {
		return nil, nil, nil
	}
	if err := os.MkdirAll(c.State, 0o755); err != nil {
		return c.Wrote, nil, err
	}
	lf, err := os.OpenFile(filepath.Join(c.State, "."+homeName+".lock"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return c.Wrote, nil, err
	}
	defer lf.Close()
	if err := system.Lock(lf); err != nil {
		return c.Wrote, nil, err
	}
	defer system.Unlock(lf)

	said := loadHome(c.State)
	mine := said[c.Launch]
	if mine == nil {
		mine = &launchHome{Files: map[string]*cameHome{}}
		said[c.Launch] = mine
	}
	mine.At = now()
	for _, w := range c.Wrote {
		other := mine.Files[w.Path]
		switch {
		case other != nil && other.Leaf != c.Leaf && (other.Disputed || other.Now != w.Now):
			if other.Written && c.takeBack(w.Path, other) {
				backed = append(backed, BackOut{other.Leaf, w.Path})
			}
			other.Written, other.Disputed = false, true
			w.Here = "kept"
			Coming{State: c.State, Leaf: other.Leaf}.keepBase(Wrote{Path: w.Path, Was: other.Was})
		default:
			w.Here = c.bring(w)
			mine.Files[w.Path] = &cameHome{Leaf: c.Leaf, Now: w.Now, Was: w.Was, Written: w.Here == "written"}
		}
		if w.Here == "kept" {
			c.keepBase(w)
		}
		out = append(out, w)
	}
	removeEmpty(filepath.Join(c.Leaf, LeftDir))
	return out, backed, writeJSONWhole(filepath.Join(c.State, homeName), said)
}

// bring: one file, put here when what is here is still what the launch had
func (c Coming) bring(w Wrote) string {
	at, ok := c.at(w.Path)
	if !ok {
		return "kept"
	}
	left := filepath.Join(c.Leaf, LeftDir, filepath.FromSlash(w.Path))
	switch here := stateOf(at); {
	case here == w.Now:
		_ = os.Remove(left)
		return "same"
	case here != w.Was || w.Was == unknownState:
		return "kept"
	}
	if w.Was != "" { // what it replaces, kept first
		before := filepath.Join(c.Leaf, BeforeDir, filepath.FromSlash(w.Path))
		if os.MkdirAll(filepath.Dir(before), 0o755) != nil || copyTree(at, before) != nil {
			return "kept"
		}
	}
	if w.Now == "" {
		if os.Remove(at) != nil {
			return "kept"
		}
		return "written"
	}
	if replace(left, at) != nil {
		return "kept"
	}
	return "written"
}

// Kept: the files of a run that wait for the person
func Kept(wrote []Wrote) (out []Wrote) {
	for _, w := range wrote {
		if w.Here == "kept" {
			out = append(out, w)
		}
	}
	return out
}

// takeBack: what another run wrote here, back into its `left/`, and what was here before it -- unless it changed since
func (c Coming) takeBack(key string, other *cameHome) bool {
	at, ok := c.at(key)
	if !ok || stateOf(at) != other.Now {
		return false
	}
	rel := filepath.FromSlash(key)
	if other.Now != "" && replace(at, filepath.Join(other.Leaf, LeftDir, rel)) != nil {
		return false
	}
	if other.Was == "" {
		return true
	}
	return replace(filepath.Join(other.Leaf, BeforeDir, rel), at) == nil
}

// at: where a file of the project is here; false for a path that leaves the project, by its name or by a link on its way
func (c Coming) at(key string) (string, bool) {
	rel := filepath.FromSlash(key)
	if !filepath.IsLocal(rel) {
		return "", false
	}
	dir := c.Project
	parts := strings.Split(rel, string(filepath.Separator))
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		if st, err := os.Lstat(dir); err == nil && !st.IsDir() {
			return "", false
		}
	}
	return filepath.Join(c.Project, rel), true
}

// replace: `from` moved to `to`, whole at every moment: what reads `to` finds one or the other
func replace(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	part := filepath.Join(filepath.Dir(to), "."+filepath.Base(to)+partSuffix)
	_ = os.RemoveAll(part)
	if err := moveAside(from, part); err != nil {
		return err
	}
	if err := os.Rename(part, to); err != nil {
		_ = moveAside(part, from)
		return err
	}
	return nil
}

// removeEmpty: the directories under `dir` that hold nothing any more, itself included
func removeEmpty(dir string) {
	listed, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range listed {
		if e.IsDir() {
			removeEmpty(filepath.Join(dir, e.Name()))
		}
	}
	_ = os.Remove(dir) // ( refused when it holds something )
}

// loadHome: what the runs of each launch wrote here, those of long ago left out
func loadHome(state string) map[string]*launchHome {
	said := map[string]*launchHome{}
	if data, err := os.ReadFile(filepath.Join(state, homeName)); err == nil && json.Unmarshal(data, &said) != nil {
		said = map[string]*launchHome{}
	}
	for id, l := range said {
		if l == nil || l.Files == nil || now()-l.At > homeLasts.Seconds() {
			delete(said, id)
		}
	}
	return said
}
