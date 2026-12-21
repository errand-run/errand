// A Python taken from a module of a cluster ( ADR 0057, step 6 ): a `ModuleVenv` layer, inside the `ModuleLoad` that loads the module, is
// a venv `--system-site-packages` over the module's Python, holding what the module lacks. Its wheels were resolved where the command
// is typed, for the module's system and version of Python, and are fetched as data are ( ADR 0045 ): relayed where the machine has no
// internet. It is named by what it holds, kept in the store and never changed.
//
//	<errand's directory>/envs/venv/<id>/            the venv, complete once `errand-built.json` is there
//	<errand's directory>/envs/venv/<id>.wheels/     the wheels it is installed from, without the network, while it is made

package layer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/project"
)

// BuiltMark: in a directory of the store, that it is complete
const BuiltMark = "errand-built.json"

// Wheel: a file of PyPI, by the package and the version it is of
type Wheel struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
}

// File: its name, as pip reads the tags of a wheel in it
func (w Wheel) File() string { return w.URL[strings.LastIndex(w.URL, "/")+1:] }

// WheelsAsked: what is asked of PyPI to complete the Python of a module -- the requirements, for its system and its version, the
// packages the module provides being left out, what depends on them taken at the versions that go with the module's
type WheelsAsked struct {
	Python   string            `json:"python"`   // the module's: 3.12.13
	Platform string            `json:"platform"` // as uv says it: x86_64-manylinux_2_28
	Pip      []string          `json:"pip"`      // the requirements
	Provided map[string]string `json:"provided"` // the packages the module provides, at their versions
}

// Key: what was asked, in a word: what the lock keeps the wheels under
func (w WheelsAsked) Key() string {
	b, _ := json.Marshal(w)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:16]
}

// OverModule: what the lock keeps of the Python of a module an environment took: what was asked of PyPI, and the wheels it came to
type OverModule struct {
	Asked  string  `json:"asked"`
	Wheels []Wheel `json:"wheels"`
}

// ModuleVenvWheels: the wheels of a `ModuleVenv` layer
func ModuleVenvWheels(l project.Layer) []Wheel {
	var out []Wheel
	b, _ := json.Marshal(l["wheels"])
	_ = json.Unmarshal(b, &out)
	return out
}

// ModuleVenvID: what names the venv in the store: the module, its Python, what is installed over it, and where the packages one works
// on are on this machine
func ModuleVenvID(l project.Layer, root string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00", l.String("module"), l.String("python"))
	for _, w := range ModuleVenvWheels(l) {
		fmt.Fprintf(h, "%s\x00", w.SHA256)
	}
	for _, field := range [][]string{l.Strings("pip"), DevelopRoots(l, root)} {
		fmt.Fprintf(h, "%s\x00", strings.Join(field, "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// ModuleVenvPrefix: where the venv is on this machine
func ModuleVenvPrefix(l project.Layer, root string) string {
	return filepath.Join(MambaStore(), "venv", ModuleVenvID(l, root))
}

// DevelopRoots: where Python imports the packages one works on from, on this machine, as `pip install -e` would have them
func DevelopRoots(l project.Layer, root string) []string {
	var out []string
	for _, d := range l.Strings("develop") {
		out = append(out, importRoot(d, root))
	}
	slices.Sort(out)
	return out
}

func moduleVenvName(l project.Layer) string { return "python over " + l.String("module") }

// wrapModuleVenv: the command in the venv -- its interpreter, and its programs first on the PATH the module made, which is known only
// once it is loaded
func wrapModuleVenv(l project.Layer, c Command, ctx Context) (Command, error) {
	prefix := ModuleVenvPrefix(l, ctx.Root)
	if !kit.Exists(filepath.Join(prefix, BuiltMark)) {
		return c, ErrDeclared(moduleVenvName(l) + " is not built on this machine: `errand setup` builds it ( a run does, unless --no-setup )")
	}
	enter := `PATH="$1/bin:$PATH" VIRTUAL_ENV="$1"; export PATH VIRTUAL_ENV; shift; exec "$@"`
	argv := append([]string{"sh", "-c", enter, "sh", prefix}, under(c.Argv, filepath.Join(prefix, "bin", "python"))...)
	return Command{argv, c.Env}, nil
}
