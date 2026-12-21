package means

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// A module of a cluster that carries a Python ( `python/3.12.2`, `pytorch-gpu/py3/2.13.0` ) is loaded once, and its Python asked its
// version and its packages, with nothing installed ( ADR 0057, step 6 ). What errand writes of it is the Python and the framework
// packages; the whole list stays in what errand keeps of the modules ( `modules-provided.json` ).

// pythonModules: the names of the modules that carry a Python
var pythonModules = []string{"python", "pytorch-*", "tensorflow-*", "jax-*", "anaconda-*"}

// Frameworks: the packages that make a module's Python worth taking, and that are written of it
var Frameworks = []string{"jax", "jaxlib", "numpy", "tensorflow", "torch"}

// pythonSays: what a Python says of itself, as JSON: its version, and its packages with theirs. Without importlib.metadata ( before
// 3.8 ), no packages
const pythonSays = `import json, platform
try:
    import importlib.metadata as m
    packages = { d.metadata[ "Name" ]: d.version for d in m.distributions() if d.metadata[ "Name" ] }
except ImportError:
    packages = { }
print( json.dumps( { "version": platform.python_version(), "packages": packages } ) )`

// PythonSays: the line that has the Python of the PATH say what it is, with `load` ( `loading` ) first; "" for nothing
func PythonSays(load string) string {
	ask := "exec python -c " + layer.Quote(pythonSays)
	if load == "" {
		return ask
	}
	return load + " && " + ask
}

// pythonInModule: the Python a module puts on the PATH, and all its packages
func pythonInModule(load string) (project.Provided, bool) {
	return PythonSaid(run("bash", "-lc", PythonSays(load)))
}

// PythonSaid: what the Python said of itself, as a module provides it; false when it said nothing
func PythonSaid(said string) (project.Provided, bool) {
	var got struct {
		Version  string            `json:"version"`
		Packages map[string]string `json:"packages"`
	}
	lines := strings.Split(strings.TrimSpace(said), "\n") // ( a profile may write before it )
	if json.Unmarshal([]byte(lines[len(lines)-1]), &got) != nil || got.Version == "" {
		return project.Provided{}, false
	}
	packages := map[string]string{}
	for name, version := range got.Packages {
		packages[project.NormalName(name)] = version
	}
	return project.Provided{Tool: "Python", Version: got.Version, Packages: packages}, true
}

// asWritten: what a module provides, as errand writes it: of a Python, the framework packages only
func asWritten(all []project.Provided) []project.Provided {
	out := slices.Clone(all)
	for i, p := range out {
		if p.Tool == "Python" {
			out[i].Packages = frameworksOf(p.Packages)
		}
	}
	return out
}

// frameworksOf: of packages, the framework ones
func frameworksOf(packages map[string]string) map[string]string {
	out := maps.Clone(packages)
	maps.DeleteFunc(out, func(name, _ string) bool { return !slices.Contains(Frameworks, name) })
	if len(out) == 0 {
		return nil
	}
	return out
}
