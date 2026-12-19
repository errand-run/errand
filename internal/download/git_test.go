package download

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// a commit of a repository, its submodule's files included, fetched as an archive without `.git`; one with no way to it is offline
func TestACommitAsAnArchive(t *testing.T) {
	dir := t.TempDir()
	environ := append(os.Environ(), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=protocol.file.allow", "GIT_CONFIG_VALUE_0=always",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	git := func(at string, args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", at}, args...)...)
		cmd.Env = environ
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	repo := func(name, file string) string {
		at := filepath.Join(dir, name)
		_ = os.MkdirAll(at, 0o755)
		git(at, "init", "-q")
		_ = os.WriteFile(filepath.Join(at, file), []byte(name+"\n"), 0o644)
		git(at, "add", ".")
		git(at, "commit", "-qm", "one")
		return at
	}
	sub := repo("sub", "inside.h")
	main := repo("main", "top.h")
	git(main, "submodule", "add", "-q", "file://"+sub, "lib/sub")
	git(main, "commit", "-qm", "two")
	commit := git(main, "rev-parse", "HEAD")
	_ = os.WriteFile(filepath.Join(main, "top.h"), []byte("later\n"), 0o644) // ( not committed: not in it )

	raw := GitAddress("file://"+main, commit, true)
	if name := GitName(raw); name != "main-"+commit[:12]+".tar.gz" {
		t.Errorf("name: %s", name)
	}
	store := filepath.Join(dir, "store")
	digest, err := FetchURL(raw, store, GitName(raw), "", environ, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("tar", "-tzf", filepath.Join(store, digest, GitName(raw))).CombinedOutput()
	if err != nil {
		t.Fatal(string(out))
	}
	listed := string(out)
	if !strings.Contains(listed, "./top.h") || !strings.Contains(listed, "./lib/sub/inside.h") || strings.Contains(listed, ".git/") {
		t.Errorf("in the archive:\n%s", listed)
	}
	if _, err := FetchURL(GitAddress("https://nowhere.invalid/x.git", commit, false), store, "x.tar.gz", "", environ, nil); err == nil {
		t.Error("a repository with no way to it")
	} else if _, off := err.(offlineError); !off {
		t.Errorf("not said offline: %v", err)
	}
}
