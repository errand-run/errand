package means

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/system"
)

// The compilers of a machine are seen with the rest and written among its tools, with the newest norms of C++ and of C they accept,
// each tried once on an empty file ( ADR 0057 ): `Compiler( "g++", path = "/usr/bin/g++", version = "13.3.0", cpp = 23, c = 17 )`. A
// compiled language takes the first that accepts its norm, else errand's.

// family: compilers that read the same flags: their programs for C++ and for C, and what says their version
type family struct {
	name, cxx, c, version string
}

var families = []family{{"gcc", "g++", "gcc", "-dumpfullversion"}, {"clang", "clang++", "clang", "-dumpversion"}}

// norms tried, the newest first
var (
	cppNorms = []int{26, 23, 20, 17, 14, 11}
	cNorms   = []int{23, 17, 11, 99}
)

// CompilersHere: the compilers on this machine's PATH, each once: `g++` that is clang ( macOS ) is clang's
func CompilersHere() []project.Installed {
	var out []project.Installed
	for _, f := range families {
		path, err := exec.LookPath(f.cxx)
		if err != nil {
			continue
		}
		if c, ok := compilerAt(path, f); ok {
			out = append(out, c)
		}
	}
	return out
}

// What was found of a compiler is kept in errand's store, as long as its file is the same: a run that arrives on a node does not try them
// again
var (
	triedMu   sync.Mutex
	tried     map[string]triedCompiler // by path
	triedFile = func() string { return filepath.Join(system.Cache(), "compilers-tried.json") }
)

type triedCompiler struct {
	Stamp string            `json:"stamp"`
	Found project.Installed `json:"found"`
	OK    bool              `json:"ok"`
}

// triedBefore: what was found of a compiler, the file being as it is
func triedBefore(path, stamp string) (triedCompiler, bool) {
	triedMu.Lock()
	defer triedMu.Unlock()
	if tried == nil {
		tried = map[string]triedCompiler{}
		if said, err := os.ReadFile(triedFile()); err == nil {
			_ = json.Unmarshal(said, &tried)
		}
	}
	t, ok := tried[path]
	return t, ok && t.Stamp == stamp
}

// triedNow: what was found of it, kept
func triedNow(path string, t triedCompiler) {
	triedMu.Lock()
	defer triedMu.Unlock()
	tried[path] = t
	_ = kit.WriteWholeJSON(triedFile(), tried)
}

// compilerAt: a compiler of a family, tried once for as long as its file does not change
func compilerAt(path string, f family) (project.Installed, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return project.Installed{}, false
	}
	stamp := st.ModTime().String() + strconv.FormatInt(st.Size(), 10)
	if t, known := triedBefore(path, stamp); known {
		return t.Found, t.OK
	}
	found, ok := compilerSaid(run("bash", "-c", compilerScript(f)), f)
	if ok {
		found.Path = path
	}
	triedNow(path, triedCompiler{stamp, found, ok})
	return found, ok
}

// compilerInModule: the compiler of a family a module of a cluster puts on the PATH, as a module provides it
func compilerInModule(module string, f family) (project.Provided, bool) {
	said, ok := compilerSaid(run("bash", "-lc", "module load "+layer.Quote(module)+" >/dev/null 2>&1 || exit 1\n"+compilerScript(f)), f)
	return project.Provided{Tool: "Compiler", Name: said.Name, Version: said.Version, Cpp: said.Cpp, C: said.C}, ok
}

// compilerScript: what says of the compiler of a family on the PATH, a line each: where it is, the first line of its `--version`,
// its version, the newest norm of C++ it accepts, the newest of C its C compiler beside it accepts ( "-": none )
func compilerScript(f family) string {
	tries := func(program, lang, std string, norms []int) string {
		var each []string
		for _, n := range norms {
			each = append(each, strconv.Itoa(n))
		}
		return `n=-; for v in ` + strings.Join(each, " ") + `; do "` + program + `" -std=` + std + `$v -fsyntax-only -x ` + lang +
			` /dev/null >/dev/null 2>&1 && { n=$v; break; }; done; echo $n`
	}
	return `cxx=$(command -v ` + f.cxx + `) || exit 1
cc="$(dirname "$cxx")/` + f.c + `"
echo "$cxx"
"$cxx" --version 2>/dev/null | head -n 1
"$cxx" ` + f.version + ` 2>/dev/null | head -n 1
` + tries("$cxx", "c++", "c++", cppNorms) + `
if [ -x "$cc" ]; then ` + tries("$cc", "c", "c", cNorms) + `; else echo -; fi`
}

// compilerSaid: what the script says -> the compiler, when it is of the family and accepts a norm
func compilerSaid(said string, f family) (project.Installed, bool) {
	lines := strings.Split(strings.TrimSpace(said), "\n")
	if len(lines) < 5 || (f.name == "gcc") == strings.Contains(strings.ToLower(lines[1]), "clang") {
		return project.Installed{}, false
	}
	cpp, _ := strconv.Atoi(strings.TrimSpace(lines[3]))
	c, _ := strconv.Atoi(strings.TrimSpace(lines[4]))
	out := project.Installed{Kind: "Compiler", Name: f.cxx, Path: strings.TrimSpace(lines[0]), Version: layer.VersionIn(lines[2]), Cpp: cpp, C: c}
	return out, cpp > 0
}

// run: what a command writes, within a minute; "" when it fails
func run(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// familyOf: the family of a compiler by its program, `g++` -> gcc
func familyOf(program string) (family, bool) {
	for _, f := range families {
		if f.cxx == program || f.c == program || f.name == program {
			return f, true
		}
	}
	return family{}, false
}
