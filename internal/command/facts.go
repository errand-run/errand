package command

import (
	"fmt"
	"sync"

	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
)

// placeFor: where an environment is to run, as its conditions ask about it ( ADR 0057 ): what is declared of the machine, over
// what the machine says -- asked only when a condition needs it
func placeFor(t *reach.Term, doc *project.Document, env project.Env) means.Place {
	return means.Place{
		Vars: doc.Offers[env.Place].Vars,
		Named: func(name string) bool {
			if env.Place != "" {
				return name == env.Place || name == doc.Offers[env.Place].Machine
			}
			return !env.Says() && isThisMachine(doc, name)
		},
		Facts: sync.OnceValues(func() (means.Facts, error) {
			facts, err := factsOf(t, env)
			if err != nil {
				return facts, err
			}
			return corrected(facts, doc.Offers[env.Place]), nil
		}),
	}
}

// isThisMachine: whether a declared machine is the one the command is typed on
func isThisMachine(doc *project.Document, name string) bool {
	layers := doc.Machines[name]
	return len(layers) > 0 && layers[0].Type() == "Ssh" && reach.HostOf(layers[0]).IsHere()
}

// factsOf: what the machine an environment leads to has -- for a node of a scheduler, the one its jobs are handed in from
func factsOf(t *reach.Term, env project.Env) (means.Facts, error) {
	var f means.Facts
	var at *reach.HostSpec
	if env.Says() {
		h := reach.HostOf(env.Stack[0])
		at = &h
	}
	l, err := reach.LinkTo(t, at)
	if err != nil {
		return f, err
	}
	got, err := l.Ask(map[string]any{"op": "facts"})
	if err != nil {
		return f, err
	}
	return f, reach.DecodeInto(got["facts"], &f)
}

// corrected: the facts of a machine, with what is declared of it, or of its node
func corrected(f means.Facts, o project.Offer) means.Facts {
	switch o.Cuda.(type) {
	case nil:
	case bool:
		f.Cuda = ""
	default:
		f.Cuda = fmt.Sprint(o.Cuda)
	}
	return f
}
