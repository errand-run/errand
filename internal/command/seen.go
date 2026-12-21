package command

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/lib"
)

// What errand sees of a machine is written in the file that declares it, between its marks ( ADR 0057, `lib/errand/marks.py` ):
// the first time, and when it sees otherwise. What one writes outside the marks wins over it; a "?" there is replaced by what is
// seen.

// learn: what the node a run arrived at was seen to have, kept for the rest of the command and written where it is declared ->
// whether nothing was known of it. `node`: the node the scheduler gave
func (s *survey) learn(place, node string, f means.Facts) bool {
	at := s.seenAs(place, node)
	offer := s.doc.Offers[at]
	if !slices.ContainsFunc(f.Installed, isModule) { // ( its modules were not looked at: they are as they were )
		f.Installed = append(f.Installed, modulesAmong(offer.SeenTools)...)
	}
	s.note(at, f)
	delete(s.seen, at)
	return offer.Has.GPU == nil && offer.Has.CPU == nil && offer.Seen.GPU == nil && offer.Seen.CPU == nil
}

func isModule(t project.Installed) bool { return t.Kind == "Module" }

// modulesAmong: the modules of a cluster among what is installed
func modulesAmong(tools []project.Installed) []project.Installed {
	var out []project.Installed
	for _, t := range tools {
		if isModule(t) {
			out = append(out, t)
		}
	}
	return out
}

// note: what a declared place was seen to have: said where it is not what one wrote of it, written between errand's marks where it is
// not what errand wrote
func (s *survey) note(at string, f means.Facts) {
	offer, declared := s.doc.Offers[at]
	if !declared {
		return
	}
	if offer.Has.GPU != nil || offer.Has.CPU != nil {
		if differs := f.Differs(offer.Has); differs != "" && !f.CardUnseen {
			s.t.Sayf("errand: %s has not what is said of it: %s. What was seen: %s", at, differs, f.Declared())
		}
	}
	written := offer
	written.Seen, written.SeenTools = f.Has(), f.Installed
	for _, m := range f.Installed {
		if m.Kind == "Module" && !slices.ContainsFunc(written.Modules, func(o project.Module) bool { return o.Name == m.Name }) {
			written.Modules = append(written.Modules, project.Module{Name: m.Name, Seen: true, Provides: m.Provides})
		}
	}
	s.doc.Offers[at] = written
	if f.CPUUnseen || f.CardUnseen || s.looks { // ( a run that took no card of a node that has some: written when one does )
		return
	}
	if offer.Asks || !reflect.DeepEqual(offer.Seen, written.Seen) || !reflect.DeepEqual(offer.SeenTools, written.SeenTools) && len(offer.SeenTools)+len(written.SeenTools) > 0 {
		s.write(at, offer.File, f)
	}
}

// seenAs: the name what a node has is written under: the node itself, for a partition whose nodes are declared by their names
// or by a name with a `*`; else the partition
func (s *survey) seenAs(place, node string) string {
	if node == "" || node == place || s.doc.Offers[place].Kind != "partition" {
		return place
	}
	if _, declared := s.doc.Offers[node]; declared || s.doc.Like(node) != "" {
		s.doc.Knows(node)
		return node
	}
	return place
}

// write: what a place has, in the file that declares it
func (s *survey) write(at, file string, f means.Facts) {
	if file == "" {
		file = filepath.Join(project.UserDir(s.t.Environ), project.ConfFile)
	}
	switch err := noteIn(file, at, s.doc.Like(at), f, s.t.Environ); {
	case errors.Is(err, errUnchanged):
	case err != nil:
		s.t.Sayf("errand: %s has %s\n  to be said where it is declared ( %v ): hardware = %s", at, f.Short(), err, f.Declared())
	default:
		s.t.Sayf("errand: %s has %s: written in %s", at, f.Short(), file)
	}
}

var errUnchanged = errors.New("as it was")

// noteIn: what a place has, between errand's marks in the call that declares it ( `lib/errand/noted.py` ); `like`, the name with a
// `*` it is made from, after which a call of its own is added
func noteIn(file, at, like string, f means.Facts, environ []string) error {
	if !kit.IsFile(file) {
		return errors.New("it is not in " + file)
	}
	cmd := exec.Command(project.Python(environ), "-m", "errand.noted", file, at, f.Declared(), f.DeclaredTools(), like, f.ToolsNote())
	var err error
	if cmd.Env, err = lib.With(environ); err != nil {
		return err
	}
	out, err := cmd.CombinedOutput()
	var ended *exec.ExitError
	switch {
	case errors.As(err, &ended) && ended.ExitCode() == 3:
		return fmt.Errorf("%s does not declare it by its name", file)
	case errors.As(err, &ended) && ended.ExitCode() == 4:
		return errUnchanged
	case err != nil:
		return errors.New(kit.EndOf(strings.TrimSpace(string(out)), 200))
	}
	return nil
}
