package command

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/queue"
	"github.com/errand-run/errand/internal/reach"
)

// survey: what the places a command may go to have ( ADR 0057 ), each asked once, and only when something depends on it
type survey struct {
	t    *reach.Term
	doc  *project.Document
	seen map[string]factsOrNot
	// the runs take as many cards as there are, up to a number: it has to be known
	ranged   bool
	looks    bool                     // the command only says what there is: it writes nothing in the project
	via      string                   // how the command asks the environments to be put where they run: image, direct; "": as errand finds
	nodes    int                      // how many nodes of a partition the runs take; 0: as the declaration says
	system   string                   // the system the command asks the runs to be on: windows; "": as the environments say
	run      queue.Needs              // what the command asks of the machine for each run
	programs map[string]string        // the versions of the programs of the places, asked once
	update   bool                     // what was taken is taken again: the latest that suits ( `errand setup --update` )
	wheels   map[string][]layer.Wheel // what completes the Python of a module, resolved once a command ( wheels.go )
}

type factsOrNot struct {
	facts means.Facts
	err   error
}

func newSurvey(t *reach.Term, doc *project.Document) *survey {
	return &survey{t: t, doc: doc, seen: map[string]factsOrNot{}, programs: map[string]string{}, wheels: map[string][]layer.Wheel{}}
}

// place: where an environment is to run, as its conditions ask about it
func (s *survey) place(env project.Env) means.Place {
	offer := s.doc.Offers[env.Place]
	return means.Place{
		Vars: offer.Vars,
		Named: func(name string) bool {
			if env.Place != "" {
				return name == env.Place || slices.Contains(offer.Through, name)
			}
			return !env.Says() && s.isHere(name)
		},
		Facts:   func() (means.Facts, error) { return s.facts(env) },
		Tools:   toolbox{s, env},
		Root:    s.doc.Root,
		Images:  s.imaging(env, offer),
		Modules: func() []project.Module { return s.modulesOf(env.Place) },
		First:   offer.ModulesFirst,
		System:  s.system,
		Run:     s.run,
	}
}

// modulesOf: the modules of a cluster a place has: its own, and those said of what it is reached through ( what errand saw on a
// front may not be on its nodes ), with those seen on its partition ( whose nodes are alike )
func (s *survey) modulesOf(place string) []project.Module {
	offer := s.doc.Offers[place]
	out := slices.Clone(offer.Modules)
	for _, n := range offer.Through {
		through := s.doc.Offers[n]
		for _, m := range through.Modules {
			if (!m.Seen || through.Kind == "partition") && !slices.ContainsFunc(out, func(o project.Module) bool { return o.Name == m.Name }) {
				out = append(out, m)
			}
		}
	}
	return out
}

// isHere: whether a declared machine is the one the command is typed on
func (s *survey) isHere(name string) bool {
	layers := s.doc.Machines[name]
	return len(layers) > 0 && layers[0].Type() == "Ssh" && reach.HostOf(layers[0]).IsHere()
}

// facts: what the place of an environment has: what it says itself, or, for a node of a scheduler, what the scheduler says of it
// and what errand wrote of it; with what is said of it over that
func (s *survey) facts(env project.Env) (means.Facts, error) {
	key := env.Place
	if key == "" && env.Says() {
		key = fmt.Sprint(env.Stack[0])
	}
	got, ok := s.seen[key]
	if !ok {
		got.facts, got.err = s.ask(env)
		offer, scheduled := s.doc.Offers[env.Place], scheduledOn(env) != nil
		if got.err == nil && !scheduled {
			s.note(env.Place, got.facts)
		}
		if scheduled { // ( what errand wrote of a node is what is known of it, until a run arrives there )
			got.facts = got.facts.With(offer.Seen)
			got.facts.Installed = s.seenTools(env.Place)
		}
		got.facts.Installed = append(slices.Clone(offer.SaidTools), got.facts.Installed...) // ( the first of a kind is heard )
		got.facts = got.facts.With(offer.Has)
		got.facts.Qemu = got.facts.Qemu || offer.Qemu
		s.seen[key] = got
	}
	return got.facts, got.err
}

// seenTools: what errand wrote of a node's tools; of a node not seen yet, or of a partition, the compilers seen on another node of
// that partition -- its nodes are alike, that is what a partition is ( Hugo ), and a node's first run then builds with the compiler
// its next runs will take
func (s *survey) seenTools(place string) []project.Installed {
	offer := s.doc.Offers[place]
	if len(offer.SeenTools) > 0 {
		return offer.SeenTools
	}
	partition := place
	if offer.Kind != "partition" && len(offer.Through) > 0 {
		partition = offer.Through[0]
	}
	for _, name := range slices.Sorted(maps.Keys(s.doc.Offers)) {
		other := s.doc.Offers[name]
		if name == place || len(other.Through) == 0 || other.Through[0] != partition {
			continue
		}
		if compilers := compilersIn(other.SeenTools); len(compilers) > 0 {
			return compilers
		}
	}
	return nil
}

// compilersIn: the compilers among tools
func compilersIn(tools []project.Installed) []project.Installed {
	var out []project.Installed
	for _, t := range tools {
		if t.Kind == "Compiler" {
			out = append(out, t)
		}
	}
	return out
}

func (s *survey) ask(env project.Env) (means.Facts, error) {
	var f means.Facts
	l, err := reach.LinkTo(s.t, hostOf(env))
	if err != nil {
		return f, err
	}
	got, err := l.Ask(map[string]any{"op": "facts", "node": scheduledOn(env)})
	if err != nil {
		return f, err
	}
	return f, reach.DecodeInto(got["facts"], &f)
}

// hostOf: the machine an environment leads to; nil: this one
func hostOf(env project.Env) *reach.HostSpec {
	if !env.Says() {
		return nil
	}
	h := reach.HostOf(env.Stack[0])
	return &h
}

// scheduledOn: the node a scheduler is asked for, the first of several; "?" for one that is not said, nil without a scheduler
func scheduledOn(env project.Env) any {
	i := slices.IndexFunc(env.Stack, func(l project.Layer) bool { return l.Type() == "Slurm" })
	if i < 0 {
		return nil
	}
	if names := env.Stack[i].Strings("nodelist"); len(names) > 0 {
		return names[0]
	}
	if name := env.Stack[i].String("nodelist"); name != "" {
		return name
	}
	return "?"
}

// suits: whether a node has what a run takes of it, and what its environment cannot do without
func (s *survey) suits(o *runOptions) project.Suits {
	asked := o.needs.Normalized(1)
	return func(node string, env project.Env) error {
		if asked.GPUs > 0 || asked.CPUs > 0 {
			f, err := s.facts(env)
			if err != nil {
				return err
			}
			if asked.GPUs > f.Cards && (f.Cards > 0 || !f.CardUnseen) {
				return fmt.Errorf("the run takes %d gpus, it has %d", asked.GPUs, f.Cards)
			}
			if f.CPUs > 0 && asked.CPUs > float64(f.CPUs) {
				return fmt.Errorf("the run takes %g cpus, it has %d", asked.CPUs, f.CPUs)
			}
		}
		return means.Suits(env, s.place(env))
	}
}

// sizes: what a node of a scheduler has, told to the layer that asks for it: a run that does not say its processors takes the
// part of them that goes with its cards. `asked`: the environment before it was turned into those layers
func (s *survey) sizes(env, asked project.Env) {
	for _, stack := range [][]project.Layer{env.Stack, env.Prepare} {
		for _, l := range stack {
			if _, declared := s.doc.Offers[asked.Place]; !declared || l.Type() != "Slurm" {
				continue
			}
			if f, err := s.facts(asked); err == nil && f.CPUs > 0 {
				l["node"] = map[string]any{"cpus": float64(f.CPUs), "gpus": float64(f.Cards)}
			}
		}
	}
}

// spread: how many nodes of a partition a run takes ( `--nodes 2` ), told to its scheduler. `place`: where it goes
func (s *survey) spread(env project.Env, place string) error {
	if s.nodes == 0 {
		return nil
	}
	told := false
	for _, l := range env.Stack {
		if l.Type() == "Slurm" {
			l["nodes"], told = float64(s.nodes), true
		}
	}
	if !told {
		return fmt.Errorf("--nodes %d: %s is not reached through a scheduler", s.nodes, cmp.Or(place, "here"))
	}
	return nil
}

// look: what a machine a run goes to has, and the one it is reached through, asked of it when errand has not written it yet, or is
// asked to ( a "?" ): what it sees is written where the machine is declared. A node behind a scheduler is seen as a run arrives there.
func (s *survey) look(env project.Env) {
	for _, name := range append([]string{env.Place}, s.doc.Offers[env.Place].Through...) {
		offer, declared := s.doc.Offers[name]
		at := project.Env{Place: name, Stack: s.doc.Machines[name]}
		if !declared || scheduledOn(at) != nil || !offer.Asks && (offer.Seen.CPU != nil || offer.Seen.GPU != nil) {
			continue
		}
		_, _ = s.facts(at) // ( what cannot be asked is said where it is needed )
	}
}
