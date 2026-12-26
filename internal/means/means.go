// Package means finds how an environment gets what it needs where it is to run ( ADR 0057 ): a project says what it needs, a
// machine what it allows, and what is decided here is written as the layers errand runs, as if the project had declared them.
package means

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// Lower: an environment said by its modules, as layers, on the place whose layers it has already; one that is a list of
// layers keeps them. With both, the variables of the place: last, since of two layers that set one the outer is heard.
func Lower(name string, e project.Env, at Place) (project.Env, error) {
	at.assumed, at.env = map[string]bool{}, name
	if e.Bare != "" { // ( one name in the lock, wherever it runs )
		at.env = e.Bare
	}
	if e.Asks != nil && onWindows(e.Asks, at) { // ( what is said of the machine is not of the Windows it boots )
		lowered, err := inWindows(e, at)
		if err != nil {
			return e, fmt.Errorf("the environment %s: %w", name, err)
		}
		lowered.Place = ""
		return lowered, nil
	}
	e, prepare, err := asLayers(e, at)
	if err != nil {
		return e, fmt.Errorf("the environment %s: %w", name, err)
	}
	if len(at.Vars) > 0 {
		e.Stack = withVars(e.Stack, at.Vars)
		if len(e.Prepare) > 0 {
			e.Prepare = withVars(e.Preparing(), at.Vars)
		}
	}
	e.Stack = append(e.Stack, prepare...) // ( the last: it is done in all the others )
	if len(at.assumed) > 0 {
		e.Assumes = at.assumed
	}
	e.Place = "" // ( it is in the layers now )
	return e, nil
}

func withVars(stack []project.Layer, vars map[string]any) []project.Layer {
	return append(append([]project.Layer{}, stack...), project.Layer{"type": "Vars", "values": vars})
}

// asLayers: the layers of an environment, and what is done in them before a run
func asLayers(e project.Env, at Place) (project.Env, []project.Layer, error) {
	if e.Asks == nil {
		return e, nil, nil
	}
	a, over, err := meansOf(&e, at)
	if err != nil {
		return e, nil, err
	}
	made, modules := []project.Layer{}, a.modules
	if over != nil {
		python, err := over.venv(at.env, a, at)
		if err != nil {
			return e, nil, err
		}
		made, modules = []project.Layer{python}, append(slices.Clone(modules), over.module)
		a.found = append(a.found, fmt.Sprintf("module %s ( Python %s )", over.module, over.python.Version))
	} else if made, err = direct(at.env, a); err != nil {
		return e, nil, err
	}
	if len(modules) > 0 { // ( loaded first: what errand installs comes before them on the PATH )
		made = append([]project.Layer{moduleLoad(at.First, modules)}, made...)
	}
	e.Stack = append(append(append([]project.Layer{}, e.Stack...), made...), a.archives...)
	if len(a.vars) > 0 {
		e.Stack = withVars(e.Stack, a.vars)
	}
	e.Stack = withBuilds(e.Stack, a.built)
	e.Asks, e.Without, e.Found, e.UsesCard, e.CardShare = nil, a.without, a.found, a.card, a.share
	return e, a.prepare, nil
}

// meansOf: what an environment needs on the place, and the module of the cluster whose Python it takes: first, where how it goes there
// is not said ( pythonmodule.go ); else whether it goes in an image ( image.go )
func meansOf(e *project.Env, at Place) (asks, *overModule, error) {
	if cmp.Or(at.Images.Command, e.Asks.Via, at.Images.Machine) == "" && at.offersPython() {
		a, err := settled(e.Asks, at)
		if err != nil {
			return a, nil, err
		}
		if over, ok := a.pythonModule(at); ok {
			return a, &over, nil
		}
	}
	var err error
	if e.InImage, e.Image, err = inImage(e.Asks.Via, at); err != nil {
		return asks{}, nil, err
	}
	at.inImage = e.InImage
	a, err := settled(e.Asks, at)
	return a, nil, err
}

// moduleLoad: the layer that loads modules, after those the place loads first: in one `module load`, as a login shell started
// inside it would forget them
func moduleLoad(first, modules []string) project.Layer {
	var names []any // ( as a declaration reads )
	for _, m := range append(slices.Clone(first), modules...) {
		names = append(names, m)
	}
	return project.Layer{"type": "ModuleLoad", "names": names}
}

// asks: what an environment needs on one place, its conditions answered, the modules the place has no use for left out
type asks struct {
	python                 string
	pythonKey              string // what the lock calls what completes the Python asked; "": none is
	pip, packages, develop []string
	programs, vars         map[string]any
	card                   bool     // one of its modules makes use of a card, and there is one
	share                  string   // of that card, what its modules say a run takes
	without                []string // the modules it is made without, and why
	found                  []string // the programs of the place it takes as they are
	placeCompiles          bool     // a compiler of the place is taken: it is told where the packages errand installs are
	modules                []string // the modules of the cluster that give some of them
	archives, prepare      []project.Layer
	built                  []project.Layer // what the project builds, after the rest
}

func settled(said *project.Asks, at Place) (asks, error) {
	a := asks{programs: map[string]any{}, vars: map[string]any{}}
	for _, t := range said.Tools {
		lacks, err := at.lacks(t)
		if err != nil {
			return a, err
		}
		if lacks != "" && !t.Optional {
			return a, ErrUnsuited{t.Said + " needs " + lacks}
		}
		if lacks != "" {
			a.without = append(a.without, t.Said+": no "+lacks)
			continue
		}
		if t.Build != nil {
			if err := a.builds(t, at); err != nil {
				return a, err
			}
			continue
		}
		if err := a.take(t, at); err != nil {
			return a, err
		}
	}
	return a, a.setVars(said.Vars, at)
}

// ErrUnsuited: the place has not what a module needs
type ErrUnsuited struct{ Why string }

func (e ErrUnsuited) Error() string { return e.Why }

// Suits: whether a place has what an environment cannot do without -> why not, with what it has
func Suits(e project.Env, at Place) error {
	if e.Asks == nil {
		return nil
	}
	if onWindows(e.Asks, at) {
		guest, err := guestOf(at)
		if err == nil {
			_, err = windowsAsks(e.Asks, guest)
		}
		return err
	}
	if via := cmp.Or(at.Images.Command, e.Asks.Via); via != "" && via != "image" && via != "direct" { // an image one names: where it runs
		if _, _, err := namedImage(via, at); err != nil {
			return err
		}
	}
	for _, t := range e.Asks.Tools {
		if t.Optional {
			continue
		}
		if lacks, err := at.lacks(t); err != nil {
			return err
		} else if lacks != "" {
			return ErrUnsuited{t.Said + " needs " + lacks}
		}
	}
	return nil
}

// lacks: what a module needs that the place has not, with what it has; "" when it has all of it
func (p Place) lacks(t project.Tool) (string, error) {
	if t.Needs == "" {
		return "", nil
	}
	for _, term := range strings.Split(t.Needs, ",") {
		is, err := p.holds(term)
		if err != nil {
			return "", err
		}
		if is {
			continue
		}
		lacks := "`" + strings.TrimSpace(term) + "`"
		if p.Facts != nil {
			if f, err := p.Facts(); err == nil {
				lacks += " ( there: " + f.Short() + " )"
			}
		}
		return lacks, nil
	}
	return "", nil
}

// take: what a module asks for, with the rest
func (a *asks) take(t project.Tool, at Place) error {
	for _, l := range []struct {
		said any
		to   *[]string
	}{{t.Pip, &a.pip}, {t.Develop, &a.develop}} {
		items, err := listOf(l.said, at)
		if err != nil {
			return err
		}
		for _, item := range items {
			*l.to = added(*l.to, item)
		}
	}
	if asksPython(t) {
		a.pythonKey = pythonKey(t)
	}
	if v, there, err := valueOf(t.Python, at); err != nil {
		return err
	} else if there && v != nil {
		a.python = fmt.Sprint(v)
	}
	for variable, program := range t.Programs {
		a.programs[variable] = program
	}
	if t.GPU {
		card, err := at.term("gpu")
		if err != nil {
			return err
		}
		a.card = a.card || card
		if card {
			if err := a.takesShare(t, at); err != nil {
				return err
			}
		}
	}
	if err := a.install(t, at); err != nil {
		return err
	}
	a.prepares(t, at)
	vars, _ := varsOf(t.Vars, t).(map[string]any)
	return a.setVars(vars, at)
}

// takesShare: the share of a card a module says a run takes by default; the modules of one environment say one
func (a *asks) takesShare(t project.Tool, at Place) error {
	v, there, err := valueOf(t.Share, at)
	if err != nil || !there || v == nil {
		return err
	}
	share := fmt.Sprint(v)
	if a.share != "" && a.share != share {
		return fmt.Errorf("two shares of a card in one environment: %s and %s", a.share, share)
	}
	a.share = share
	return nil
}

func added(to []string, item string) []string {
	for _, x := range to {
		if x == item {
			return to
		}
	}
	return append(to, item)
}

func (a *asks) setVars(vars map[string]any, at Place) error {
	for k, raw := range vars {
		v, there, err := valueOf(raw, at)
		if err != nil {
			return err
		}
		if there {
			a.vars[k] = v
		}
	}
	return nil
}

// direct: the environment built there by errand -- by uv when PyPI has all of it, else by micromamba -- or the user's own
// interpreter, named by its path
func direct(name string, a asks) ([]project.Layer, error) {
	if strings.ContainsAny(a.python, `/\`) {
		if len(a.pip)+len(a.packages)+len(a.develop) > 0 {
			return nil, fmt.Errorf("Python( %q ) is an interpreter of yours, in which errand installs nothing: Python( \"3.13\" ) for one of errand's, with the packages", a.python)
		}
		return []project.Layer{{"type": "Venv", "python": a.python}}, nil
	}
	if a.python == "" && len(a.packages)+len(a.pip)+len(a.develop) == 0 {
		return nil, nil
	}
	l := project.Layer{"type": "Uv", "name": name}
	if len(a.packages) > 0 {
		packages := make([]string, len(a.packages))
		for i, p := range a.packages {
			packages[i] = strings.TrimPrefix(p, "conda:")
		}
		l["type"], l["packages"] = "Micromamba", anys(packages)
		if a.placeCompiles {
			l["compiled_against"] = true
		}
	}
	if len(a.programs) > 0 {
		l["programs"] = a.programs
	}
	if a.python != "" {
		l["python"] = a.python
	}
	if len(a.pip) > 0 {
		l["pip"] = anys(a.pip)
	}
	if len(a.develop) > 0 {
		dev := make([]string, len(a.develop))
		for i, p := range a.develop {
			dev[i] = path.Clean(p)
		}
		l["develop"] = anys(dev)
	}
	return []project.Layer{l}, nil
}

func anys(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

// Unsuited: whether an environment was refused for what the place has not
func Unsuited(err error) bool { return errors.As(err, &ErrUnsuited{}) }

// Describe: an environment as a person reads it, whether or not it is known where it runs
func Describe(e project.Env) string {
	if e.Asks == nil {
		return layer.Describe(e.Stack)
	}
	var parts []string
	for _, t := range e.Asks.Tools {
		parts = append(parts, t.Said)
	}
	if len(e.Asks.Vars) > 0 {
		parts = append(parts, "vars")
	}
	return strings.Join(parts, " > ")
}
