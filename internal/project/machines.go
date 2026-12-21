package project

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Machines ( ADR 0052, 0057 ): where work can run, said once for whoever uses the machine -- the layers that reach it, the
// first an `Ssh`, and what is said of it. What runs there is an environment's; `errand run --on lmo` puts the one on the
// other. A machine reached through a partition is a node of a cluster; a front where nothing runs sends a run to the first
// machine reached through it that suits; a name with a `*` stands for each node whose name it matches.

// Offer: what a declaration says of a machine, or of a partition
type Offer struct {
	Machine   string         `json:"machine"`
	Through   []string       `json:"through"`    // the partition and the machine it is reached through, nearest first
	Has       Has            `json:"has"`        // what is said of its hardware: it wins over what is seen
	Seen      Has            `json:"seen"`       // what errand wrote of it, between its marks
	Asks      bool           `json:"asks"`       // something said is a "?", for errand to write what it sees in its place
	SeenTools []Installed    `json:"seen_tools"` // what errand wrote of its tools, between its marks
	SaidTools []Installed    `json:"said_tools"` // what one wrote of them, outside the marks: it wins
	File      string         `json:"file"`       // where it is declared, where errand writes what it sees
	Vars      map[string]any `json:"vars"`
	Nodes     []string       `json:"nodes"`    // of a front where nothing runs: what is reached through it, in the order tried
	Kind      string         `json:"kind"`     // "partition": nodes alike a scheduler chooses among; "pattern": a name with a `*`
	Computes  *bool          `json:"computes"` // false: a front, where nothing runs
	Via       string         `json:"via"`      // how an environment is put there, said: "image", "direct"
	ImageTool *ImageTool     `json:"image_tool"`
	Modules   []Module       `json:"modules"` // the modules of a cluster there, said and seen
	// of a partition: the modules loaded before any other on its nodes, which make the others there ( Jean Zay's `arch/h100` )
	ModulesFirst []string `json:"modules_first"`
	Builds       *bool    `json:"builds"` // false: it makes no image for the others
	Qemu         bool     `json:"qemu"`   // it boots the Windows errand installs, said or seen ( `errand.Qemu()` )
}

// Module: a module of a cluster, and what it provides ( `errand.Module( "cuda/12.8.0", provides = [ errand.Cuda( "12.8" ) ] )` )
type Module struct {
	Name     string     `json:"name"`
	Seen     bool       `json:"seen"`     // written by errand, which loaded it and asked its programs
	Provides []Provided `json:"provides"` // nil: unsaid; empty: nothing errand knows
}

// Provided: what a module provides, in the words of an environment: `errand.Cuda( "12.8" )`; a compiler, `errand.Compiler( "g++",
// version = "14.2.0", cpp = 23, c = 17 )`; a Python and its packages, `errand.Python( "3.12.13", packages = { "torch": "2.13.0" } )`
type Provided struct {
	Tool     string            `json:"tool"`
	Version  string            `json:"version"`
	Name     string            `json:"name,omitempty"` // of a compiler, its program
	Cpp      int               `json:"cpp,omitempty"`
	C        int               `json:"c,omitempty"`
	Packages map[string]string `json:"packages,omitempty"` // of a Python: its packages and their versions, by their normal names
}

// Declared: as it is written in an `errand-conf.py`
func (p Provided) Declared() string {
	switch {
	case p.Tool == "Compiler":
		return Installed{Kind: p.Tool, Name: p.Name, Version: p.Version, Cpp: p.Cpp, C: p.C}.Declared()
	case len(p.Packages) > 0:
		return fmt.Sprintf("errand.%s( %q, packages = %s )", p.Tool, p.Version, declaredPackages(p.Packages))
	}
	return fmt.Sprintf("errand.%s( %q )", p.Tool, p.Version)
}

// declaredPackages: `{ "numpy": "2.4.4", "torch": "2.13.0" }`, in the order of their names
func declaredPackages(all map[string]string) string {
	names := slices.Sorted(maps.Keys(all))
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = fmt.Sprintf("%q: %q", n, all[n])
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

// Provided: what a module provides of a tool, as said or as errand saw it; false when nothing of it is known
func (m Module) Provided(tool string) (Provided, bool) {
	for _, p := range m.Provides {
		if p.Tool == tool {
			return p, true
		}
	}
	return Provided{}, false
}

// Giving: the version of a module of an environment it provides: as said; unsaid, as its name says it, `julia/1.11.6`, for a module
// whose names are `names` -- of a module one wrote, errand having said what those it saw provide
func (m Module) Giving(tool string, names []string) (string, bool) {
	if m.Provides != nil || m.Seen {
		for _, p := range m.Provides {
			if p.Tool == tool {
				return p.Version, true
			}
		}
		return "", false
	}
	name, version, _ := strings.Cut(m.Name, "/")
	return version, slices.Contains(names, strings.ToLower(name))
}

// Runs: whether work runs there, not a front
func (o Offer) Runs() bool { return o.Computes == nil || *o.Computes }

// ImageTool: how a machine runs images ( `errand.Singularity( … )` in its tools )
type ImageTool struct {
	Program string `json:"program"` // apptainer, singularity
	Path    string `json:"path"`    // where it is, said or seen
	Version string `json:"version"`
	Build   string `json:"build"`   // how it builds images there: fakeroot, sudo, none; "": as errand sees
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
		if !d.Knows(m) {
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
		return fmt.Errorf("no machine %q: none is declared. `errand.add_machine( %q, access = errand.Ssh() )` in %s, or in an `%s` above the project", m, m, filepath.Join(UserDir(d.environ), ConfFile), ConfFile)
	}
	return fmt.Errorf("no machine %q: declared are %s", m, strings.Join(known, ", "))
}

// nodeFor: where on a machine an environment goes: the machine itself, or for a front where nothing runs the first machine
// reached through it that suits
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
	on := func(stack []Layer) []Layer { return d.Folded(append(cloneLayers(leads), stack...)) }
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
