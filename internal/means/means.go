// Package means finds how an environment gets what it needs where it is to run ( ADR 0057 ): a project says what it needs, a
// machine what it allows, and what is decided here is written as the layers errand runs, as if the project had declared them.
package means

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// Lower: an environment said by what it needs, as layers, on the place whose layers it has already; one that is a list of
// layers keeps them. With both, the variables of the place: last, since of two layers that set one the outer is heard.
func Lower(name string, e project.Env, at Place) (project.Env, error) {
	e, err := asLayers(name, e, at)
	if err != nil {
		return e, fmt.Errorf("the environment %s: %w", name, err)
	}
	if len(at.Vars) > 0 {
		e.Stack = withVars(e.Stack, at.Vars)
		if len(e.Prepare) > 0 {
			e.Prepare = withVars(e.Preparing(), at.Vars)
		}
	}
	e.Place = "" // ( it is in the layers now )
	return e, nil
}

func withVars(stack []project.Layer, vars map[string]any) []project.Layer {
	return append(append([]project.Layer{}, stack...), project.Layer{"type": "Vars", "values": vars})
}

func asLayers(name string, e project.Env, at Place) (project.Env, error) {
	if len(e.Asks) == 0 {
		return e, nil
	}
	a, err := settled(e.Asks, at)
	if err != nil {
		return e, err
	}
	if e.Bare != "" { // ( one name in the lock, wherever it runs )
		name = e.Bare
	}
	direct, err := direct(name, a)
	if err != nil {
		return e, err
	}
	e.Stack = append(append([]project.Layer{}, e.Stack...), direct...)
	if len(a.vars) > 0 {
		e.Stack = withVars(e.Stack, a.vars)
	}
	e.Asks = nil
	return e, nil
}

// asks: what an environment needs on one place, its conditions answered
type asks struct {
	python                            string
	pip, packages, compilers, develop []string
	vars                              map[string]any
}

func settled(said map[string]any, at Place) (asks, error) {
	a := asks{vars: map[string]any{}}
	for field, to := range map[string]*[]string{"pip": &a.pip, "packages": &a.packages, "develop": &a.develop} {
		items, err := listOf(said[field], at)
		if err != nil {
			return a, err
		}
		*to = items
	}
	var err error
	if a.compilers, err = languages(said["compilers"], at); err != nil {
		return a, err
	}
	if v, there, err := valueOf(said["python"], at); err != nil {
		return a, err
	} else if there && v != nil {
		a.python = fmt.Sprint(v)
	}
	vars, _ := said["vars"].(map[string]any)
	for k, raw := range vars {
		v, there, err := valueOf(raw, at)
		if err != nil {
			return a, err
		}
		if there {
			a.vars[k] = v
		}
	}
	return a, nil
}

// direct: the environment built there by errand -- by uv when PyPI has all of it, else by micromamba -- or the user's own
// interpreter, named by its path
func direct(name string, a asks) ([]project.Layer, error) {
	if strings.ContainsAny(a.python, `/\`) {
		if n := len(a.pip) + len(a.packages) + len(a.compilers) + len(a.develop); n > 0 {
			return nil, fmt.Errorf("python = %q is an interpreter of yours, in which errand installs nothing: `python = \"3.13\"` for one of errand's, with the packages", a.python)
		}
		return []project.Layer{{"type": "Venv", "python": a.python}}, nil
	}
	conda := a.conda()
	if a.python == "" && len(conda)+len(a.pip)+len(a.develop) == 0 {
		return nil, nil
	}
	l := project.Layer{"type": "Uv", "name": name}
	if len(conda) > 0 {
		l["type"], l["packages"] = "Micromamba", anys(conda)
	}
	if len(a.compilers) > 0 {
		l["compilers"] = anys(a.compilers)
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

// compilerPackages: who brings the compiler of a language, in conda-forge: the same version on every machine
var compilerPackages = map[string]string{"c": "c-compiler", "c++": "cxx-compiler", "fortran": "fortran-compiler", "cuda": "cuda-nvcc"}

// languages: those whose compiler is asked there, without their norm, which the one errand installs has. CUDA's only where there is
// a card: elsewhere there is nothing for it to compile
func languages(said any, at Place) ([]string, error) {
	items, err := listOf(said, at)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, item := range items {
		language := strings.TrimRight(item, "0123456789")
		if slices.Contains(out, language) {
			continue
		}
		if language == "cuda" {
			if card, err := at.term("cuda"); err != nil {
				return nil, err
			} else if !card {
				continue
			}
		}
		out = append(out, language)
	}
	return out, nil
}

// conda: the packages that are not PyPI's, the compilers among them
func (a asks) conda() []string {
	var out []string
	had := map[string]bool{}
	add := func(p string) {
		if !had[p] {
			had[p] = true
			out = append(out, p)
		}
	}
	for _, c := range a.compilers {
		add(compilerPackages[c])
	}
	for _, p := range a.packages {
		add(strings.TrimPrefix(p, "conda:"))
	}
	return out
}

func anys(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

// Describe: an environment as a person reads it, whether or not it is known where it runs
func Describe(e project.Env) string {
	if len(e.Asks) == 0 {
		return layer.Describe(e.Stack)
	}
	var parts []string
	if p, ok := e.Asks["python"].(string); ok {
		parts = append(parts, "python "+p)
	}
	for _, field := range []string{"compilers", "packages", "pip", "develop"} {
		if names := namesIn(e.Asks[field]); len(names) > 0 {
			parts = append(parts, field+" "+strings.Join(names, " "))
		}
	}
	if vars, _ := e.Asks["vars"].(map[string]any); len(vars) > 0 {
		parts = append(parts, "vars")
	}
	return strings.Join(parts, " > ")
}

// namesIn: what a list can hold, one place or another
func namesIn(v any) []string {
	if cases, otherwise, _, is := whenOf(v); is {
		var out []string
		for _, c := range cases {
			if pair, _ := c.([]any); len(pair) == 2 {
				out = append(out, namesIn(pair[1])...)
			}
		}
		return append(out, namesIn(otherwise)...)
	}
	switch v := v.(type) {
	case []any:
		var out []string
		for _, x := range v {
			out = append(out, namesIn(x)...)
		}
		return out
	case string:
		return []string{v}
	}
	return nil
}
