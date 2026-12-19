package layer

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/project"
)

// An image errand makes of an environment ( ADR 0057 ): the environment is built by errand where the image is made, in its store, as
// it would be for a run there, and copied into the image as it is, at the same path -- a conda prefix does not move --, which
// `ImageEnv` names inside. On a base that has nothing else: the rest is the environment's.

// ImageEnv: where an image errand makes has its environment
const ImageEnv = "/opt/errand/env"

const imageBase = "debian:trixie-slim"

// environmentOf: the layer of errand's an image is made of; false for an image of a recipe, or of nothing errand makes
func environmentOf(l project.Layer) (project.Layer, bool) {
	if l.Type() != "Apptainer" {
		return nil, false
	}
	switch v := l["environment"].(type) {
	case project.Layer:
		return v, true
	case map[string]any:
		return project.Layer(v), true
	}
	return nil, false
}

// madeByErrand: whether errand makes the image of the layer -- from a recipe, of an environment, or of a base one names
func madeByErrand(l project.Layer) bool {
	_, ofEnvironment := environmentOf(l)
	return l.Type() == "Apptainer" && (l.String("recipe") != "" || ofEnvironment || isBase(l))
}

// environmentSteps: the lines that make the image of the environment the build runs in, at `target` -- its recipe written there,
// since the place of the environment is known only where it is built
func environmentSteps(target, base string, build func(out, from string) string) []string {
	def := target + ".def"
	prefix := `${CONDA_PREFIX:-$( cd "$( dirname "$( command -v python )" )/.." && pwd )}`
	bootstrap := "printf '%s\\n' 'Bootstrap: docker' " + Quote("From: "+imageBase)
	if base != "" { // the image of a base one names, made on this machine first
		bootstrap = "printf '%s\\n' 'Bootstrap: localimage' " + Quote("From: "+base)
	}
	write := "mkdir -p " + Quote(filepath.Dir(target)) + ` && p="` + prefix + `" && ` + bootstrap + ` '' '%files' "    $p" '' '%post' ` +
		`"    mkdir -p ` + filepath.Dir(ImageEnv) + ` && ln -sfn $p ` + ImageEnv + `" > ` + Quote(def)
	return []string{write + " && " + build(target, def) + " && rm -f " + Quote(def)}
}

// scratchOfEnvironment: where apptainer unpacks what it builds, for an image of an environment: errand's store, which has room
// ( a /tmp in memory does not hold a whole environment twice )
const scratchOfEnvironment = `"${ERRAND_CACHE_DIR:-$HOME/.cache/errand}/tmp/apptainer"`

// wrapPrefix: a command in an environment that is already there, at `path` -- as an image errand made holds it: its programs first
// on the PATH, those it was asked for said, and what the project works on found from the project. What is said further in is heard.
// The PATH is said to apptainer too, which does not pass it into an image
func wrapPrefix(l project.Layer, c Command, ctx Context) (Command, error) {
	path := l.String("path")
	env := map[string]string{"CONDA_PREFIX": path}
	for k, v := range programVars(l, path) {
		env[k] = v
	}
	bins := filepath.Join(path, "bin")
	var roots []string
	for _, d := range l.Strings("develop") {
		roots = append(roots, importRoot(d, ctx.Root))
	}
	argv := c.Argv
	if len(roots) > 0 {
		overlay := developOverlay(path, roots)
		bins = filepath.Join(overlay, "bin") + string(os.PathListSeparator) + bins
		argv = append([]string{"sh", "-c", overlayScript(path, overlay, roots), "sh"}, argv...)
	}
	env["PATH"] = bins + string(os.PathListSeparator) + ctx.getenv("PATH")
	env["APPTAINERENV_PREPEND_PATH"], env["SINGULARITYENV_PREPEND_PATH"] = bins, bins
	for k, v := range c.Env {
		env[k] = v
	}
	return Command{argv, env}, nil
}

// developOverlay: where the packages one works on are put over an environment in an image, which cannot be written: a venv that sees
// it, in errand's store, named by what it holds -- as `pip install -e` would, with no internet to fetch what builds them
func developOverlay(path string, roots []string) string {
	sum := sha256.Sum256([]byte(path + "\x00" + strings.Join(roots, "\x00")))
	return filepath.Join(MambaStore(), "develop", hex.EncodeToString(sum[:])[:16])
}

// overlayScript: the overlay made, by whichever run comes first, then the command
func overlayScript(path, overlay string, roots []string) string {
	o := Quote(overlay)
	return `if [ ! -x ` + o + `/bin/python ]; then t=` + o + `.$$; ` + Quote(filepath.Join(path, "bin", "python")) +
		` -m venv --system-site-packages --without-pip "$t" && for d in "$t"/lib/python*/site-packages; do printf '%s\n' ` + sh(roots...) +
		` > "$d/errand-develop.pth"; done && { mv "$t" ` + o + ` 2>/dev/null || rm -rf "$t"; }; fi; exec "$@"`
}

// importRoot: where Python imports a package of the project from, as `pip install -e` would have it: its `src`, when it has one
func importRoot(dir, root string) string {
	dir, _, _ = strings.Cut(dir, "[") // ( `.[cuda]`: the extras are the environment's )
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	if st, err := os.Stat(filepath.Join(dir, "src")); err == nil && st.IsDir() {
		return filepath.Join(dir, "src")
	}
	return dir
}

// BuilderOf: the machine that makes the image of an environment in a stack, by its name
func BuilderOf(stack []project.Layer) string {
	for _, l := range stack {
		if _, ok := environmentOf(l); ok {
			return l.String("builder")
		}
	}
	return ""
}
