package means

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// shelf: a place's programs and a project's lock, held by a test
type shelf struct {
	there     map[string]string // program -> its version
	locked    map[string]layer.LockedTool
	installed map[string]string
	site      layer.LockedTool
	asked     []string // what was asked of the site
	pypi      []layer.Wheel
	wheels    []layer.WheelsAsked // what was asked of PyPI
}

func (s *shelf) There(finds []string) string {
	if said, asked := s.there[strings.Join(finds, " ")]; asked {
		return said
	}
	return s.there[finds[0]]
}
func (s *shelf) Locked(key string) (layer.LockedTool, bool) {
	t, ok := s.locked[key]
	return t, ok
}
func (s *shelf) Installed(env, pkg string) string    { return s.installed[env+" "+pkg] }
func (s *shelf) Keep(key string, t layer.LockedTool) { s.locked[key] = t }
func (s *shelf) Commit(src project.Source) (string, error) {
	if kept, ok := s.locked[GitKey(src)]; ok {
		return kept.Version, nil
	}
	s.asked = append(s.asked, GitKey(src))
	s.locked[GitKey(src)] = layer.LockedTool{Version: "c0ffee0123456789"}
	return "c0ffee0123456789", nil
}

func (s *shelf) Wheels(asked layer.WheelsAsked) ([]layer.Wheel, error) {
	s.wheels = append(s.wheels, asked)
	return s.pypi, nil
}

func (s *shelf) Resolve(key, wants string, _ project.Archive) (layer.LockedTool, error) {
	s.asked = append(s.asked, key+": "+wants)
	s.locked[key] = s.site
	return s.site, nil
}

func written(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		at := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func languageEnv(name, sub, version string) project.Env {
	tool := project.Languages()[name]
	tool.Project = sub
	if version != "" {
		tool.Version = version
	}
	return project.Env{Asks: &project.Asks{Tools: []project.Tool{tool}}}
}

func TestWhichVersionOfALanguage(t *testing.T) {
	manifest, compat := "julia_version = \"1.11.9\"\n", "[compat]\njulia = \"1.10\"\n"
	for _, c := range []struct {
		declared string
		files    map[string]string
		wants    string
	}{
		{"", nil, ""},
		{"", map[string]string{"Project.toml": compat}, ">=1.10"},
		{"1.11", map[string]string{"Project.toml": compat}, "1.11"},
		{"1.11", map[string]string{"Project.toml": compat, "Manifest.toml": manifest}, "==1.11.9"},
		{"1.12", map[string]string{"Manifest.toml": manifest}, "1.12"}, // ( what is declared is heard )
	} {
		p := mac
		p.Root = written(t, c.files)
		got, err := p.tool(languageEnv("Julia", ".", c.declared).Asks.Tools[0])
		if err != nil || got.wants != c.wants {
			t.Errorf("%q with %v: %q, not %q ( %v )", c.declared, c.files, got.wants, c.wants, err)
		}
	}
}

func TestALanguageIsTheMachinesOrItsSites(t *testing.T) {
	site := layer.LockedTool{Version: "1.11.9", Archives: map[string]layer.LockedArchive{"macos-arm64": {URL: "https://x/j.tar.gz", SHA256: "ab"}}}
	s := &shelf{there: map[string]string{"julia": "1.10.2"}, locked: map[string]layer.LockedTool{}, site: site}
	p := mac
	p.Tools, p.Root = s, written(t, map[string]string{"sim/Project.toml": ""})
	types := func(e project.Env) string {
		var out []string
		for _, l := range e.Stack {
			out = append(out, l.Type())
		}
		return strings.Join(out, " ")
	}
	env := languageEnv("Julia", "sim", "1.11")
	got, err := Lower("e", env, p)
	if err != nil || types(got) != "Archive Vars Prepare" || len(got.Found) > 0 {
		t.Fatalf("%v %v", got, err)
	}
	vars := got.Stack[1]["values"].(map[string]any)
	if vars["JULIA_PROJECT"] != "{root}/sim" || !reflect.DeepEqual(vars["JULIA_DEPOT_PATH"], []any{"{caches}/julia", ""}) {
		t.Errorf("%v", vars)
	}
	if l := got.Stack[2]; l.String("lock") != "sim/Manifest.toml" || !reflect.DeepEqual(l.Strings("files"), []string{"sim/Project.toml"}) {
		t.Errorf("%v", l)
	}
	// fixed from now on: asked no more, and a machine that has another of 1.11 does not take its own
	s.there["julia"] = "1.11.5"
	if got, err = Lower("e", env, p); err != nil || types(got) != "Archive Vars Prepare" || len(s.asked) != 1 {
		t.Errorf("%v %v %v", got, err, s.asked)
	}
	s.there["julia"] = "1.11.9"
	if got, err = Lower("e", env, p); err != nil || types(got) != "Vars Prepare" || !reflect.DeepEqual(got.Found, []string{"julia 1.11.9"}) {
		t.Errorf("%v %v", got, err)
	}
	// nothing fixed: the machine's own, which is then everybody's
	s.locked, s.there["julia"] = map[string]layer.LockedTool{}, "1.11.5"
	if got, err = Lower("e", env, p); err != nil || len(got.Found) != 1 || s.locked["julia 1.11"].Version != "1.11.5" {
		t.Errorf("%v %v %v", got, err, s.locked)
	}
	// its site has none for this system, and no package brings it
	s.locked, s.there = map[string]layer.LockedTool{}, nil
	linux := none
	linux.Tools = s
	if _, err = Lower("e", env, linux); !Unsuited(err) {
		t.Errorf("%v", err)
	}
}

func TestALanguageThatIsAPackage(t *testing.T) {
	s := &shelf{there: map[string]string{"cargo": "1.99.1"}, locked: map[string]layer.LockedTool{}, installed: map[string]string{}}
	p := mac
	p.Tools, p.Root = s, written(t, map[string]string{"Cargo.toml": "rust-version = \"1.80\"\n"})
	env := languageEnv("Rust", ".", "")
	if got, err := Lower("e", env, p); err != nil || len(got.Stack) != 1 || got.Stack[0].Type() != "Prepare" || len(got.Found) != 1 {
		t.Errorf("%v %v", got, err)
	}
	// another machine had it installed, in another version: the same is installed here
	s.installed["e rust"] = "1.92.0"
	got, err := Lower("e", env, p)
	if err != nil || len(got.Stack) != 2 || !reflect.DeepEqual(got.Stack[0].Strings("packages"), []string{"rust>=1.80"}) {
		t.Errorf("%v %v", got, err)
	}
	// the lock keeps both: with the packages, and without
	both, known := Variants("e", env)
	if !known || len(both) != 2 {
		t.Errorf("%v %v", both, known)
	}
}

// a module of the cluster that gives a language in the version wanted is loaded, the latest of them; the one the lock has fixed
func TestALanguageFromAModuleOfTheCluster(t *testing.T) {
	s := &shelf{there: map[string]string{}, locked: map[string]layer.LockedTool{}}
	p := none
	p.Tools, p.Root = s, written(t, map[string]string{"Project.toml": ""})
	modules := []project.Module{{Name: "go/1.24.5"}, {Name: "Julia/1.10.4"}, {Name: "Julia/1.11.6"}, {Name: "Julia/1.11.2"}}
	p.Modules = func() []project.Module { return modules }
	env := languageEnv("Julia", ".", "1.11")
	got, err := Lower("e", env, p)
	if err != nil || got.Stack[0].Type() != "ModuleLoad" || !reflect.DeepEqual(got.Stack[0].Strings("names"), []string{"Julia/1.11.6"}) ||
		!reflect.DeepEqual(got.Found, []string{"module Julia/1.11.6"}) || s.locked["julia 1.11"].Version != "1.11.6" {
		t.Fatalf("%v %v %v %v", got.Stack, got.Found, err, s.locked)
	}
	s.locked["julia 1.11"] = layer.LockedTool{Version: "1.11.2"}
	if got, err = Lower("e", env, p); err != nil || !reflect.DeepEqual(got.Stack[0].Strings("names"), []string{"Julia/1.11.2"}) {
		t.Errorf("the one fixed: %v %v", got.Stack, err)
	}
	// what a module is said to provide is heard over its name
	modules = []project.Module{{Name: "lang/x", Provides: []project.Provided{{Tool: "Julia", Version: "1.11.2"}}}}
	if got, err = Lower("e", env, p); err != nil || !reflect.DeepEqual(got.Stack[0].Strings("names"), []string{"lang/x"}) {
		t.Errorf("said: %v %v", got.Stack, err)
	}
	// of those errand saw, what it found they provide: one that leads nowhere is never taken, nor one it knows nothing of
	delete(s.locked, "julia 1.11")
	modules = []project.Module{{Name: "Julia/1.11.6", Seen: true, Provides: []project.Provided{}}, {Name: "Julia/1.11.5", Seen: true},
		{Name: "Julia/1.11.2", Seen: true, Provides: []project.Provided{{Tool: "Julia", Version: "1.11.2"}}}}
	if got, err = Lower("e", env, p); err != nil || !reflect.DeepEqual(got.Stack[0].Strings("names"), []string{"Julia/1.11.2"}) {
		t.Errorf("seen: %v %v", got.Stack, err)
	}
}

// on a place that loads modules first ( Jean Zay's `arch/h100` ), they come before the environment's, in the same layer
func TestTheModulesAPlaceLoadsFirst(t *testing.T) {
	s := &shelf{there: map[string]string{}, locked: map[string]layer.LockedTool{}}
	p := none
	p.Tools, p.Root = s, written(t, map[string]string{"Project.toml": ""})
	p.Modules = func() []project.Module { return []project.Module{{Name: "Julia/1.11.6"}} }
	p.First = []string{"arch/h100"}
	got, err := Lower("e", languageEnv("Julia", ".", "1.11"), p)
	if err != nil || got.Stack[0].Type() != "ModuleLoad" || !reflect.DeepEqual(got.Stack[0].Strings("names"), []string{"arch/h100", "Julia/1.11.6"}) {
		t.Fatalf("%v %v", got.Stack, err)
	}
	// with no module of the environment's, nothing is loaded
	p.Modules = func() []project.Module { return nil }
	s.there["julia"] = "1.11.6"
	if got, err = Lower("e", languageEnv("Julia", ".", "1.11"), p); err != nil || slices.ContainsFunc(got.Stack, func(l project.Layer) bool { return l.Type() == "ModuleLoad" }) {
		t.Errorf("%v %v", got.Stack, err)
	}
}
