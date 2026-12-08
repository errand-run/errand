package project

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// What errand writes for a project here is in the store, by project ( ADR 0050 ), never in the tree of its sources:
//
//	<store>/<instance>/projects/<key>/root     the project's root, as a line: what the key stands for
//	<store>/<instance>/projects/<key>/runs/    its runs
//	<store>/<instance>/projects/<key>/state/   snapshots, what a push knows, …
//	<store>/<instance>/projects/<key>/caches/  the libraries' caches, the builds here

// ProjectKey: the name of a project in a store -- its root from the home, its directories joined by `--` ( `Projects`,
// `Projects--errand` ); outside the home, from `/` ( `-tmp--x` ). One directory, never one inside another's.
func ProjectKey(root string) string {
	root = filepath.Clean(root)
	rel := ""
	if home, err := os.UserHomeDir(); err == nil {
		if r, err := filepath.Rel(home, root); err == nil && filepath.IsLocal(r) {
			rel = r
		}
	}
	if rel == "" {
		rel = "-" + strings.TrimLeft(filepath.ToSlash(root), "/")
	}
	key := strings.ReplaceAll(filepath.ToSlash(rel), "/", "--")
	if key == "" || key == "." {
		key = "-home"
	}
	return strings.ReplaceAll(key, ":", "_")
}

// OutputsOf: where errand writes for the project at `root`, in the store `store` ( an instance's directory )
func OutputsOf(store, root string) string {
	return filepath.Join(store, "projects", ProjectKey(root))
}

// MarkOutputs: the project's root written beside what errand writes for it, so that a run found in a store leads back to
// its project
func MarkOutputs(outputs, root string) {
	at := filepath.Join(outputs, "root")
	if b, err := os.ReadFile(at); err == nil && strings.TrimSpace(string(b)) == root {
		return
	}
	if os.MkdirAll(outputs, 0o755) == nil {
		_ = os.WriteFile(at, []byte(root+"\n"), 0o644)
	}
}

var inStore = regexp.MustCompile(`/projects/[^/]+/runs/`)

// AsideLeaf: where a run errand makes for itself ( a listing ) is filed, in what errand writes for its project
func AsideLeaf(outputs, name string) string { return filepath.Join(outputs, "state", "aside", name) }

// IsAside: a run errand made for itself -- read by whoever asked for it, and gone: no part of the project's runs, nor
// of the history ( one made elsewhere comes back here like any run )
func IsAside(leaf string) bool {
	return strings.Contains(filepath.ToSlash(leaf), "/state/aside/")
}

// RunsSplit: a run's directory cut where its tree of runs starts -- what is before ( the project's outputs ) and the run
// from there. In a store ( `…/projects/<key>/runs/…` ) or, for runs of before ADR 0050, in `errand-outputs/runs/`.
func RunsSplit(leaf string) (outputs, rel string, ok bool) {
	slashed := filepath.ToSlash(leaf)
	if loc := inStore.FindStringIndex(slashed); loc != nil {
		return filepath.FromSlash(slashed[:loc[1]-len("/runs/")]), slashed[loc[1]:], true
	}
	if i := strings.LastIndex(slashed, "/errand-outputs/runs/"); i >= 0 {
		return filepath.FromSlash(slashed[:i+len("/errand-outputs")]), slashed[i+len("/errand-outputs/runs/"):], true
	}
	return "", "", false
}

// ProjectOfRun: the project a run here belongs to, from its directory -- the root its outputs name, or, before ADR 0050,
// the directory that holds `errand-outputs`
func ProjectOfRun(leaf string) (string, bool) {
	outputs, _, ok := RunsSplit(leaf)
	if !ok {
		return "", false
	}
	if filepath.Base(outputs) == "errand-outputs" {
		return filepath.Dir(outputs), true
	}
	b, err := os.ReadFile(filepath.Join(outputs, "root"))
	if err != nil || strings.TrimSpace(string(b)) == "" {
		return "", false
	}
	return strings.TrimSpace(string(b)), true
}

// expandPath: `~` and `$NAME` of a declared path, as this machine reads them
func expandPath(p string) string {
	p = os.ExpandEnv(strings.TrimSpace(p))
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[1:])
		}
	}
	return filepath.Clean(p)
}
