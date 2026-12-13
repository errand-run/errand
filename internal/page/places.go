// A position a run printed -- `file:line:col` of a chan record -- found again here ( ADR 0051 ): the file of the project
// on this machine, whether its lines are still those of the record's excerpt, and where they went when they are not.
// What a run prints is not trusted: only a file under the run's project is read or opened.

package page

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/runinfo"
)

// the states of a place: the line is where the record saw it; it is elsewhere now; it is not what it was; the file is
// not here
const (
	placeSame    = "same"
	placeMoved   = "moved"
	placeChanged = "changed"
	placeGone    = "gone"
)

const largestSource = 4 << 20

// sourceRow: a line of a record's excerpt, as the run saw it
type sourceRow struct {
	num  int
	text string
}

// Place: a position a record gives, and what it says of the lines around it
type Place struct {
	At   string // `path:line:col`
	Path string
	Line int
	Col  int
	rows []sourceRow
}

// Found: the place as it is here
type Found struct {
	State string `json:"state"`
	Line  int    `json:"line,omitempty"`
	File  string `json:"-"`
}

var placeAt = regexp.MustCompile(`^(.+?):(\d{1,9}):(\d{1,9})$`)

// readPlace: `{at, rows: [[num, text], …]}` as the page sends it
func readPlace(x any) (Place, bool) {
	m, _ := x.(map[string]any)
	g := placeAt.FindStringSubmatch(kit.Text(m["at"]))
	if g == nil {
		return Place{}, false
	}
	p := Place{At: g[0], Path: g[1]}
	p.Line, _ = strconv.Atoi(g[2])
	p.Col, _ = strconv.Atoi(g[3])
	for _, r := range anyList(m["rows"]) {
		if pair := anyList(r); len(pair) == 2 {
			p.rows = append(p.rows, sourceRow{int(kit.Num(pair[0], 0)), plainLine(kit.Text(pair[1]))})
		}
	}
	return p, true
}

// plainLine: a line as it is compared -- the console shows tabs as spaces, and ends of lines say nothing
func plainLine(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\t", "    "), " \r")
}

// findAgain: where the line `p.Line` of the record is in `lines`, the file as it is now
func findAgain(lines []string, p Place) (string, int) {
	n := len(lines)
	clamp := func(l int) int { return max(1, min(l, n)) }
	if len(p.rows) == 0 {
		if p.Line <= n {
			return placeSame, p.Line
		}
		return placeChanged, clamp(p.Line)
	}
	at := func(l int) (string, bool) {
		if l < 1 || l > n {
			return "", false
		}
		return lines[l-1], true
	}
	matches := func(shift int) bool {
		for _, r := range p.rows {
			if got, ok := at(r.num + shift); !ok || got != r.text {
				return false
			}
		}
		return true
	}
	if matches(0) {
		return placeSame, p.Line
	}
	for d := 1; d <= n; d++ { // the whole excerpt, as near as it can be
		for _, shift := range []int{d, -d} {
			if matches(shift) {
				return placeMoved, p.Line + shift
			}
		}
	}
	target := p.rows[0].text
	for _, r := range p.rows {
		if r.num == p.Line {
			target = r.text
		}
	}
	if got, ok := at(p.Line); ok && got == target { // only what is around changed
		return placeSame, p.Line
	}
	if len(strings.TrimSpace(target)) >= 4 { // ( a brace alone says nothing of where it went )
		var hits []int
		for i, l := range lines {
			if l == target {
				hits = append(hits, i+1)
			}
		}
		if len(hits) == 1 {
			return placeMoved, hits[0]
		}
		if len(hits) > 1 {
			sort.Slice(hits, func(i, j int) bool { return abs(hits[i]-p.Line) < abs(hits[j]-p.Line) })
			return placeChanged, hits[0]
		}
	}
	return placeChanged, clamp(p.Line)
}

func abs(n int) int { return max(n, -n) }

// ranIn: where a run was, as far as its record says
type ranIn struct {
	root    string // the project here
	project string // the project where it ran
	cwd     string // where its command started, from the root
	file    string // what ran, from the root
}

var inAPlace = regexp.MustCompile(`/places/[^/]+/\d+(/.*)?$`)

// under: `p` from `root`, when it is in it
func under(root, p string) (string, bool) {
	if root == "" {
		return "", false
	}
	root = strings.TrimRight(root, "/")
	if p == root {
		return "", true
	}
	return strings.CutPrefix(p, root+"/")
}

// fromRoot: a path of the machine it ran on, from the project's root there
func (r ranIn) fromRoot(p string) (string, bool) {
	if rel, ok := under(r.project, p); ok {
		return rel, true
	}
	if rel, ok := under(r.root, p); ok {
		return rel, true
	}
	if g := inAPlace.FindStringSubmatch(p); g != nil {
		return strings.TrimPrefix(g[1], "/"), true
	}
	return "", false
}

// candidates: the files here that `p` may name, from the likeliest
func (r ranIn) candidates(p string) []string {
	if path.IsAbs(p) {
		if rel, ok := r.fromRoot(p); ok {
			return []string{filepath.Join(r.root, rel)}
		}
		return nil
	}
	if r.cwd != "" {
		cwd := r.cwd
		if path.IsAbs(cwd) {
			rel, ok := r.fromRoot(cwd)
			if !ok {
				return nil
			}
			cwd = rel
		}
		return []string{filepath.Join(r.root, cwd, p)}
	}
	// ( a record from before it said where its command started: the directories of what ran, then the root )
	var out []string
	for d := path.Dir(r.file); d != "." && d != "/"; d = path.Dir(d) {
		out = append(out, filepath.Join(r.root, d, p))
	}
	return append(out, filepath.Join(r.root, p))
}

// sourceOf: the lines of a file, when it is a file of the project
func sourceOf(root, file string) (string, []string, bool) {
	top, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, false
	}
	real, err := filepath.EvalSymlinks(file)
	if err != nil {
		return "", nil, false
	}
	if _, ok := under(filepath.ToSlash(top), filepath.ToSlash(real)); !ok {
		return "", nil, false
	}
	st, err := os.Stat(real)
	if err != nil || !st.Mode().IsRegular() || st.Size() > largestSource {
		return "", nil, false
	}
	data, err := os.ReadFile(real)
	if err != nil {
		return "", nil, false
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for i := range lines {
		lines[i] = plainLine(lines[i])
	}
	return real, lines, true
}

// find: a place of a run, here
func (r ranIn) find(p Place) Found {
	best := Found{State: placeGone}
	if r.root == "" {
		return best
	}
	for _, c := range r.candidates(p.Path) {
		file, lines, ok := sourceOf(r.root, c)
		if !ok {
			continue
		}
		state, line := findAgain(lines, p)
		if best.State == placeGone {
			best = Found{State: state, Line: line, File: file}
		}
		if state == placeSame || state == placeMoved { // the one that holds what was seen
			return Found{State: state, Line: line, File: file}
		}
	}
	return best
}

// ranIn: where the run of a row was, and where its project is here
func (u *Ui) ranIn(row *UiRow) ranIn {
	var out ranIn
	leaf, m := RowLeaf(row), u.machineOf(row)
	if leaf != "" && m != nil {
		if a, err := u.Ask(m, map[string]any{"op": "tail", "path": leaf + "/" + runinfo.LaunchName, "offset": 0, "size": 1 << 18, "raw": true}); err == nil {
			data, _ := base64.StdEncoding.DecodeString(kit.Text(a["b64"]))
			var rec runinfo.Record
			if json.Unmarshal(data, &rec) == nil {
				out.project, out.cwd, out.file = rec.Project, rec.Cwd, rec.File
			}
		}
	}
	out.root = rootHere(row, m)
	return out
}

// rootHere: the project of a row on this machine, "" when this machine does not know it: a run that was launched from
// here says it in the note of its launch, one that came back says it by where it was put
func rootHere(row *UiRow, m *UiMachine) string {
	here := func(leaf string) string {
		if root, ok := projectOfRun(leaf); ok {
			return root
		}
		return ""
	}
	switch w := row.What.(type) {
	case *runinfo.PastRun:
		if w.Far != nil {
			return here(w.Leaf)
		}
		if w.Project != "" && !inAPlace.MatchString(w.Project) {
			return w.Project
		}
		return here(w.Leaf)
	case *reach.TableRow:
		var note runinfo.RunNote
		if data, err := os.ReadFile(filepath.Join(runinfo.NotesDir(), path.Base(w.ID)+".json")); err == nil && json.Unmarshal(data, &note) == nil && note.There != nil {
			return here(note.Leaf)
		}
		if m == nil || !m.Here() {
			return ""
		}
		if w.Project != "" && !inAPlace.MatchString(w.Project) {
			return w.Project
		}
		return here(w.Leaf)
	}
	return ""
}
