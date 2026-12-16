package project

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Machines ( ADR 0052 ): where work can run, said once for whoever uses the machine -- the layers that reach it, the first
// an `Ssh`. What runs there is an environment's; `errand run --on lmo` puts the one in front of the other.

// MachinesFile: the file that declares machines, in the user's directory and in every directory above a project's root
const MachinesFile = "errand-machines.py"

// UserConfigDir: the user's own declarations: `$ERRAND_CONFIG_DIR`, else `$XDG_CONFIG_HOME/errand`, else `~/.config/errand`
func UserConfigDir(environ []string) string {
	if d := lookup(environ, "ERRAND_CONFIG_DIR"); d != "" {
		return expandPath(d)
	}
	if x := lookup(environ, "XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "errand")
	}
	home := lookup(environ, "HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".config", "errand")
}

// MachineFiles: the files that declare machines for the project at `root`, in the order they are read: the user's, then
// those of the directories above the root, the farthest first -- the nearest says last, and wins. The root's own is a
// project file: it is not here.
func MachineFiles(root string, environ []string) []string {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	dirs := []string{UserConfigDir(environ)}
	var above []string
	for d := filepath.Dir(root); ; d = filepath.Dir(d) {
		above = append(above, d)
		if d == filepath.Dir(d) {
			break
		}
	}
	for i := len(above) - 1; i >= 0; i-- {
		dirs = append(dirs, above[i])
	}
	var out []string
	seen := map[string]bool{}
	for _, d := range dirs {
		p := filepath.Join(d, MachinesFile)
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && !seen[p] && filepath.Dir(p) != root {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// HasFiles: whether a directory holds a project's files. `errand-machines.py` alone does not make a project: it is the
// machines of everything below it ( ADR 0052 ), and a directory is a project's root where its own files are
func HasFiles(dir string) bool {
	found, _ := filepath.Glob(filepath.Join(dir, "errand-*.py"))
	for _, f := range found {
		if filepath.Base(f) != MachinesFile {
			return true
		}
	}
	return false
}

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
				return nil, fmt.Errorf("no machine %q: none is declared. `errand.machines[ %q ] = [ errand.Ssh( host = … ) ]` in %s, or in an `%s` above the project", m, m, filepath.Join(UserConfigDir(d.environ), MachinesFile), MachinesFile)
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
			c := Env{Tags: e.Tags, Tools: e.Tools, Needs: e.Needs, Provided: e.Provided, From: e.From}
			c.Stack = d.folded(append(cloneLayers(layers), e.Stack...))
			if len(e.Prepare) > 0 {
				c.Prepare = d.folded(append(cloneLayers(layers), e.Prepare...))
			}
			d.Envs[full] = c
		}
	}
	return out, nil
}
