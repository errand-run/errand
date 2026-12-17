package command

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/runinfo"
	"github.com/errand-run/errand/lib"
)

// A node behind a scheduler is seen when a run arrives there ( ADR 0057 ). What it has is written in the user's file, which is
// where one reads it and corrects it; and a run that was sent for what the node has not is sent elsewhere, or made otherwise.

// run: the run started, followed to its end -> its exit code; started again where a node turned out not to suit it
func (r aRun) run() int {
	for {
		code := r.launched()
		seen, ok := r.arrival()
		if !ok {
			return code
		}
		isNew := r.where.learn(r.env.At, seen.Facts)
		if len(seen.Unlike) == 0 {
			return code
		}
		why := fmt.Sprintf("%s is not what the environment %s was made for: %s", r.env.At, r.envName, strings.Join(seen.Unlike, ", "))
		if !isNew { // ( it would be sent there again )
			return r.notStarted(why)
		}
		r.t.Say("errand: " + why)
		next, err := r.elsewhere()
		if err != nil {
			return r.notStarted(err.Error())
		}
		r = next
	}
}

// arrival: what the node a run went to said of itself as it arrived -> false for a run that went to none, or never got there
func (r aRun) arrival() (runinfo.Arrival, bool) {
	if r.env.On == "" || r.leaf == nil || *r.leaf == "" || r.where == nil {
		return runinfo.Arrival{}, false
	}
	return runinfo.ReadArrival(*r.leaf)
}

// elsewhere: the run to make in its place, its environment chosen again now that more is known of the node: on another one, or
// made without what this one has not
func (r aRun) elsewhere() (aRun, error) {
	delete(r.doc.Envs, r.envName)
	composed, err := r.doc.On([]string{r.env.On}, []string{r.env.Bare}, r.where.suits(&r.o))
	if err != nil {
		return r, err
	}
	if composed[0].Why != nil {
		return r, composed[0].Why
	}
	r.envName = composed[0].Name
	if err := r.checkouts.ready(r.envName); err != nil {
		return r, err
	}
	r.env = r.doc.Envs[r.envName]
	r.t.Sayf("  run again: %s", r.envName)
	return r, nil
}

// learn: what a node was seen to have, kept for the rest of the command and written in the user's file -> whether it was not known
func (s *survey) learn(place string, f means.Facts) bool {
	offer := s.doc.Offers[place]
	said := f.Declared()
	if offer.Has.GPU != nil || offer.Has.CPU != nil {
		if differs := f.Differs(offer.Has); differs != "" && !f.CardUnseen {
			s.t.Sayf("errand: %s has not what is declared of it: %s. What was seen: has = %s", place, differs, said)
		}
		return false
	}
	offer.Has = f.Has()
	s.doc.Offers[place] = offer
	delete(s.seen, place)
	if f.CPUUnseen || f.CardUnseen { // ( a run that took no card of a node that has some: written when one does )
		return true
	}
	file := filepath.Join(project.UserDir(s.t.Environ), project.ConfFile)
	if err := noteIn(file, place, said, s.t.Environ); err != nil {
		s.t.Sayf("errand: %s, seen for the first time, has %s\n  to be said where it is declared ( %v ): has = %s", place, f.Short(), err, said)
	} else {
		s.t.Sayf("errand: %s, seen for the first time, has %s: written in %s", place, f.Short(), file)
	}
	return true
}

// noteIn: what a place has, added to the call that declares it in a file ( `lib/errand/noted.py` )
func noteIn(file, place, has string, environ []string) error {
	if !kit.IsFile(file) {
		return errors.New("it is not in " + file)
	}
	cmd := exec.Command(project.Python(environ), "-m", "errand.noted", file, place, has)
	var err error
	if cmd.Env, err = lib.With(environ); err != nil {
		return err
	}
	out, err := cmd.CombinedOutput()
	var ended *exec.ExitError
	if errors.As(err, &ended) && ended.ExitCode() == 3 {
		return fmt.Errorf("%s does not declare it by its name", file)
	}
	if err != nil {
		return errors.New(kit.EndOf(strings.TrimSpace(string(out)), 200))
	}
	return nil
}
