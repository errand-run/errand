package project

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The files of what is declared ( ADR 0055 ): one per directory, `errand-conf.py`, which speaks for all that is under it --
// the user's, in `~/.errand`, for every project. `errand.project( … )` in it says that its directory is a project; a
// `pyproject.toml` or the like says it too.

const ConfFile = "errand-conf.py"

// UserDir: where the user's own file is: `$ERRAND_CONFIG_DIR`, else `~/.errand`
func UserDir(environ []string) string {
	if d := lookup(environ, "ERRAND_CONFIG_DIR"); d != "" {
		return expandPath(d)
	}
	home := lookup(environ, "HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".errand")
}

// confDirs: the directories whose files are read for the project at `root`, in order: the user's, then those above it, the
// farthest first, then its own -- the nearest says last, and wins
func confDirs(root string, environ []string) []string {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	user := UserDir(environ)
	if r, err := filepath.EvalSymlinks(user); err == nil {
		user = r
	}
	var up []string
	for d := root; ; d = filepath.Dir(d) {
		if d != user {
			up = append(up, d)
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	out := []string{user}
	for i := len(up) - 1; i >= 0; i-- {
		out = append(out, up[i])
	}
	return out
}

// ConfFiles: those there are
func ConfFiles(root string, environ []string) []string {
	var out []string
	for _, d := range confDirs(root, environ) {
		if p := filepath.Join(d, ConfFile); isFile(p) {
			out = append(out, p)
		}
	}
	return out
}

var projectCall = regexp.MustCompile(`(?m)^errand\.project\s*\(`)

// SaysProject: whether a directory's own file says it is a project -- read as text: finding a root starts no Python. The
// call is at the start of a line, which errand's Python holds it to.
func SaysProject(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, ConfFile))
	return err == nil && projectCall.Match(data)
}

// IsProject: whether a directory is one, by its errand-conf.py or by what says its environment. A `requirements.txt` alone is
// not enough: there is one in many a directory of a project.
func IsProject(dir string) bool {
	if SaysProject(dir) {
		return true
	}
	m, ok := manifestIn(dir)
	return ok && m.File != "requirements.txt"
}

var usesErrand = regexp.MustCompile(`(?m)^\s*(import\s+errand\b|from\s+errand\b)`)

// formerFiles: the files of before ADR 0055, which are not read any more
func formerFiles(root string, environ []string) []string {
	dirs := confDirs(root, environ)
	home := lookup(environ, "HOME")
	if x := lookup(environ, "XDG_CONFIG_HOME"); x != "" {
		dirs = append(dirs, filepath.Join(x, "errand"))
	} else if home != "" {
		dirs = append(dirs, filepath.Join(home, ".config", "errand"))
	}
	var out []string
	for _, d := range dirs {
		found, _ := filepath.Glob(filepath.Join(d, "errand-*.py"))
		for _, p := range found {
			name := filepath.Base(p)
			if name == ConfFile {
				continue
			}
			data, err := os.ReadFile(p)
			if err == nil && (name == "errand-vars.py" || usesErrand.Match(data)) {
				out = append(out, p)
			}
		}
	}
	return out
}

// refuseFormer: what to do with them, said
func refuseFormer(root string, environ []string) error {
	found := formerFiles(root, environ)
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf("these files are not read any more ( ADR 0055 ):\n  %s\n"+
		"a directory has one file, `%s`, which speaks for all that is under it: put what they say in it. `errand.project( … )` there says "+
		"that the directory is a project, with what `errand.configure`, `errand.default_env` and `errand.default_run` said; what is true of "+
		"this machine only goes in %s", strings.Join(found, "\n  "), ConfFile, filepath.Join(UserDir(environ), ConfFile))
}

// Own: whether an environment is the project's, declared in its own file
func (e Env) Own() bool { return e.Above == "" && e.From == "" && !e.Provided }

// Elsewhere: why an environment does not run from the project at `root`, nil when it does
func (e Env) Elsewhere(name string) error {
	if e.Bound == "" {
		return nil
	}
	return fmt.Errorf("the environment %s names files of %s ( %s ), where it is declared: run it from there", name, e.Above, e.Bound)
}

// ByTags: the environments a choice by tags is made among: the project's own when it declares some -- those declared above
// it are then there by their names --, else all of them
func (d *Document) ByTags(name string) bool {
	for _, e := range d.Envs {
		if e.Own() {
			return d.Envs[name].Own()
		}
	}
	return true
}
