package project

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Machines ( ADR 0052 ): where work can run, said once for whoever uses the machine -- the layers that reach it, the first
// an `Ssh`. What runs there is an environment's; `errand run --on lmo` puts the one in front of the other.

// Composed: an environment of the project as it runs on a machine
type Composed struct{ Machine, Env string }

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

// MachineNames: the machines declared, by name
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

// On: every environment of the project that does not say where it runs, put on each of the machines -> what each is
// called in `d.Envs` from now on, and what it is made of. An environment the project declared under that name wins: it is
// the one it wrote for that pair.
func (d *Document) On(machines []string) (map[string]Composed, error) {
	out := map[string]Composed{}
	bare := map[string]Env{"local": {}}
	if len(d.bare) > 0 {
		for name, e := range d.bare {
			bare[name] = e
		}
	} else { // ( a document made in memory )
		for name, e := range d.Envs {
			bare[name] = e
		}
	}
	for _, m := range machines {
		layers, ok := d.Machines[m]
		if !ok {
			known := d.MachineNames()
			if len(known) == 0 {
				return nil, fmt.Errorf("no machine %q: none is declared. `errand.machines[ %q ] = [ errand.Ssh( host = … ) ]` in %s, or in an `%s` above the project", m, m, filepath.Join(UserDir(d.environ), ConfFile), ConfFile)
			}
			return nil, fmt.Errorf("no machine %q: declared are %s", m, strings.Join(known, ", "))
		}
		for name, e := range bare {
			if e.Says() {
				continue
			}
			full := ComposedName(m, name)
			out[full] = Composed{Machine: m, Env: name}
			if _, declared := d.Envs[full]; declared {
				continue
			}
			c := Env{Tags: e.Tags, Tools: e.Tools, Needs: e.Needs, Provided: e.Provided, From: e.From, Above: e.Above, Bound: e.Bound}
			c.Stack = d.folded(append(cloneLayers(layers), e.Stack...))
			if len(e.Prepare) > 0 {
				c.Prepare = d.folded(append(cloneLayers(layers), e.Preparing()...)) // ( "the same layer as there": its stack is another now )
			}
			d.Envs[full] = c
		}
	}
	return out, nil
}
