package runinfo

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/errand-run/errand/internal/project"
)

// Starts: the words that start a file of the project run whole, as its runner says ( `errand.Script` ): none for a `.py`, which
// is the place's Python's, nor for what is run as it is
func Starts(runners map[string]project.Runner, file string) []string {
	for _, r := range runners {
		if r.Type != "Script" || r.Run == nil || !slices.Contains(r.Takes.Suffixes, filepath.Ext(file)) {
			continue
		}
		if at := slices.Index(r.Run.Words, "{file}"); at > 0 && r.Run.Words[0] != "{python}" {
			return r.Run.Words[:at]
		}
	}
	return nil
}

// Target: what the words designate -- the command to start, and the path the run is filed under. `starts`: what starts it when it
// is a file ( see Starts )
func Target(words, starts []string, root, cwd string) (argv []string, path, file string) {
	first := words[0]
	abs := first
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, first)
	}
	if st, err := os.Stat(abs); err == nil && !st.IsDir() {
		rel, err := filepath.Rel(root, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			rel = filepath.Base(abs) // a file outside its project is filed under its name alone
		}
		if strings.HasSuffix(first, ".py") {
			return append([]string{"python", abs}, words[1:]...), rel, rel
		}
		return append(append(slices.Clone(starts), abs), words[1:]...), rel, rel
	}
	return words, filepath.Base(first), ""
}

// Short: a result as a line says it -- a number to about 4 digits, a whole one whole ( the record keeps every digit );
// anything else as it is
func Short(v any) string {
	f, ok := v.(float64)
	switch {
	case !ok:
		return fmt.Sprint(v)
	case f == math.Trunc(f) && math.Abs(f) < 1e15:
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strconv.FormatFloat(f, 'g', 4, 64)
}

func Took(seconds float64) string {
	switch {
	case seconds < 1:
		return fmt.Sprintf("%.0f ms", seconds*1000)
	case seconds < 120:
		return fmt.Sprintf("%.1f s", seconds)
	}
	return fmt.Sprintf("%.0f min", seconds/60)
}

// Carried: the note of a run made after this one, as this machine keeps it -- over there, on the same machine, with
// its directory brought back where this one's was
func (n RunNote) Carried(next RunNote) RunNote {
	if n.Host == nil || n.There == nil {
		return next
	}
	far := *n.There
	rel, err := filepath.Rel(far.Outputs, next.Leaf)
	if err != nil {
		return next
	}
	far.Leaf, far.LeafRel = next.Leaf, filepath.ToSlash(rel)
	outputs := strings.TrimSuffix(n.Leaf, filepath.FromSlash(n.There.LeafRel))
	out := next
	out.There, out.Host, out.Project, out.Batch = &far, n.Host, n.Project, n.Batch
	out.Launch, out.Kept = next.ID, n.Kept // ( a launch of its own: it wrote again what the one before did )
	out.Leaf = filepath.Join(outputs, filepath.FromSlash(far.LeafRel))
	return out
}
