package command

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/means"
	"github.com/errand-run/errand/internal/project"
)

// Commit: the commit sources are taken at -- the one this place took before ( or the lock ), else the newest of the branch or the
// tag, asked of the repository here and kept. A command that only looks asks nobody.
func (b toolbox) Commit(s project.Source) (string, error) {
	key := means.GitKey(s)
	if kept, ok := b.Locked(key); ok && kept.Version != "" {
		return kept.Version, nil
	}
	if b.looks {
		return "", nil
	}
	commit, err := newestCommit(s)
	if err != nil {
		return "", err
	}
	b.Keep(key, layer.LockedTool{Version: commit})
	return commit, nil
}

// newestCommit: what a repository says its branch, its tag, or its own branch is at now
func newestCommit(s project.Source) (string, error) {
	refs := []string{"HEAD"}
	switch {
	case s.Tag != "":
		refs = []string{"refs/tags/" + s.Tag + "^{}", "refs/tags/" + s.Tag} // ( an annotated tag: the commit it points to first )
	case s.Branch != "":
		refs = []string{"refs/heads/" + s.Branch}
	}
	cmd := exec.Command("git", append([]string{"ls-remote", s.Git}, refs...)...)
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: git ls-remote: %s", s.Git, kit.EndOf(strings.TrimSpace(string(out)), 300))
	}
	said := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			said[f[1]] = f[0]
		}
	}
	for _, r := range refs {
		if c := said[r]; c != "" {
			return c, nil
		}
	}
	return "", fmt.Errorf("%s has no %s", s.Git, strings.TrimPrefix(strings.TrimSuffix(refs[len(refs)-1], "^{}"), "refs/"))
}
