package means

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// A compiled language takes the machine's compiler that accepts its norm: one on its PATH, else the latest a module of the cluster
// provides; errand's own ( conda-forge's ) only where there is none ( ADR 0057, Hugo ). `Cpp( 23, compiler = "gcc >= 14" )` asks for
// a family, and a version of it. Not in an image: it holds its own.

// compiles: whether the place has a compiler for a compiled language, which is then taken
func (a *asks) compiles(t tool) (bool, error) {
	if t.Tool.Tool != "C" && t.Tool.Tool != "Cpp" || t.at.Facts == nil || t.at.terms != nil || t.at.inImage {
		return false, nil
	}
	f, err := t.at.Facts()
	if err != nil {
		return false, err
	}
	wants := compilerAsked(t.Tool)
	for _, c := range f.Installed {
		if c.Kind == "Compiler" && c.Path != "" && wants.suits(c.Name, c.Version, c.Cpp, c.C) {
			a.compiledBy(t, c.Name, filepath.Dir(c.Path), c.Version)
			return true, nil
		}
	}
	if module, c, ok := wants.module(t.at); ok {
		a.modules = added(a.modules, module)
		a.compiledBy(t, c.Name, "", c.Version)
		a.found[len(a.found)-1] += " ( module " + module + " )"
		return true, nil
	}
	return false, nil
}

// compilerWanted: what a compiled language asks of its compiler
type compilerWanted struct {
	language string // C, Cpp
	norm     int
	family   string // gcc, clang; "": any
	version  string // ">=14"; "": any
}

func compilerAsked(t project.Tool) compilerWanted {
	family, version, _ := strings.Cut(strings.TrimSpace(t.Compiler), " ")
	return compilerWanted{t.Tool, t.Norm, family, strings.ReplaceAll(version, " ", "")}
}

// suits: whether a compiler is one asked for, that accepts the norm
func (w compilerWanted) suits(program, version string, cpp, c int) bool {
	f, known := familyOf(program)
	accepts := cpp
	if w.language == "C" {
		accepts = c
	}
	return known && accepts > 0 && accepts >= w.norm && (w.family == "" || f.name == w.family) &&
		(w.version == "" || layer.VersionMatches(version, w.version))
}

// module: the latest module of the cluster that provides a compiler that suits
func (w compilerWanted) module(at Place) (string, project.Provided, bool) {
	if at.Modules == nil {
		return "", project.Provided{}, false
	}
	type found struct {
		module string
		p      project.Provided
	}
	var suits []found
	for _, m := range at.Modules() {
		for _, p := range m.Provides {
			if p.Tool == "Compiler" && w.suits(p.Name, p.Version, p.Cpp, p.C) {
				suits = append(suits, found{m.Name, p})
			}
		}
	}
	if len(suits) == 0 {
		return "", project.Provided{}, false
	}
	slices.SortStableFunc(suits, func(a, b found) int { return layer.CompareVersions(b.p.Version, a.p.Version) })
	return suits[0].module, suits[0].p, true
}

// compiledBy: a compiler of the place taken for a language, in `dir` ( "": as the PATH has it ): its variables in place of the programs
// errand would install
func (a *asks) compiledBy(t tool, program, dir, version string) {
	f, _ := familyOf(program)
	at := func(p string) string {
		if dir == "" {
			return p
		}
		return filepath.Join(dir, p)
	}
	a.placeCompiles = true
	delete(a.programs, "CC")
	a.vars["CC"] = at(f.c)
	if t.Tool.Tool == "Cpp" {
		delete(a.programs, "CXX")
		a.vars["CXX"], a.vars[layer.CxxKind] = at(f.cxx), f.name
	}
	a.found = append(a.found, f.cxx+" "+version)
}
