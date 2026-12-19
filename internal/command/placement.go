package command

import (
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
)

// An environment named with no `--on` that this machine cannot have goes to the first of one's machines that can, and it is said
// ( Hugo, 19/12: « errand choisit la première machine qui peut, et le dit » ): a Linux image asked from a Mac, a Windows from a machine
// without QEMU. Only what this machine cannot have, for what it lacks ( `means.Unsuited` ); one that says where it runs stays there.

// placeElsewhere: among the environments chosen to run here, those named that this machine cannot have, put on the first machine
// that can, in place of themselves
func placeElsewhere(where *survey, o *runOptions, chosen map[string]map[string]any) {
	suits := where.suits(o)
	for i, name := range o.envs {
		_, declared := where.doc.Envs[name]
		if _, here := chosen[name]; !declared || !here {
			continue
		}
		if c, why := elsewhere(where.doc, name, suits); why != nil && c.Name != "" {
			delete(chosen, name)
			chosen[c.Name], o.envs[i] = where.doc.Envs[c.Name].Tags, c.Name
			where.t.Say("  " + name + " goes to " + c.Machine + ": here, " + why.Error())
		}
	}
}

// elsewhere: for an environment this machine cannot have, for what it lacks, the reason and where it goes ( none: no machine can );
// nil for one that can, or that says where it runs
func elsewhere(doc *project.Document, name string, suits project.Suits) (project.Composed, error) {
	e := doc.Envs[name]
	if e.Says() {
		return project.Composed{}, nil
	}
	why := suits("", e)
	if why == nil || !means.Unsuited(why) {
		return project.Composed{}, nil
	}
	c, _ := firstThatSuits(doc, name, suits)
	return c, why
}

// firstThatSuits: the environment `name` put on the first of one's machines, as declared, that has what it needs
func firstThatSuits(doc *project.Document, name string, suits project.Suits) (project.Composed, bool) {
	for _, m := range doc.MachineOrder {
		composed, err := doc.On([]string{m}, []string{name}, suits)
		if err != nil || len(composed) == 0 || composed[0].Why != nil {
			continue
		}
		if why := suits(composed[0].Machine, doc.Envs[composed[0].Name]); why == nil {
			return composed[0], true
		}
	}
	return project.Composed{}, false
}
