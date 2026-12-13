package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/project"
)

// A position a run printed is a link on a terminal when its file is one of the project here ( ADR 0051 ): relative
// paths are read from where the command was typed, as the run reads them from where it started. The link opens VS Code,
// unless `$CHAN_LINK`, chan's own variable, says another address.
func linkFiles(r interface {
	LinkFiles(cwd, link string, here func(string) bool)
}, cwd string) {
	link := os.Getenv("CHAN_LINK")
	if link == "" {
		link = "vscode://file{abs}:{line}:{col}"
	}
	root, _ := project.FindRoot(cwd)
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	r.LinkFiles(cwd, link, func(p string) bool { return isOfProject(root, cwd, p) })
}

// isOfProject: `p`, read from `cwd`, is a file under `root`
func isOfProject(root, cwd, p string) bool {
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil || !strings.HasPrefix(real, strings.TrimRight(root, string(filepath.Separator))+string(filepath.Separator)) {
		return false
	}
	st, err := os.Stat(real)
	return err == nil && st.Mode().IsRegular()
}
