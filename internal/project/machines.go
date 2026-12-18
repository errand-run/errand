package project

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Machines ( ADR 0052, 0057 ): where work can run, said once for whoever uses the machine -- the layers that reach it, the
// first an `Ssh`, and what is said of it. What runs there is an environment's; `errand run --on lmo` puts the one on the
// other. A cluster is one machine with its nodes: a run goes on the first that suits it.

// Offer: what a declaration says of a machine, or of a node
type Offer struct {
	Machine   string         `json:"machine"`
	Has       Has            `json:"has"`
	Vars      map[string]any `json:"vars"`
	Nodes     []string       `json:"nodes"`      // those of a cluster, in the order they are tried
	Via       string         `json:"via"`        // how an environment is put there, said: "image", "direct"
	ImageTool *ImageTool     `json:"image_tool"` // how it runs images, where that cannot be seen
	Builds    *bool          `json:"builds"`     // false: it makes no image for the others
}

// ImageTool: how a machine runs images ( `errand.ImageTool` )
type ImageTool struct {
	Program string `json:"program"` // apptainer, singularity
	Module  string `json:"module"`  // what `module load` makes it there
	Install string `json:"install"` // run once an image is there, `{image}` its path
	RunFrom string `json:"run_from"`
}

// Suits: why an environment cannot be put on a node, nil when it can
type Suits func(node string, e Env) error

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

// On: the environments of the project that do not say where they run -- those `named`, all of them for none --, put on each of the
// machines, under a name of their own in `d.Envs` from now on. An environment the project declared under that name wins: it is the
// one it wrote for that pair. On a cluster, the first node that `suits`.
func (d *Document) On(machines, named []string, suits Suits) ([]Composed, error) {
	var out []Composed
	bare := d.notPlaced()
	names := make([]string, 0, len(bare))
	for name := range bare {
		if len(named) == 0 || slices.Contains(named, name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, m := range machines {
		if _, ok := d.Machines[m]; !ok {
			return nil, d.noMachine(m)
		}
		for _, name := range names {
			at, err := d.nodeFor(m, bare[name], suits)
			c := Composed{Machine: m, Env: name, Name: ComposedName(at, name), Why: err}
			if _, declared := d.Envs[c.Name]; err == nil && !declared {
				e := bare[name]
				e.Bare, e.On = name, m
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
		return fmt.Errorf("no machine %q: none is declared. `errand.add_machine( %q, ssh = … )` in %s, or in an `%s` above the project", m, m, filepath.Join(UserDir(d.environ), ConfFile), ConfFile)
	}
	return fmt.Errorf("no machine %q: declared are %s", m, strings.Join(known, ", "))
}

// nodeFor: where on a machine an environment goes: the machine itself, or the first of its nodes that suits
func (d *Document) nodeFor(machine string, e Env, suits Suits) (string, error) {
	nodes := d.Offers[machine].Nodes
	if len(nodes) == 0 {
		return machine, nil
	}
	var why []string
	for _, n := range nodes {
		err := suits(n, d.put(e, n))
		if err == nil {
			return n, nil
		}
		why = append(why, "  "+n+": "+err.Error())
	}
	return machine, fmt.Errorf("no node of %s suits it:\n%s", machine, strings.Join(why, "\n"))
}

// put: an environment on a machine or a node: the layers that lead there, then the environment's own
func (d *Document) put(e Env, at string) Env {
	leads := cloneLayers(d.Machines[at])
	on := func(stack []Layer) []Layer { return d.folded(append(cloneLayers(leads), stack...)) }
	c := e
	c.Place, c.At, c.Takes, c.Prepare = at, at, nil, nil
	c.Stack = on(e.Stack)
	if len(e.Prepare) > 0 {
		c.Prepare = on(e.Preparing()) // ( "the same layer as there": its stack is another now )
	}
	return c
}

// Bare: the environments as the project declares them, before any is put on a machine
func (d *Document) Bare() []Env {
	var out []Env
	for _, e := range d.notPlaced() {
		out = append(out, e)
	}
	return out
}
