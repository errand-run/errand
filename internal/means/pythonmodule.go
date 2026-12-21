package means

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// An environment's Python from a module of the cluster ( ADR 0057, step 6 ). The project asks `errand.Python( "3.12", pip = [ "torch" ] )`
// as everywhere; the machine says what its modules provide, `errand.Module( "pytorch-gpu/py3/2.13.0", provides = [ errand.Python(
// "3.12.13", packages = { "torch": "2.13.0" } ) ] )`; errand chooses the module as it chooses one of CUDA. It comes first, where how the
// environment goes there is not said, when it provides the framework packages asked at the versions asked, and a Python of the version
// asked: the one kept, else the newest of those that do. What it lacks goes in a venv over its Python ( layer/modulevenv.go ).

// overModule: the module an environment takes its Python from, and what it was said to provide
type overModule struct {
	module string
	python project.Provided
}

// pythonModule: the module the environment takes its Python from -> false where errand makes its own
func (a asks) pythonModule(at Place) (overModule, bool) {
	asked := a.frameworksAsked()
	if !a.mayTakeAModule() || len(asked) == 0 || !at.offersPython() {
		return overModule{}, false
	}
	var suits []overModule
	for _, m := range at.Modules() {
		if p, ok := m.Provided("Python"); ok && a.suitedBy(p, asked) {
			suits = append(suits, overModule{m.Name, p})
		}
	}
	if len(suits) == 0 {
		return overModule{}, false
	}
	if kept, ok := a.keptModule(at, suits); ok {
		return kept, true
	}
	slices.SortStableFunc(suits, func(x, y overModule) int { return newer(y.python, x.python, asked) })
	return suits[0], true
}

// mayTakeAModule: whether what the environment asks can be had over the Python of a module: a Python of a version, and nothing of conda
func (a asks) mayTakeAModule() bool {
	return a.pythonKey != "" && !strings.ContainsAny(a.python, `/\`) && len(a.packages) == 0
}

// offersPython: whether a module of the place is known to provide a Python
func (p Place) offersPython() bool {
	if p.Modules == nil || p.terms != nil {
		return false
	}
	return slices.ContainsFunc(p.Modules(), func(m project.Module) bool { _, ok := m.Provided("Python"); return ok })
}

// frameworkAsked: a framework package asked, and what is asked of its version ( "": any )
type frameworkAsked struct{ name, version string }

// frameworksAsked: the framework packages among those asked, in the order asked
func (a asks) frameworksAsked() []frameworkAsked {
	var out []frameworkAsked
	for _, r := range a.pip {
		if name, version := Requirement(r); slices.Contains(Frameworks, name) {
			out = append(out, frameworkAsked{name, version})
		}
	}
	return out
}

// suitedBy: whether the Python of a module is the version asked, and has the framework packages asked at the versions asked
func (a asks) suitedBy(p project.Provided, asked []frameworkAsked) bool {
	if a.python != "" && !layer.VersionMatches(p.Version, a.python) {
		return false
	}
	for _, f := range asked {
		v, has := p.Packages[f.name]
		if !has || f.version != "" && !layer.VersionMatches(withoutLocal(v), f.version) {
			return false
		}
	}
	return true
}

// newer: which Python of a module is the newer, by the framework packages asked, then by itself
func newer(x, y project.Provided, asked []frameworkAsked) int {
	for _, f := range asked {
		if c := layer.CompareVersions(withoutLocal(x.Packages[f.name]), withoutLocal(y.Packages[f.name])); c != 0 {
			return c
		}
	}
	return layer.CompareVersions(x.Version, y.Version)
}

// keptModule: of the modules that suit, the one taken before, which is taken again until `errand setup --update`
func (a asks) keptModule(at Place, suits []overModule) (overModule, bool) {
	if at.Tools == nil {
		return overModule{}, false
	}
	locked, ok := at.Tools.Locked(a.pythonKey)
	if !ok {
		return overModule{}, false
	}
	for _, o := range suits {
		if _, kept := locked.Over[o.module]; kept {
			return o, true
		}
	}
	return overModule{}, false
}

// asksPython: whether a module of the environment asks for a Python
func asksPython(t project.Tool) bool { return t.Tool == "Python" || t.Python != nil }

// pythonKey: what the lock calls what completes the Python of a module, for a Python asked: as it is written, and what it asks of pip
func pythonKey(t project.Tool) string {
	asked, _ := json.Marshal([]any{t.Python, t.Pip, t.Develop})
	sum := sha256.Sum256(asked)
	return "module for " + cmp.Or(t.Said, "Python( )") + " " + hex.EncodeToString(sum[:])[:8]
}

// venv: the layer of the venv over the module's Python: what pip is asked, the wheels it installs them from, what one works on
func (o overModule) venv(name string, a asks, at Place) (project.Layer, error) {
	pip, err := pipOver(a, at.Root)
	if err != nil {
		return nil, err
	}
	l := project.Layer{"type": "ModuleVenv", "name": name, "module": o.module, "python": o.python.Version}
	if len(pip) > 0 {
		l["pip"] = anys(pip)
		wheels, err := o.wheels(pip, a, at)
		if err != nil {
			return nil, fmt.Errorf("over the module %s: %w", o.module, err)
		}
		l["wheels"] = wheelsAsData(wheels)
	}
	if len(a.develop) > 0 {
		dev := make([]string, len(a.develop))
		for i, p := range a.develop {
			dev[i] = path.Clean(p)
		}
		l["develop"] = anys(dev)
	}
	return l, nil
}

// pipOver: what pip is asked over the module: the packages asked, and what the packages one works on need, without themselves
func pipOver(a asks, root string) ([]string, error) {
	if len(a.develop) == 0 {
		return a.pip, nil
	}
	d, err := layer.DeclarationOf(project.Layer{"type": "Micromamba", "pip": anys(a.pip), "develop": anys(a.develop)}, root)
	return d.Pip, err
}

// wheels: the files of PyPI the module lacks, for its system and its Python: those kept for what is asked, else resolved where the
// command is typed, and kept
func (o overModule) wheels(pip []string, a asks, at Place) ([]layer.Wheel, error) {
	if at.Tools == nil {
		return nil, nil
	}
	asked := layer.WheelsAsked{Python: o.python.Version, Platform: platformOf(at), Pip: pip, Provided: o.python.Packages}
	key := a.pythonKey
	locked, _ := at.Tools.Locked(key)
	if kept, ok := locked.Over[o.module]; ok && kept.Asked == asked.Key() {
		return kept.Wheels, nil
	}
	wheels, err := at.Tools.Wheels(asked)
	if err != nil {
		return nil, err
	}
	wheels = slices.DeleteFunc(wheels, func(w layer.Wheel) bool { return withoutLocal(o.python.Packages[w.Name]) == withoutLocal(w.Version) })
	locked.Over = maps.Clone(locked.Over) // ( another place may have taken another module )
	if locked.Over == nil {
		locked.Over = map[string]layer.OverModule{}
	}
	locked.Over[o.module] = layer.OverModule{Asked: asked.Key(), Wheels: wheels}
	at.Tools.Keep(key, locked)
	return wheels, nil
}

// platformOf: the system of a place, as uv names those of the wheels it takes: manylinux 2.28, which most clusters' glibc runs
func platformOf(at Place) string {
	arch := "x86_64"
	if at.Facts != nil {
		if f, err := at.Facts(); err == nil && f.Arch == "arm64" {
			arch = "aarch64"
		}
	}
	return arch + "-manylinux_2_28"
}

func wheelsAsData(wheels []layer.Wheel) []any {
	out := make([]any, len(wheels))
	for i, w := range wheels {
		out[i] = map[string]any{"name": w.Name, "version": w.Version, "url": w.URL, "sha256": w.SHA256}
	}
	return out
}

var requirementSaid = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*([^;]*)`)

// Requirement: a requirement of pip, by the normal name of its package and what it asks of its version: `torch >= 2.5` -> torch, >=2.5
func Requirement(r string) (name, version string) {
	m := requirementSaid.FindStringSubmatch(r)
	if m == nil {
		return "", ""
	}
	return project.NormalName(m[1]), strings.ReplaceAll(strings.TrimSpace(m[2]), " ", "")
}

// withoutLocal: a version without its local part: 2.13.0+cu132 -> 2.13.0
func withoutLocal(v string) string {
	v, _, _ = strings.Cut(v, "+")
	return v
}
