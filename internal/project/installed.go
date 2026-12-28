package project

import (
	"fmt"
	"strings"
)

// Installed: something installed on a machine that errand makes use of, as it is written among the machine's tools ( ADR 0057 ):
// `errand.Apptainer( path = "/usr/bin/apptainer", version = "1.4.1", build = "fakeroot" )`. errand writes what it sees between its
// marks; what one writes outside them wins.
type Installed struct {
	Kind    string `json:"kind"`              // Apptainer, Singularity, Qemu, Compiler, Apt, Dnf, Brew, Module
	Name    string `json:"name,omitempty"`    // of a module: gcc/14.2.0; of a compiler, its program: g++
	Path    string `json:"path,omitempty"`    // where its program is
	Version string `json:"version,omitempty"` // as its program says it
	Build   string `json:"build,omitempty"`   // how apptainer builds an image there: fakeroot, sudo, none
	Cpp     int    `json:"cpp,omitempty"`     // of a compiler: the newest norm of C++ it accepts
	C       int    `json:"c,omitempty"`       // the newest of C, by the compiler of its family beside it; 0: none there
	// of a module: what errand found it provides, loaded; nil: nothing errand knows by its name
	Provides []Provided `json:"provides"`
}

// Builds: how apptainer builds images there
const (
	BuildsFakeroot = "fakeroot" // as one's own user, mapped to root in a namespace of its own
	BuildsSudo     = "sudo"     // as root, through `sudo` without a password: only where one says so, errand never tries
	BuildsNone     = "none"     // not at all
)

// Declared: as it is written in an `errand-conf.py`
func (i Installed) Declared() string {
	var args []string
	if i.Name != "" {
		args = append(args, fmt.Sprintf("%q", i.Name))
	}
	for _, kw := range [][2]string{{"path", i.Path}, {"version", i.Version}, {"build", i.Build}} {
		if kw[1] != "" {
			args = append(args, fmt.Sprintf("%s = %q", kw[0], kw[1]))
		}
	}
	args = append(args, norms(i.Cpp, i.C)...)
	if i.Provides != nil {
		args = append(args, "provides = "+DeclaredProvided(i.Provides))
	}
	if len(args) == 0 {
		return "errand." + i.Kind + "()"
	}
	return "errand." + i.Kind + "( " + strings.Join(args, ", ") + " )"
}

// norms: `cpp = 23, c = 17`, those known
func norms(cpp, c int) []string {
	var out []string
	if cpp > 0 {
		out = append(out, fmt.Sprintf("cpp = %d", cpp))
	}
	if c > 0 {
		out = append(out, fmt.Sprintf("c = %d", c))
	}
	return out
}

// DeclaredProvided: what a module provides, as it is written: `[ errand.Cuda( "12.8" ) ]`
func DeclaredProvided(all []Provided) string {
	if len(all) == 0 {
		return "[ ]"
	}
	parts := make([]string, len(all))
	for i, p := range all {
		parts[i] = p.Declared()
	}
	return "[ " + strings.Join(parts, ", ") + " ]"
}

// DeclaredAll: a list of them, as it is written
func DeclaredAll(all []Installed) string {
	if len(all) == 0 {
		return "[ ]"
	}
	parts := make([]string, len(all))
	for i, t := range all {
		parts[i] = t.Declared()
	}
	return "[ " + strings.Join(parts, ", ") + " ]"
}
