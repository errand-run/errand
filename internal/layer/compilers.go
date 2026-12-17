package layer

import (
	"path/filepath"
	"runtime"
	"sort"

	"github.com/errand-run/errand/internal/project"
)

// CxxKind: the family of the C++ compiler a run has, since the flags differ from one to another: gcc, clang or msvc
const CxxKind = "ERRAND_CXX_KIND"

// compilerPrograms: what each language's compiler is called in an environment of errand's, and the variables build tools read
var compilerPrograms = map[string]struct{ program, variable string }{
	"c": {"cc", "CC"}, "c++": {"c++", "CXX"}, "fortran": {"gfortran", "FC"}, "cuda": {"nvcc", "CUDACXX"},
}

// compilerVars: where the compilers an environment was asked for are ( ADR 0057 ), for a layer built at `prefix`
func compilerVars(l project.Layer, prefix string) map[string]string {
	out := map[string]string{}
	for _, language := range l.Strings("compilers") {
		c, ok := compilerPrograms[language]
		if !ok {
			continue
		}
		out[c.variable] = filepath.Join(prefix, "bin", c.program)
		if language == "c" || language == "c++" {
			out[CxxKind] = map[bool]string{true: "clang", false: "gcc"}[runtime.GOOS == "darwin"]
		}
	}
	return out
}

// toldCompilers: a command told where its compilers are -- by itself, once the environment is entered: what some packages of conda set
// as it is ( cuda-nvcc sets `CXX` ) comes before. What is said further in, by the project, is heard
func toldCompilers(c Command, vars map[string]string) Command {
	if len(vars) == 0 {
		return c
	}
	argv := []string{"env"}
	for _, name := range sortedKeys(vars) {
		value := vars[name]
		if said, ok := c.Env[name]; ok {
			value = said
		}
		argv = append(argv, name+"="+value)
	}
	return Command{append(argv, c.Argv...), c.Env}
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
