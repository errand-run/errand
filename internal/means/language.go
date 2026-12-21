package means

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// Toolbox: what is known of the programs of a place, and of those the project has fixed already
type Toolbox interface {
	// There: the version a program of that place says it is; "" when there is none
	There(finds []string) string
	// Locked: what the project's lock says a tool came to
	Locked(key string) (layer.LockedTool, bool)
	// Installed: the version the lock has of a package of an environment, resolved before
	Installed(env, pkg string) string
	// Keep: a version taken, written in the project's lock
	Keep(key string, t layer.LockedTool)
	// Resolve: the newest version of an archive that suits `wants`, and where each system has it
	Resolve(key, wants string, a project.Archive) (layer.LockedTool, error)
	// Commit: the commit of a repository's branch or tag that sources are taken at: the one kept, else its newest, then kept
	Commit(s project.Source) (string, error)
	// Wheels: the files of PyPI that complete the Python of a module, resolved here ( pythonmodule.go ); none for a command that only
	// looks
	Wheels(asked layer.WheelsAsked) ([]layer.Wheel, error)
}

// tool: one module whose programs are its own, as it is taken on a place
type tool struct {
	project.Tool
	at    Place
	wants string // the version: `1.11`, `==1.11.9`, `>=1.10`; "": any
}

func (p Place) tool(t project.Tool) (tool, error) {
	v, there, err := valueOf(t.Version, p)
	if err != nil {
		return tool{}, err
	}
	out := tool{Tool: t, at: p}
	if there && v != nil {
		out.wants = strings.ReplaceAll(v.(string), " ", "")
	}
	for _, said := range t.Versions {
		out.wants = out.told(said)
	}
	return out, nil
}

// told: the version wanted, with what a file of the project says of it: exactly when its language's lock does, within what was
// declared; at least, when nothing else says more
func (t tool) told(said []string) string {
	if len(said) != 3 {
		return t.wants
	}
	file, pattern, op := said[0], said[1], said[2]
	text, err := os.ReadFile(filepath.Join(t.at.Root, filepath.FromSlash(t.file(file))))
	read, wrong := regexp.Compile(pattern)
	if err != nil || wrong != nil || t.at.Root == "" {
		return t.wants
	}
	m := read.FindSubmatch(text)
	if len(m) < 2 || t.wants != "" && (op == ">=" || !layer.VersionMatches(string(m[1]), t.wants)) {
		return t.wants
	}
	return op + string(m[1])
}

// file: one of the project's, from its root
func (t tool) file(name string) string { return path.Join(t.Project, name) }

// key: what the lock calls it: `julia 1.11`
func (t tool) key() string {
	return strings.TrimSpace(strings.ToLower(t.Tool.Tool) + " " + strings.TrimPrefix(t.wants, "=="))
}

// ToolKeys: what the lock may say of the tools of an environment
func ToolKeys(e project.Env, root string) []string {
	var out []string
	if e.Asks == nil {
		return nil
	}
	for _, said := range e.Asks.Tools {
		if said.Build != nil {
			out = append(out, buildKeys(*said.Build)...)
			continue
		}
		if asksPython(said) { // ( what completes the Python of a module, where one is taken )
			out = append(out, pythonKey(said))
		}
		if said.Archive == nil {
			continue
		}
		if t, err := (Place{Root: root, terms: func(string) (bool, error) { return false, nil }}).tool(said); err == nil {
			out = append(out, t.key())
		}
	}
	return out
}

// install: how a module's programs get there -- the place's own, when it is the version wanted; what its site has ready; the
// packages that bring it
func (a *asks) install(said project.Tool, at Place) error {
	t, err := at.tool(said)
	if err != nil {
		return err
	}
	if found, err := a.takesThere(t); err != nil || found {
		return err
	}
	if a.loads(t) {
		return nil
	}
	if compiled, err := a.compiles(t); err != nil || compiled {
		return err
	}
	if t.Archive != nil && at.Tools != nil {
		if there, err := a.unpacks(t); err != nil || there {
			return err
		}
	}
	packages, err := listOf(t.Packages, at)
	if err != nil {
		return err
	}
	if t.Archive != nil && at.Tools != nil && len(packages) == 0 {
		return ErrUnsuited{t.Said + ": its site has none for this system"}
	}
	for _, p := range packages {
		a.packages = added(a.packages, strings.ReplaceAll(p, "{version}", condaVersion(t.wants)))
	}
	return nil
}

// takesThere: whether the place has it already, in the version wanted: the one the project has fixed, else one that suits. With no
// place, both may be
func (a *asks) takesThere(t tool) (bool, error) {
	if len(t.Finds) == 0 {
		return false, nil
	}
	if t.at.terms != nil {
		return t.at.terms(foundTerm(t.Tool))
	}
	if t.at.Tools == nil {
		return false, nil
	}
	wants := t.wants
	locked, fixed := t.at.Tools.Locked(t.key())
	if t.Archive == nil {
		locked.Version = t.at.Tools.Installed(t.at.env, t.pkg())
		fixed = locked.Version != "" && layer.VersionMatches(locked.Version, wants)
	}
	if fixed {
		wants = "==" + locked.Version
	}
	there := t.at.Tools.There(t.Finds)
	if there == "" || !layer.VersionMatches(there, wants) {
		return false, nil
	}
	a.found = append(a.found, t.Finds[0]+" "+there)
	if t.Archive != nil && !fixed && !strings.HasPrefix(t.wants, "==") { // ( its language's lock says it otherwise )
		t.at.Tools.Keep(t.key(), layer.LockedTool{Version: there})
	}
	return true, nil
}

// loads: whether a module of the cluster gives it, in the version wanted -- the latest of those that do; the one the project has fixed
func (a *asks) loads(t tool) bool {
	if len(t.Modules) == 0 || t.at.Modules == nil || t.at.terms != nil {
		return false
	}
	wants := t.wants
	if t.at.Tools != nil {
		if locked, fixed := t.at.Tools.Locked(t.key()); fixed && t.Archive != nil {
			wants = "==" + locked.Version
		}
	}
	var suits []project.Module // ( the latest first )
	for _, m := range t.at.Modules() {
		if v, gives := m.Giving(t.Tool.Tool, t.Modules); gives && (wants == "" || v != "" && layer.VersionMatches(v, wants)) {
			suits = append(suits, m)
		}
	}
	slices.SortStableFunc(suits, func(a, b project.Module) int {
		va, _ := a.Giving(t.Tool.Tool, t.Modules)
		vb, _ := b.Giving(t.Tool.Tool, t.Modules)
		return layer.CompareVersions(vb, va)
	})
	if len(suits) == 0 {
		return false
	}
	best := suits[0].Name
	version, _ := suits[0].Giving(t.Tool.Tool, t.Modules)
	a.modules = added(a.modules, best)
	a.found = append(a.found, "module "+best)
	if t.Archive != nil && version != "" && t.at.Tools != nil && !strings.HasPrefix(wants, "==") {
		t.at.Tools.Keep(t.key(), layer.LockedTool{Version: version})
	}
	return true
}

// foundTerm: that a place has a program already, as a condition among the others ( see Variants )
func foundTerm(t project.Tool) string { return "has " + t.Finds[0] }

// pkg: the package that brings it
func (t tool) pkg() string {
	items, _ := t.Packages.([]any)
	if len(items) == 0 {
		return ""
	}
	name, _ := items[0].(string)
	return strings.TrimSuffix(strings.TrimPrefix(name, "conda:"), "{version}")
}

// unpacks: its archive, for this system -> false when its site has none
func (a *asks) unpacks(t tool) (bool, error) {
	f, err := t.at.Facts()
	if err != nil {
		return false, err
	}
	system := f.System + "-" + f.Arch
	locked, known := t.at.Tools.Locked(t.key())
	if _, has := locked.Archives[system]; !has {
		wants := t.wants
		if known {
			wants = "==" + locked.Version
		}
		if locked, err = t.at.Tools.Resolve(t.key(), wants, *t.Archive); err != nil {
			return false, err
		}
	}
	one, has := locked.Archives[system]
	if !has && locked.Version != "" {
		return false, nil
	}
	version := locked.Version
	if version == "" { // ( not looked for yet: a command that only looks )
		version = t.wants
	}
	a.archives = append(a.archives, project.Layer{"type": "Archive", "name": strings.ToLower(t.Tool.Tool), "version": version, "url": one.URL, "sha256": one.SHA256})
	return true, nil
}

// prepares: what its own tool installs of what the project's files say, when it has them
func (a *asks) prepares(t project.Tool, at Place) {
	if len(t.Prepare) == 0 || len(t.Files) == 0 || at.Root == "" {
		return
	}
	in := tool{Tool: t, at: at}
	if _, err := os.Stat(filepath.Join(at.Root, filepath.FromSlash(in.file(t.Files[0])))); err != nil {
		return
	}
	files := make([]string, len(t.Files))
	for i, f := range t.Files {
		files[i] = in.file(f)
	}
	command := make([]string, len(t.Prepare))
	for i, w := range t.Prepare {
		command[i] = inProject(w, t)
	}
	a.prepare = append(a.prepare, project.Layer{"type": "Prepare", "command": anys(command), "files": anys(files), "lock": in.file(t.Lock)})
}

// inProject: a word or a value of a module, `{project}` being the directory of its files
func inProject(word string, t project.Tool) string {
	return strings.ReplaceAll(word, "{project}", path.Join("{root}", t.Project))
}

// varsOf: the variables of a module
func varsOf(v any, t project.Tool) any {
	switch v := v.(type) {
	case string:
		return inProject(v, t)
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = varsOf(x, t)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, x := range v {
			out[k] = varsOf(x, t)
		}
		return out
	}
	return v
}

var clause = regexp.MustCompile(`^(>=|<=|==|!=|>|<|=)?(.*)$`)

// condaVersion: a version as conda's catalogue writes it after a name: `1.11` is any of 1.11
func condaVersion(wants string) string {
	if wants == "" {
		return ""
	}
	clauses := strings.Split(wants, ",")
	for i, c := range clauses {
		m := clause.FindStringSubmatch(c)
		op := m[1]
		if op == "" || op == "=" {
			if op = "=="; len(clauses) == 1 {
				op = "="
			}
		}
		clauses[i] = op + m[2]
	}
	return strings.Join(clauses, ",")
}
