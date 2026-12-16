package project

import (
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Pyproject: as much of a `pyproject.toml` as says what a package needs
type Pyproject struct {
	Name     string
	Requires string // the Pythons it runs on, `requires-python`
	Deps     []string
	Extras   map[string][]string // by their normalised names
	Build    []string
	Dynamic  []string
	Package  bool                // it has a build system: it can be installed
	Groups   map[string][]string // `[dependency-groups]`, the groups one includes written in
	Env      string              // `[tool.errand]`, `env = "…"`: the environment its work runs in ( ADR 0054 )
}

var tomlString = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|'([^']*)'`)

var tomlInclude = regexp.MustCompile(`\{\s*include-group\s*=\s*["']([^"']+)["']\s*\}`)

var notNameChar = regexp.MustCompile(`[-_.]+`)

// NormalName: a distribution's name as PEP 503 compares them
func NormalName(n string) string {
	return notNameChar.ReplaceAllString(strings.ToLower(strings.TrimSpace(n)), "-")
}

// what a project calls the dependencies of its own tests and of whoever works on it
var working = []string{"dev", "test", "tests"}

// Working: the extras and the groups of the project that are for whoever works on it
func (p Pyproject) Working() (extras, groups []string) {
	for _, w := range working {
		if _, ok := p.Extras[w]; ok {
			extras = append(extras, w)
		}
		if _, ok := p.Groups[w]; ok {
			groups = append(groups, w)
		}
	}
	return extras, groups
}

// ToWorkOnIt: what must be there to run the project and its tests, and to install it `-e` when it is a package
func (p Pyproject) ToWorkOnIt() []string {
	var out []string
	done := map[string]bool{}
	var add func(reqs []string)
	extra := func(name string) {
		if name = NormalName(name); !done[name] {
			done[name] = true
			add(p.Extras[name])
		}
	}
	add = func(reqs []string) {
		for _, r := range reqs {
			if m := ownExtras.FindStringSubmatch(r); m != nil && NormalName(m[1]) == NormalName(p.Name) { // `dev = [ "me[test]" ]`
				for _, e := range strings.Split(m[2], ",") {
					extra(e)
				}
				continue
			}
			out = append(out, r)
		}
	}
	add(p.Deps)
	extras, groups := p.Working()
	for _, e := range extras {
		extra(e)
	}
	for _, g := range groups {
		add(p.Groups[g])
	}
	if p.Package {
		add(p.Build)
	}
	return out
}

var ownExtras = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*\[([^\]]*)\]`)

// DynamicNeeds: the dependencies only its build says, "" when the file says them all
func (p Pyproject) DynamicNeeds() string {
	for _, d := range p.Dynamic {
		if d == "dependencies" || d == "optional-dependencies" {
			return d
		}
	}
	return ""
}

// ReadPyproject: a reading of the few keys that say what a package needs, strings and arrays of strings, not a whole TOML
func ReadPyproject(path string) (Pyproject, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Pyproject{}, err
	}
	out := Pyproject{Extras: map[string][]string{}, Groups: map[string][]string{}}
	includes := map[string][]string{}
	lines := strings.Split(string(data), "\n")
	table := ""
	for i := 0; i < len(lines); i++ {
		line := stripComment(lines[i])
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && !strings.Contains(trimmed, "=") {
			table = strings.Trim(trimmed, "[] ")
			out.Package = out.Package || table == "build-system"
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(line[:eq]), `"'`)
		value := line[eq+1:]
		for depth(value) > 0 && i+1 < len(lines) { // an array over several lines
			i++
			value += "\n" + stripComment(lines[i])
		}
		var included []string
		if table == "dependency-groups" { // `{ include-group = "test" }`: the group of that name, with this one
			for _, m := range tomlInclude.FindAllStringSubmatch(value, -1) {
				included = append(included, NormalName(m[1]))
			}
			value = tomlInclude.ReplaceAllString(value, "")
		}
		var strs []string
		for _, m := range tomlString.FindAllStringSubmatch(value, -1) {
			if m[1] != "" || strings.HasPrefix(m[0], `"`) {
				s, err := strconv.Unquote(`"` + m[1] + `"`)
				if err != nil {
					s = m[1]
				}
				strs = append(strs, s)
			} else {
				strs = append(strs, m[2])
			}
		}
		switch {
		case table == "project" && key == "name" && len(strs) > 0:
			out.Name = strs[0]
		case table == "project" && key == "dependencies":
			out.Deps = strs
		case table == "project" && key == "dynamic":
			out.Dynamic = strs
		case table == "project.optional-dependencies":
			out.Extras[NormalName(key)] = strs
		case table == "project" && key == "requires-python" && len(strs) > 0:
			out.Requires = strs[0]
		case table == "dependency-groups":
			out.Groups[NormalName(key)], includes[NormalName(key)] = strs, included
		case table == "tool.errand" && key == "env" && len(strs) > 0:
			out.Env = strs[0]
		case table == "build-system" && key == "requires":
			out.Build = strs
		}
	}
	whole := map[string][]string{}
	for g := range out.Groups {
		whole[g] = withIncluded(g, out.Groups, includes, map[string]bool{})
	}
	out.Groups = whole
	return out, nil
}

func withIncluded(g string, groups, includes map[string][]string, seen map[string]bool) []string {
	if seen[g] {
		return nil
	}
	seen[g] = true
	out := append([]string{}, groups[g]...)
	for _, i := range includes[g] {
		out = append(out, withIncluded(i, groups, includes, seen)...)
	}
	return out
}

// stripComment: a line without what follows a `#` outside a string
func stripComment(line string) string {
	in := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case in != 0 && c == '\\' && in == '"':
			i++
		case in != 0 && c == in:
			in = 0
		case in == 0 && (c == '"' || c == '\''):
			in = c
		case in == 0 && c == '#':
			return line[:i]
		}
	}
	return line
}

// depth: how many brackets are left open, outside strings
func depth(s string) int {
	n, in := 0, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case in != 0 && c == '\\' && in == '"':
			i++
		case in != 0 && c == in:
			in = 0
		case in == 0 && (c == '"' || c == '\''):
			in = c
		case in == 0 && (c == '[' || c == '{'):
			n++
		case in == 0 && (c == ']' || c == '}'):
			n--
		}
	}
	return n
}
