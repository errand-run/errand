package means

import (
	"fmt"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/project"
)

// Has: the facts of a node, as a declaration says them
func (f Facts) Has() project.Has {
	out := project.Has{CPU: &project.HasCPU{Count: f.CPUs, Flags: f.Flags}}
	if f.Cards > 0 {
		out.GPU = &project.HasGPU{Count: f.Cards, Arch: f.Card.Arch, RAM: fmt.Sprintf("%dG", f.Card.RAM), Cuda: f.Card.Cuda}
	}
	return out
}

// Declared: the same, as it is written in an `errand-conf.py`
func (f Facts) Declared() string {
	var parts []string
	if f.Cards > 0 {
		card := fmt.Sprintf("errand.Gpu( %d, arch = %q, ram = \"%dG\"", f.Cards, f.Card.Arch, f.Card.RAM)
		if f.Card.Cuda != "" {
			card += fmt.Sprintf(", cuda = %q", f.Card.Cuda)
		}
		parts = append(parts, card+" )")
	}
	cpu := fmt.Sprintf("errand.Cpu( %d", f.CPUs)
	for _, flag := range f.Flags {
		cpu += fmt.Sprintf(", %q", flag)
	}
	return "[ " + strings.Join(append(parts, cpu+" )"), ", ") + " ]"
}

// DeclaredTools: what is installed there that errand uses, as it is written in an `errand-conf.py`: the program that runs images,
// the modules of a cluster
func (f Facts) DeclaredTools() string {
	var parts []string
	switch f.Images {
	case "apptainer":
		parts = append(parts, "errand.Apptainer()")
	case "singularity":
		parts = append(parts, "errand.Singularity()")
	}
	if f.Qemu {
		parts = append(parts, "errand.Qemu()")
	}
	for _, m := range f.Modules {
		parts = append(parts, fmt.Sprintf("errand.Module( %q )", m))
	}
	if len(parts) == 0 {
		return "[ ]"
	}
	return "[ " + strings.Join(parts, ", ") + " ]"
}

// Differs: what is declared of a place and is not what was seen there; "" when all that is said is so
func (f Facts) Differs(has project.Has) string {
	var out []string
	differs := func(what string, said, seen any) {
		if fmt.Sprint(said) != fmt.Sprint(seen) {
			out = append(out, fmt.Sprintf("%s %v, not %v", what, seen, said))
		}
	}
	if g := has.GPU; g != nil {
		if g.Count > 0 {
			differs("cards:", g.Count, f.Cards)
		}
		if f.Cards > 0 {
			declared := Facts{}.With(has).Card
			if g.Arch != "" {
				differs("arch", g.Arch, f.Card.Arch)
			}
			if g.RAM != "" {
				differs("ram", fmt.Sprintf("%dG", declared.RAM), fmt.Sprintf("%dG", f.Card.RAM))
			}
			if g.Cuda != "" {
				differs("cuda", g.Cuda, f.Card.Cuda)
			}
		}
	}
	if c := has.CPU; c != nil {
		if c.Count > 0 && f.CPUs > 0 {
			differs("cpus:", c.Count, f.CPUs)
		}
		there := allOf(f.Flags)
		for _, flag := range c.Flags {
			if !there[flag] {
				out = append(out, "no "+flag)
			}
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}
