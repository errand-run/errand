package project

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// The environment a project's own files say ( ADR 0054 ): where nobody declared one, the nearest `uv.lock`, `environment.yml`,
// `pyproject.toml`, `Project.toml`, `Cargo.toml` or `requirements.txt` above the directory a command is typed in.

// Manifest: a file that says what a project needs, and its directory
type Manifest struct{ Dir, File string }

// manifestFiles: in a directory that has several, the first is the one
var manifestFiles = []string{"uv.lock", "environment.yml", "environment.yaml", "pyproject.toml", "Project.toml", "Cargo.toml", "requirements.txt"}

// languageOf: the module whose files these are ( ADR 0057 )
var languageOf = map[string]string{"Project.toml": "Julia", "Cargo.toml": "Rust"}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// manifestIn: what says the environment of the project in a directory
func manifestIn(dir string) (Manifest, bool) {
	if py, err := ReadPyproject(filepath.Join(dir, "pyproject.toml")); err == nil && py.Env != "" {
		return Manifest{dir, "pyproject.toml"}, true // ( it says which, whatever is beside it )
	}
	for _, f := range manifestFiles {
		at := filepath.Join(dir, f)
		if !isFile(at) || f == "uv.lock" && !isFile(filepath.Join(dir, "pyproject.toml")) {
			continue
		}
		if f == "pyproject.toml" { // one that only configures tools says nothing of what the project needs
			if py, err := ReadPyproject(at); err != nil || py.Name == "" {
				continue
			}
		}
		return Manifest{dir, f}, true
	}
	return Manifest{}, false
}

// ManifestAbove: the nearest one from `start` up, as far as `top`; unsaid, short of the user's home directory, where a
// file left there is nobody's project. A `requirements.txt` only where no other is above it: there is one in many a
// directory of a project ( its docs' )
func ManifestAbove(start, top string) (Manifest, bool) {
	home := lookup(nil, "HOME")
	var listed *Manifest
	for d := start; ; d = filepath.Dir(d) {
		if top == "" && (d == home || d == filepath.Dir(d)) {
			break
		}
		if m, ok := manifestIn(d); ok && m.File != "requirements.txt" {
			return m, true
		} else if ok && listed == nil {
			listed = &m
		}
		if d == top || d == filepath.Dir(d) {
			break
		}
	}
	if listed != nil {
		return *listed, true
	}
	return Manifest{}, false
}

// Deduce: the environment the project's own files say, for a command typed in `cwd`, added to those declared under the name
// of its directory. It is the default, unless the project's errand-conf.py declares environments or names one: what is
// written for it wins. One declared above is there by its name.
func (d *Document) Deduce(cwd string) error {
	start, err := filepath.Abs(cwd)
	if err != nil || !within(d.Root, start) {
		start = d.Root
	}
	m, ok := ManifestAbove(start, d.Root)
	if !ok {
		return nil
	}
	if py, err := ReadPyproject(filepath.Join(m.Dir, "pyproject.toml")); err == nil && py.Env != "" {
		if _, _, err := d.Env(py.Env); err != nil {
			return fmt.Errorf("%s, [tool.errand] env: %v", filepath.Join(m.Dir, "pyproject.toml"), err)
		}
		if d.DefaultEnv == "" {
			d.DefaultEnv = py.Env
		}
		return nil
	}
	if d.DefaultEnv != "" {
		return nil
	}
	rel, err := filepath.Rel(d.Root, m.Dir)
	if err != nil {
		return err
	}
	sub := filepath.ToSlash(rel)
	name := BuildName(filepath.Base(m.Dir))
	if name == "local" {
		name = "local-project"
	}
	e, err := deduced(name, sub, m)
	if err != nil {
		return err
	}
	if d.Envs == nil {
		d.Envs = map[string]Env{}
	}
	d.Envs[name] = e
	if d.bare != nil {
		d.bare[name] = e
	}
	d.DefaultEnv = name
	return nil
}

func within(root, at string) bool {
	rel, err := filepath.Rel(root, at)
	return err == nil && filepath.IsLocal(rel)
}

// deduced: the environment a manifest says, `sub` being its directory from the root
func deduced(name, sub string, m Manifest) (Env, error) {
	e := Env{From: path.Join(sub, m.File)}
	if language, ok := languageOf[m.File]; ok {
		t := Languages()[language]
		t.Project = sub
		e.Asks = &Asks{Tools: []Tool{t}}
		return e, nil
	}
	switch m.File {
	case "environment.yml", "environment.yaml":
		c, err := readCondaEnv(filepath.Join(m.Dir, m.File))
		if err != nil {
			return e, err
		}
		l := Layer{"type": "Micromamba", "name": name, "project": sub, "packages": anys(c.packages)}
		if len(c.channels) > 0 {
			l["channels"] = anys(c.channels)
		}
		if len(c.pip) > 0 {
			l["pip"] = anys(c.pip)
		}
		if len(c.develop) > 0 {
			var dev []string
			for _, p := range c.develop {
				dev = append(dev, path.Join(sub, p))
			}
			l["develop"] = anys(dev)
		}
		if c.requirements != "" {
			l["requirements"] = path.Join(sub, c.requirements)
		}
		e.Stack = []Layer{l}
		if len(c.variables) > 0 {
			values := map[string]any{}
			for k, v := range c.variables {
				values[k] = v
			}
			e.Stack = append(e.Stack, Layer{"type": "Vars", "values": values})
		}
	case "requirements.txt":
		e.Stack = []Layer{{"type": "Uv", "name": name, "project": sub, "requirements": path.Join(sub, m.File)}}
	default:
		e.Stack = []Layer{{"type": "Uv", "name": name, "project": sub}}
	}
	return e, nil
}

func anys(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

// condaEnv: what an `environment.yml` says
type condaEnv struct {
	channels, packages, pip, develop []string
	requirements                     string
	variables                        map[string]string
}

// readCondaEnv: an `environment.yml` -- the lists conda writes there, not a whole YAML; what is not read is refused, with its line
func readCondaEnv(at string) (condaEnv, error) {
	c := condaEnv{variables: map[string]string{}}
	data, err := os.ReadFile(at)
	if err != nil {
		return c, err
	}
	key, pipAt := "", -1 // the list one is in; where the items of `pip:` are, -1 out of it
	for n, line := range strings.Split(strings.TrimPrefix(string(data), "\xef\xbb\xbf"), "\n") {
		refuse := func(why string) (condaEnv, error) {
			return c, fmt.Errorf("%s:%d: %s ( `%s` ): declare this environment in an errand-conf.py, or run on this machine as it is with `--env local`", at, n+1, why, strings.TrimSpace(line))
		}
		text := yamlLine(line)
		item := strings.TrimSpace(text)
		if item == "" || item == "---" {
			continue
		}
		indent := len(text) - len(strings.TrimLeft(text, " \t"))
		isItem := item == "-" || strings.HasPrefix(item, "- ")
		if indent == 0 && !isItem { // `key:`, `key: value`, `key: [ a, b ]`
			k, v, ok := strings.Cut(item, ":")
			if !ok {
				return refuse("not a key")
			}
			key, pipAt = strings.TrimSpace(k), -1
			v = strings.TrimSpace(v)
			if v == "" || key == "name" || key == "prefix" {
				continue
			}
			if !strings.HasPrefix(v, "[") || !strings.HasSuffix(v, "]") {
				return refuse("not a list errand reads")
			}
			for _, x := range strings.Split(strings.Trim(v, "[]"), ",") {
				if x = unquoted(x); x == "" {
					continue
				}
				switch key {
				case "channels":
					c.channels = append(c.channels, x)
				case "dependencies":
					c.packages = append(c.packages, x)
				}
			}
			continue
		}
		if key == "variables" {
			k, v, ok := strings.Cut(item, ":")
			if !ok || isItem {
				return refuse("not a variable")
			}
			c.variables[unquoted(k)] = unquoted(v)
			continue
		}
		if !isItem {
			return refuse("not an item of a list")
		}
		item = unquoted(strings.TrimPrefix(item, "-"))
		if pipAt >= 0 && indent <= pipAt {
			pipAt = -1
		}
		switch {
		case key == "channels":
			if item != "nodefaults" {
				c.channels = append(c.channels, item)
			}
		case key == "dependencies" && pipAt >= 0:
			switch {
			case strings.HasPrefix(item, "-e ") || strings.HasPrefix(item, "--editable "):
				_, p, _ := strings.Cut(item, " ")
				c.develop = append(c.develop, strings.TrimSpace(p))
			case item == "." || strings.HasPrefix(item, "./") || strings.HasPrefix(item, "../"):
				c.develop = append(c.develop, item)
			case strings.HasPrefix(item, "-r ") || strings.HasPrefix(item, "--requirement "):
				if c.requirements != "" {
					return refuse("a second file of requirements")
				}
				_, p, _ := strings.Cut(item, " ")
				c.requirements = strings.TrimSpace(p)
			default:
				c.pip = append(c.pip, item)
			}
		case key == "dependencies" && strings.TrimSpace(item) == "pip:":
			pipAt = indent
		case key == "dependencies":
			if item != "pip" { // ( errand puts it there )
				c.packages = append(c.packages, item)
			}
		}
	}
	sort.Strings(c.packages)
	return c, nil
}

// yamlLine: a line without its comment ( a `#` at its start or after a space, outside quotes )
func yamlLine(line string) string {
	line = strings.TrimRight(line, " \t\r")
	in := byte(0)
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case in != 0:
			if c == in {
				in = 0
			}
		case c == '"' || c == '\'':
			in = c
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return strings.TrimRight(line[:i], " \t")
		}
	}
	return line
}

func unquoted(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
