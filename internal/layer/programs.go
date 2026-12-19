package layer

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/project"
)

// CxxKind: the family of the C++ compiler a run has, since the flags differ from one to another: gcc, clang or msvc
const CxxKind = "ERRAND_CXX_KIND"

// programVars: where the programs an environment was asked for are ( ADR 0057: `$CXX`, `$CUDACXX` ), for a layer built at `prefix`
func programVars(l project.Layer, prefix string) map[string]string {
	out := map[string]string{}
	programs, _ := l["programs"].(map[string]any)
	for variable, program := range programs {
		out[variable] = filepath.Join(prefix, "bin", fmt.Sprint(program))
		if variable == "CXX" || variable == "CC" {
			out[CxxKind] = map[bool]string{true: "clang", false: "gcc"}[runtime.GOOS == "darwin"]
		}
	}
	return out
}

// compiledAgainst: what a compiler of the machine reads to find the headers and libraries of a conda environment it compiles against,
// as conda's own compilers are told when it is entered: its include/ and lib/, and lib/ as the run path of what it links. Only where the
// environment says so ( `compiled_against`: its C or C++ is the machine's )
func compiledAgainst(l project.Layer, prefix string, ctx Context) map[string]string {
	if against, _ := l["compiled_against"].(bool); !against || OnWindows {
		return nil
	}
	include, lib := filepath.Join(prefix, "include"), filepath.Join(prefix, "lib")
	return map[string]string{
		"CPATH":        pathBefore(include, ctx.getenv("CPATH")),
		"LIBRARY_PATH": pathBefore(lib, ctx.getenv("LIBRARY_PATH")),
		"LDFLAGS":      strings.TrimSpace("-Wl,-rpath," + lib + " " + ctx.getenv("LDFLAGS")),
	}
}

func pathBefore(dir, rest string) string {
	if rest == "" {
		return dir
	}
	return dir + string(os.PathListSeparator) + rest
}

// toldPrograms: a command told where its programs are -- by itself, once the environment is entered: what some packages of conda set
// as it is ( cuda-nvcc sets `CXX` ) comes before. What is said further in, by the project, is heard
func toldPrograms(c Command, vars map[string]string) Command {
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

var versionSaid = regexp.MustCompile(`\d+(\.\d+)+([-+][0-9A-Za-z.]+)?`)

// VersionIn: the first version a program's words say, `julia version 1.11.6` -> 1.11.6; "" when they say none
func VersionIn(said string) string { return versionSaid.FindString(said) }

// ProgramVersion: the version a program of this machine says it is, asked with these words; "" when there is none. `environ`: the
// surroundings it is looked for in, nil for this process's
func ProgramVersion(words, environ []string) string {
	if len(words) == 0 {
		return ""
	}
	if environ == nil {
		environ = os.Environ()
	}
	home, _ := os.UserHomeDir() // ( not the project: rustup would fetch what its files say, just to answer )
	program, err := kit.LookIn(words[0], environ, home)
	if err != nil {
		return ""
	}
	asked, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(asked, program, words[1:]...)
	cmd.Env, cmd.Dir = environ, home
	said, err := cmd.Output()
	if err != nil {
		return ""
	}
	return versionSaid.FindString(string(said))
}
