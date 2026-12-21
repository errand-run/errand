package command

import (
	"fmt"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/runinfo"
)

// A node behind a scheduler is seen when a run arrives there ( ADR 0057 ). What it has is written in the file that declares it
// ( seen.go ); and a run that was sent for what the node has not is sent elsewhere, or made otherwise.

// run: the run started, followed to its end -> its exit code; started again where a node turned out not to suit it
func (r aRun) run() int {
	for {
		code := r.launched()
		seen, ok := r.arrival()
		if !ok {
			return code
		}
		isNew := r.where.learn(r.env.At, seen.Node, seen.Facts)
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

// modulesToSee: how the node a run goes to sees its modules as it arrives: those of a partition none of whose nodes was seen to have
// any, on a cluster that has some ( said or seen on its front, or loaded first on the partition ); nil when there is nothing to see
func (s *survey) modulesToSee(place string) *runinfo.SeeModules {
	partition := s.partitionOf(place)
	if partition == "" || s.seenThrough(partition) {
		return nil
	}
	offer := s.doc.Offers[partition]
	if len(offer.ModulesFirst) == 0 && len(s.doc.Offers[offer.Through[0]].Modules) == 0 {
		return nil
	}
	return &runinfo.SeeModules{First: offer.ModulesFirst}
}

// partitionOf: the partition a place is, or is a node of; "" for none
func (s *survey) partitionOf(place string) string {
	offer := s.doc.Offers[place]
	if offer.Kind == "partition" && len(offer.Through) > 0 {
		return place
	}
	if len(offer.Through) > 0 && s.doc.Offers[offer.Through[0]].Kind == "partition" {
		return offer.Through[0]
	}
	return ""
}

// seenThrough: whether errand saw modules on a partition, or on one of its nodes
func (s *survey) seenThrough(partition string) bool {
	seen := func(m project.Module) bool { return m.Seen }
	for name, offer := range s.doc.Offers {
		if (name == partition || len(offer.Through) > 0 && offer.Through[0] == partition) && slices.ContainsFunc(offer.Modules, seen) {
			return true
		}
	}
	return false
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
