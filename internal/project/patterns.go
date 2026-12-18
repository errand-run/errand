package project

import (
	"path"
	"slices"
)

// Knows: whether a machine of that name is declared, or a name with a `*` stands for it: `--on node17` with `node*` declared.
// Such a machine is made now, a place of its own reached as the name that stands for it says, its node asked by its name.
func (d *Document) Knows(name string) bool {
	if _, ok := d.Machines[name]; ok {
		return true
	}
	for _, p := range d.MachineOrder {
		offer, declared := d.Offers[p]
		if matched, _ := path.Match(p, name); !declared || offer.Kind != "pattern" || !matched {
			continue
		}
		layers := cloneLayers(d.Machines[p])
		for _, l := range layers {
			if l.Type() == "Slurm" {
				l["nodelist"] = name
			}
		}
		offer.Machine, offer.Kind = name, ""
		d.Machines[name], d.Offers[name] = layers, offer
		return true
	}
	return false
}

// Like: the name with a `*` that stands for a machine not declared by its own name; "" for none
func (d *Document) Like(name string) string {
	if slices.Contains(d.MachineOrder, name) {
		return ""
	}
	for _, p := range d.MachineOrder {
		if matched, _ := path.Match(p, name); matched && d.Offers[p].Kind == "pattern" {
			return p
		}
	}
	return ""
}
