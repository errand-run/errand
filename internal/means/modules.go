package means

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// The modules of a cluster ( environment modules, Lmod ) are seen on the machine one logs in to, and written in its `tools`; its
// nodes, which share its disks, take them ( ADR 0057 ).

// ModulesHere: the modules this machine offers that errand makes use of, and what each provides, loaded one by one and their program
// asked; what was found is kept in `known`, and only a module never looked at is loaded. `first`: what is loaded before any of them,
// that makes them there ( a partition's, Jean Zay's `arch/h100` ). -> those, and how many others there are: a cluster has hundreds
// ( Jean Zay, 1400 ), which nothing of errand's asks for by their name
func ModulesHere(known string, first []string) ([]project.Installed, int) {
	names := modulesNamed(first)
	kept := map[string][]project.Provided{}
	if said, err := os.ReadFile(known); err == nil {
		_ = json.Unmarshal(said, &kept)
	}
	looked := false
	var out []project.Installed
	for _, name := range names {
		if len(providersNamed(name)) == 0 {
			continue
		}
		key := keptAs(first, name)
		p, ok := kept[key]
		if !ok {
			p, looked = provided(name, loading(first, name)), true
			kept[key] = p
		}
		out = append(out, project.Installed{Kind: "Module", Name: name, Provides: asWritten(p)})
	}
	if looked {
		_ = kit.WriteWholeJSON(known, kept)
	}
	return out, len(names) - len(out)
}

// modulesLook: what errand knows of the modules of a cluster, by generation: a store looks at them again when it changes ( 2: the
// modules that carry a Python )
const modulesLook = "2"

// ModulesDue: whether the modules are to be looked at, by what `mark` says of the last look
func ModulesDue(mark string) bool {
	said, err := os.ReadFile(mark)
	return err != nil || strings.TrimSpace(string(said)) != modulesLook
}

// ModulesLooked: the look, said in `mark`
func ModulesLooked(mark string) { _ = os.WriteFile(mark, []byte(modulesLook+"\n"), 0o644) }

// keptAs: what a module provides is kept under: its name, after those loaded before it ( the same module may provide otherwise
// after others )
func keptAs(first []string, module string) string {
	return strings.Join(append(slices.Clone(first), module), " ")
}

// loading: the line that loads modules, the first ones first, and says nothing; "" for none
func loading(first []string, modules ...string) string {
	all := append(slices.Clone(first), modules...)
	if len(all) == 0 {
		return ""
	}
	return "module load " + layer.ShellWords(all) + " >/dev/null 2>&1"
}

// provider: what a module of a cluster may provide: what such modules are named, and how what one provides is found, loaded
type provider struct {
	names []string                                   // `cuda`; `pytorch-*` for every name that starts so
	look  func(load string) (project.Provided, bool) // `load`: the line that loads it ( `loading` )
}

// named: whether a module of that name, before its first `/`, may provide it
func (p provider) named(base string) bool {
	base = strings.ToLower(base)
	return slices.ContainsFunc(p.names, func(n string) bool {
		prefix, starred := strings.CutSuffix(n, "*")
		return base == n || starred && strings.HasPrefix(base, prefix)
	})
}

// providers: those errand knows: CUDA, the languages with tools of their own that say their modules ( Julia, Rust ), the compilers,
// Python and the packages it comes with ( pythonsurvey.go )
func providers() []provider {
	out := []provider{asked("Cuda", []string{"cuda"}, []string{"nvcc", "--version"}), {pythonModules, pythonInModule}}
	var names []string
	for name, t := range project.Languages() {
		if len(t.Modules) > 0 && len(t.Finds) > 0 {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		t := project.Languages()[name]
		out = append(out, asked(name, t.Modules, t.Finds))
	}
	for _, f := range families {
		out = append(out, provider{familyModules[f.name], func(load string) (project.Provided, bool) { return compilerInModule(load, f) }})
	}
	return out
}

// familyModules: what the modules of a family of compilers are called
var familyModules = map[string][]string{"gcc": {"gcc", "gnu"}, "clang": {"llvm", "clang"}}

// asked: a provider whose program says its version
func asked(tool string, names, finds []string) provider {
	return provider{names, func(load string) (project.Provided, bool) {
		v := loaded(load, finds)
		return project.Provided{Tool: tool, Version: v}, v != ""
	}}
}

// providersNamed: those a module may provide by its name, `cuda/12.8.0`
func providersNamed(module string) []provider {
	base, _, _ := strings.Cut(module, "/")
	var out []provider
	for _, p := range providers() {
		if p.named(base) {
			out = append(out, p)
		}
	}
	return out
}

// provided: what a module provides, loaded by `load` and its programs asked; empty for one that leads nowhere
func provided(module, load string) []project.Provided {
	out := []project.Provided{}
	for _, p := range providersNamed(module) {
		if got, ok := p.look(load); ok {
			out = append(out, got)
		}
	}
	return out
}

// loaded: the version a program says, with a module loaded by `load`; "" where it is not there
func loaded(load string, finds []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	line := load + " && exec " + layer.ShellWords(finds)
	out, err := exec.CommandContext(ctx, "bash", "-lc", line).Output()
	if err != nil {
		return ""
	}
	return layer.VersionIn(string(out))
}

// modulesNamed: the modules this machine offers, as `module -t avail` says them once `first` are loaded; none where there is no
// `module`, or `first` cannot be loaded
func modulesNamed(first []string) []string {
	if !hasModules() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bash", "-lc", availLine(first)).Output()
	if err != nil {
		return nil
	}
	return modulesIn(string(out))
}

// availLine: what lists the modules there are once `first` are loaded
func availLine(first []string) string {
	if len(first) == 0 {
		return "module -t avail 2>&1"
	}
	return loading(first) + " && module -t avail 2>&1"
}

// hasModules: whether a system of modules is installed
func hasModules() bool {
	if os.Getenv("MODULESHOME") != "" || os.Getenv("LMOD_CMD") != "" {
		return true
	}
	for _, p := range []string{"/usr/share/lmod", "/usr/share/modules"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	// what a login shell reads to have `module`: `modules.sh`, `lmod.sh`, Jean Zay's `z_modules.sh`
	for _, pattern := range []string{"/etc/profile.d/*modules*.sh", "/etc/profile.d/*lmod*.sh"} {
		if found, _ := filepath.Glob(pattern); len(found) > 0 {
			return true
		}
	}
	return false
}

// those of the system of modules itself, which give nothing
var ofModules = map[string]bool{"dot": true, "module-git": true, "module-info": true, "modules": true, "null": true, "use.own": true}

// modulesIn: the names `module -t avail` writes, one a line under the directories they are in
func modulesIn(said string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(said, "\n") {
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), "<L>"))
		if i := strings.IndexByte(name, '('); i > 0 && strings.HasSuffix(name, ")") { // `(default)`, `(D)`, its aliases `(8.3.1:8.4.1)`
			name = strings.TrimSpace(name[:i])
		}
		if name == "" || strings.HasSuffix(name, ":") || strings.HasSuffix(name, "/") || strings.ContainsAny(name, " \t") || ofModules[name] || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}
