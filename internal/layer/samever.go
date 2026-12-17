package layer

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// Versions: those a project's lock has already for an environment, from another place or from before its declaration
// changed. A new resolution keeps them wherever it can, so that a program runs on the same packages everywhere ( ADR 0057 )
type Versions struct {
	Python string            // `3.13.18`
	Pip    []string          // `name==version`, with its marker
	conda  map[string]string // name -> version
}

// VersionsOf: those the lock has under an environment's name, whoever installed it; of two, the one resolved last
func (l *Lock) VersionsOf(name string) Versions {
	var all []Resolution
	for _, e := range l.Envs {
		if ownName(e.Name) == ownName(name) {
			all = append(all, e.Resolutions...)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if a, b := all[i].Resolved, all[j].Resolved; a != b {
			return a > b
		}
		return all[i].ID < all[j].ID
	})
	out := Versions{conda: map[string]string{}}
	pinned := map[string]bool{}
	for _, r := range all {
		if out.Python == "" {
			out.Python = r.Python
		}
		for _, p := range r.Pip {
			if n := normalName(requirementName(p.Pin)); !pinned[n] {
				pinned[n] = true
				out.Pip = append(out.Pip, p.Pin)
			}
		}
		for _, url := range r.Conda {
			if n, v := condaVersion(url); n != "" && out.conda[n] == "" {
				out.conda[n] = v
			}
		}
	}
	if v := out.conda["python"]; out.Python == "" {
		out.Python = v
	} else if v == "" {
		out.conda["python"] = out.Python
	}
	return out
}

// Of: the version of a package of conda's
func (v Versions) Of(pkg string) string { return v.conda[pkg] }

// ownName: `uv:torch` -> `torch`
func ownName(label string) string {
	_, name, ok := strings.Cut(label, ":")
	if !ok {
		return label
	}
	return name
}

// condaVersion: `https://…/numpy-2.1.3-py312h….conda#sha256:…` -> `numpy`, `2.1.3`
func condaVersion(url string) (string, string) {
	file, _, _ := strings.Cut(url, "#")
	parts := strings.Split(path.Base(file), "-")
	if len(parts) < 3 {
		return "", ""
	}
	return strings.Join(parts[:len(parts)-2], "-"), parts[len(parts)-2]
}

// PythonFor: the interpreter to ask for: the one kept, where it is one of those that are asked
func (k Versions) PythonFor(asked string) string {
	if k.Python != "" && (asked == "" || versionMatches(k.Python, asked)) {
		return k.Python
	}
	return asked
}

var plainSpec = regexp.MustCompile(`^([A-Za-z0-9_.\-]+)(?:=([0-9][A-Za-z0-9_.]*))?$`)

// CondaFor: the conda packages to ask for, each at the version kept -- those said by a name, or with the start of a version
func (k Versions) CondaFor(asked []string) ([]string, bool) {
	out, some := make([]string, len(asked)), false
	for i, spec := range asked {
		out[i] = spec
		m := plainSpec.FindStringSubmatch(spec)
		if m == nil {
			continue
		}
		if v := k.conda[m[1]]; v != "" && v != m[2] && (m[2] == "" || versionMatches(v, m[2])) {
			out[i], some = m[1]+"=="+v, true
		}
	}
	return out, some
}
