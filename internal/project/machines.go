package project

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Machines ( ADR 0052, 0057 ): where work can run, said once for whoever uses the machine -- the layers that reach it, the
// first an `Ssh`, and what is said of it. What runs there is an environment's; `errand run --on lmo` puts the one on the
// other. A cluster is one machine with its nodes: a run goes on the first that suits it.

// Offer: what a declaration says of a machine, or of a node
type Offer struct {
	Machine string         `json:"machine"`
	Cuda    any            `json:"cuda"` // how far its driver goes, `false` with no card; nil: not said, it is asked
	GPUs    float64        `json:"gpus"` // what one node has; 0: not said
	CPUs    float64        `json:"cpus"`
	Vars    map[string]any `json:"vars"`
	Nodes   []string       `json:"nodes"` // those of a cluster, in the order they are tried
}

// Share: what a run takes of a node
type Share struct{ GPUs, CPUs float64 }

// suits: whether a node has what a run takes of it
func (o Offer) suits(t Share) bool { return t.GPUs <= o.GPUs && (o.CPUs == 0 || t.CPUs <= o.CPUs) }

// Composed: an environment of the project as it runs on a machine: what it is called in `Envs`, or why it cannot be put there
type Composed struct {
	Machine, Env string
	Name         string
	Why          error
}

// ComposedName: what `ENV` on `MACHINE` is called: `lmo-torch`, as the projects have always named them; `local`, this
// machine as it is, is the machine alone
func ComposedName(machine, env string) string {
	if env == "" || env == "local" {
		return machine
	}
	return machine + "-" + env
}

func cloneLayers(in []Layer) []Layer {
	out := make([]Layer, len(in))
	for i, l := range in {
		c := make(Layer, len(l))
		for k, v := range l {
			c[k] = v
		}
		out[i] = c
	}
	return out
}

// MachineNames: the machines declared, by name, and their nodes
func (d *Document) MachineNames() []string {
	out := make([]string, 0, len(d.Machines))
	for n := range d.Machines {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Says: whether an environment says where it runs: its first layer reaches a machine
func (e Env) Says() bool { return len(e.Stack) > 0 && e.Stack[0].Type() == "Ssh" }

// On: every environment of the project that does not say where it runs, put on each of the machines, under a name of its own in
// `d.Envs` from now on. An environment the project declared under that name wins: it is the one it wrote for that pair.
// `asked`: what the command says its runs take, over what each environment does.
func (d *Document) On(machines []string, asked Share) ([]Composed, error) {
	var out []Composed
	bare := d.notPlaced()
	names := make([]string, 0, len(bare))
	for name := range bare {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, m := range machines {
		if _, ok := d.Machines[m]; !ok {
			return nil, d.noMachine(m)
		}
		for _, name := range names {
			at, err := d.nodeFor(m, asked.over(bare[name].Needs))
			c := Composed{Machine: m, Env: name, Name: ComposedName(at, name), Why: err}
			if _, declared := d.Envs[c.Name]; err == nil && !declared {
				e := bare[name]
				e.Bare = name
				d.Envs[c.Name] = d.put(e, at)
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// notPlaced: the environments as declared that do not say where they run, with `local`
func (d *Document) notPlaced() map[string]Env {
	all := d.bare
	if len(all) == 0 { // ( a document made in memory )
		all = d.Envs
	}
	out := map[string]Env{"local": {}}
	for name, e := range all {
		if e.Says() {
			delete(out, name)
		} else {
			out[name] = e
		}
	}
	return out
}

func (d *Document) noMachine(m string) error {
	known := d.MachineNames()
	if len(known) == 0 {
		return fmt.Errorf("no machine %q: none is declared. `errand.machines[ %q ] = errand.Machine( ssh = … )` in %s, or in an `%s` above the project", m, m, filepath.Join(UserDir(d.environ), ConfFile), ConfFile)
	}
	return fmt.Errorf("no machine %q: declared are %s", m, strings.Join(known, ", "))
}

// over: what a run takes: as the command says, else as its environment does
func (t Share) over(needs map[string]any) Share {
	of := func(name string) float64 { n, _ := needs[name].(float64); return n }
	if t.GPUs == 0 {
		t.GPUs = of("gpus")
	}
	if t.GPUs == 0 && needs["gpu_ram"] != nil {
		t.GPUs = 1
	}
	if t.CPUs == 0 {
		t.CPUs = of("cpus")
	}
	return t
}

// nodeFor: where on a machine a run goes: the machine itself, or the first of its nodes that has what the run takes
func (d *Document) nodeFor(machine string, t Share) (string, error) {
	nodes := d.Offers[machine].Nodes
	if len(nodes) == 0 {
		return machine, nil
	}
	var has []string
	for _, n := range nodes {
		o := d.Offers[n]
		if o.suits(t) {
			return n, nil
		}
		has = append(has, fmt.Sprintf("%s ( %s )", n, o.has()))
	}
	return machine, fmt.Errorf("no node of %s has what the run takes, %s: declared are %s. What a node has is said on it: `errand.Node( …, gpus = 2 )`",
		machine, t.said(), strings.Join(has, ", "))
}

func (o Offer) has() string {
	out := fmt.Sprintf("%g gpus", o.GPUs)
	if o.CPUs > 0 {
		out += fmt.Sprintf(", %g cpus", o.CPUs)
	}
	return out
}

func (t Share) said() string {
	out := fmt.Sprintf("%g gpus", t.GPUs)
	if t.CPUs > 0 {
		out += fmt.Sprintf(" and %g cpus", t.CPUs)
	}
	return out
}

// put: an environment on a machine or a node: the layers that lead there, then the environment's own
func (d *Document) put(e Env, at string) Env {
	leads := cloneLayers(d.Machines[at])
	for _, l := range leads {
		if o := d.Offers[at]; l.Type() == "Slurm" && o.CPUs > 0 { // ( for a run that does not say what it takes of the node )
			l["node"] = map[string]any{"cpus": o.CPUs, "gpus": o.GPUs}
		}
	}
	on := func(stack []Layer) []Layer { return d.folded(append(cloneLayers(leads), stack...)) }
	c := e
	c.Place, c.Takes, c.Prepare = at, nil, nil
	c.Stack = on(e.Stack)
	if len(e.Prepare) > 0 {
		c.Prepare = on(e.Preparing()) // ( "the same layer as there": its stack is another now )
	}
	return c
}
