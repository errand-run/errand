// Sources in a git repository, fetched as a file ( ADR 0057 ): `git+https://host/repo.git#commit=SHA&submodules=1` is an archive of
// the files of that commit, its submodules' included, without `.git` -- made by whoever has a way to the repository, carried and kept
// as any download is, so that a machine without internet gets it relayed, and none keeps a repository's thousands of files.

package download

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/kit"
)

// GitSource: what a `git+` address says
type GitSource struct {
	URL        string // the repository, as git reads it
	Commit     string
	Submodules bool
}

// IsGit: whether an address is one of a git repository
func IsGit(raw string) bool { return strings.HasPrefix(raw, "git+") }

// GitAddress: the address of a commit of a repository
func GitAddress(repo, commit string, submodules bool) string {
	frag := "commit=" + commit
	if submodules {
		frag += "&submodules=1"
	}
	return "git+" + repo + "#" + frag
}

// ParseGit: a `git+` address -> what it says
func ParseGit(raw string) (GitSource, error) {
	repo, frag, _ := strings.Cut(strings.TrimPrefix(raw, "git+"), "#")
	said, err := url.ParseQuery(frag)
	if err != nil || said.Get("commit") == "" || !IsGit(raw) {
		return GitSource{}, fmt.Errorf("%s: git+URL#commit=SHA[&submodules=1]", raw)
	}
	return GitSource{URL: repo, Commit: said.Get("commit"), Submodules: said.Get("submodules") == "1"}, nil
}

// GitName: what the archive of a commit is called: `geogram-0123456789ab.tar.gz`
func GitName(raw string) string {
	g, err := ParseGit(raw)
	if err != nil {
		return "sources.tar.gz"
	}
	base := strings.TrimSuffix(path.Base(strings.TrimRight(g.URL, "/")), ".git")
	return base + "-" + g.Commit[:min(12, len(g.Commit))] + ".tar.gz"
}

// gitArchive: the files of the commit, archived in `parts` -> the archive. A repository not reached is offline: whoever follows is
// asked for it.
func gitArchive(raw, parts string, environ []string) (string, error) {
	g, err := ParseGit(raw)
	if err != nil {
		return "", err
	}
	work, err := os.MkdirTemp(parts, "git-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "src")
	steps := [][]string{{"clone", "--quiet", "--no-checkout", "--filter=blob:none", g.URL, src}, {"-C", src, "checkout", "--quiet", g.Commit}}
	if g.Submodules {
		steps = append(steps, []string{"-C", src, "submodule", "update", "--quiet", "--init", "--recursive"})
	}
	for i, args := range steps {
		cmd := exec.Command("git", args...)
		cmd.Env = append(gitEnviron(environ), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			said := fmt.Sprintf("%s: git %s: %s", raw, args[min(2, len(args)-1)], kit.EndOf(strings.TrimSpace(string(out)), 400))
			if i == 0 && unreached(string(out)) {
				return "", offlineError{said}
			}
			return "", fmt.Errorf("%s", said)
		}
	}
	archive := filepath.Join(work, "sources.tar.gz")
	if out, err := exec.Command("tar", "-czf", archive, "--exclude=.git", "-C", src, ".").CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s: tar: %s", raw, strings.TrimSpace(string(out)))
	}
	kept := filepath.Join(parts, filepath.Base(work)+".tar.gz") // ( out of `work`, which goes )
	return kept, os.Rename(archive, kept)
}

func gitEnviron(environ []string) []string {
	if environ == nil {
		return os.Environ()
	}
	return append([]string{}, environ...)
}

// unreached: what git says when there is no way to the repository from here
func unreached(said string) bool {
	for _, s := range []string{"Could not resolve host", "Failed to connect", "Connection timed out", "Network is unreachable", "Connection refused"} {
		if strings.Contains(said, s) {
			return true
		}
	}
	return false
}
