// What a project builds ( ADR 0057 ): a `Build` layer is sources and the project's recipe, built on the machine of the run, in its
// store, named by everything that defines it, and never changed. It wraps the run with where it is: `$<NAME>_DIR`, the prefix's
// programs on the PATH, its libraries where they are looked for, the prefix in CMAKE_PREFIX_PATH and PKG_CONFIG_PATH.
//
//	{ "type": "Build", "name": "geogram", "variable": "GEOGRAM_DIR",
//	  "sources": [ { "at": "", "address": "git+https://…#commit=…", "sha256": "" }, { "at": "src/lib/exploragram", … } ],
//	  "run": [ "{root}/bench/geogram/build.sh" ], "recipe": "<sha256 of that script>",
//	  "native": true, "cpu": "x86_64 avx2 …", "env": "<what the layers before it are>" }

package layer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"

	"github.com/errand-run/errand/internal/project"
)

// BuildID: what names a build: a hash of all the layer says, which is everything that defines it
func BuildID(l project.Layer) string {
	b, _ := json.Marshal(l) // ( a map: its keys sorted, the same everywhere )
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:16]
}

// BuildPrefix: where it is, on this machine
func BuildPrefix(l project.Layer) string {
	return filepath.Join(MambaStore(), "build", l.String("name")+"-"+BuildID(l))
}

func builtName(l project.Layer) string { return l.String("name") }

// BuildRuns: whether it has a recipe; one without is its sources, as they are
func BuildRuns(l project.Layer) bool { _, ok := l["run"]; return ok }

func wrapBuild(l project.Layer, c Command, ctx Context) (Command, error) {
	prefix := BuildPrefix(l)
	if !BuildDone(l) {
		return c, ErrDeclared(builtName(l) + " is not built on this machine: `errand setup` builds it ( a run does, unless --no-setup )")
	}
	env := map[string]string{}
	for k, v := range c.Env {
		env[k] = v
	}
	env[l.String("variable")] = prefix
	before := func(name string, dirs ...string) {
		var there []string
		for _, d := range dirs {
			if isDir(d) {
				there = append(there, d)
			}
		}
		if len(there) == 0 {
			return
		}
		was, said := env[name]
		if !said {
			was = ctx.getenv(name)
		}
		joined := filepath.Join(there[0])
		for _, d := range there[1:] {
			joined += string(os.PathListSeparator) + d
		}
		if was != "" {
			joined += string(os.PathListSeparator) + was
		}
		env[name] = joined
	}
	before("PATH", filepath.Join(prefix, "bin"))
	before(librariesVariable(), filepath.Join(prefix, "lib"), filepath.Join(prefix, "lib64"))
	before("CMAKE_PREFIX_PATH", prefix)
	before("PKG_CONFIG_PATH", filepath.Join(prefix, "lib", "pkgconfig"), filepath.Join(prefix, "share", "pkgconfig"))
	return Command{c.Argv, env}, nil
}

// librariesVariable: where this system looks for shared libraries besides what a program says
func librariesVariable() string {
	switch runtime.GOOS {
	case "darwin":
		return "DYLD_FALLBACK_LIBRARY_PATH"
	case "windows":
		return "PATH"
	}
	return "LD_LIBRARY_PATH"
}

// BuildDone: whether it is built, whole, on this machine -- its mark is beside it, never in what the recipe installed
func BuildDone(l project.Layer) bool { return isDir(BuildPrefix(l)) && isFile(BuildMark(l)) }

// BuildMark: the file that says it is whole
func BuildMark(l project.Layer) string { return BuildPrefix(l) + ".built" }

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
