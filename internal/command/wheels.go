package command

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/system"
)

// The wheels that complete the Python of a module of a cluster ( ADR 0057, step 6 ) are resolved where the command is typed, which has
// the internet a cluster may not have, by uv, for the module's system and its Python. Twice: with the module's packages at their
// versions, so that what depends on them goes with them; then without them, at the versions found, so that what only they need ( the
// libraries of CUDA that torch's wheels bring ) is not fetched. uv leaves out only what is not asked by name: what the module provides is
// not asked the second time.

// Wheels: the files of PyPI the module lacks, once a command; none for a command that only looks
func (b toolbox) Wheels(asked layer.WheelsAsked) ([]layer.Wheel, error) {
	if b.looks {
		return nil, nil
	}
	if got, ok := b.wheels[asked.Key()]; ok {
		return got, nil
	}
	b.t.Say("  resolving here what Python " + asked.Python + " of a module lacks ( " + asked.Platform + " )")
	got, err := resolveWheels(asked, b.t.Environ)
	if err == nil {
		b.wheels[asked.Key()] = got
	}
	return got, err
}

// resolveWheels: what uv comes to, in a directory of its own
func resolveWheels(asked layer.WheelsAsked, environ []string) ([]layer.Wheel, error) {
	lacking := slices.DeleteFunc(slices.Clone(asked.Pip), func(r string) bool { name, _ := means.Requirement(r); return asked.Provided[name] != "" })
	if len(lacking) == 0 {
		return nil, nil
	}
	scratch := filepath.Join(system.Cache(), "tmp")
	_ = os.MkdirAll(scratch, 0o755)
	dir, err := os.MkdirTemp(scratch, "wheels-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	at := func(name string) string { return filepath.Join(dir, name) }
	names := slices.Sorted(maps.Keys(asked.Provided))
	for name, lines := range map[string][]string{"in.txt": asked.Pip, "lacking.txt": lacking, "provided.txt": pinned(asked.Provided), "names.txt": names} {
		if err := os.WriteFile(at(name), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			return nil, err
		}
	}
	target := []string{"--python-platform", asked.Platform, "--python-version", asked.Python, "--only-binary", ":all:", "--no-header", "-q"}
	with := []string{"-c", at("versions.txt")} // ( the first time: the versions that go with the module's )
	if _, err := uvHere(environ, append([]string{"pip", "compile", at("in.txt"), "-c", at("provided.txt"), "-o", at("versions.txt")}, target...)...); err != nil {
		with = nil // ( the module's versions are not on PyPI: the newest of the rest )
	}
	args := append([]string{"pip", "compile", at("lacking.txt"), "--excludes", at("names.txt"), "--format", "pylock.toml", "-o", at("pylock.toml")}, with...)
	if said, err := uvHere(environ, append(args, target...)...); err != nil {
		return nil, fmt.Errorf("PyPI has not all of it in wheels for %s, Python %s, and the cluster builds none: %s\n"+
			"a version that has one ( `pip = [ \"name==…\" ]` ), or errand's own environment ( `via = \"image\"` )", asked.Platform, asked.Python, kit.EndOf(said, 600))
	}
	text, err := os.ReadFile(at("pylock.toml"))
	if err != nil {
		return nil, err
	}
	return wheelsIn(string(text))
}

// pinned: packages at their versions, as PyPI has them: 2.13.0 of the module's 2.13.0+cu132
func pinned(packages map[string]string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(packages)) {
		release, _, _ := strings.Cut(packages[name], "+")
		out = append(out, name+"=="+release)
	}
	return out
}

// uvHere: uv, found or fetched here, with these arguments -> what it said
func uvHere(environ []string, args ...string) (string, error) {
	cmd := exec.Command("bash", "-c", layer.UvFind+` && "$uv" "$@"`, "bash")
	cmd.Args = append(cmd.Args, args...)
	cmd.Env = environ
	said, err := cmd.CombinedOutput()
	return string(said), err
}

var (
	lockedPackage = regexp.MustCompile(`(?m)^name = "([^"]+)"\s*\nversion = "([^"]+)"`)
	lockedWheel   = regexp.MustCompile(`\{ url = "([^"]+\.whl)"[^\n]*?sha256 = "([0-9a-f]{64})"`)
)

// wheelsIn: the wheel of each package of a `pylock.toml` uv wrote for one system, the first it lists
func wheelsIn(pylock string) ([]layer.Wheel, error) {
	var out []layer.Wheel
	for _, part := range strings.Split(pylock, "[[packages]]")[1:] {
		p, w := lockedPackage.FindStringSubmatch(part), lockedWheel.FindStringSubmatch(part)
		if p == nil {
			continue
		}
		if w == nil {
			return nil, fmt.Errorf("%s %s has no wheel", p[1], p[2])
		}
		out = append(out, layer.Wheel{Name: project.NormalName(p[1]), Version: p[2], URL: w[1], SHA256: w[2]})
	}
	return out, nil
}
