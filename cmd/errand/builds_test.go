package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// what a project builds ( ADR 0057 ): a git branch's commit with its submodule, built by the project's recipe before the run, kept
// at that commit until `errand setup --update`; an archive alone is its own result; the run finds both by their variables
func TestWhatAProjectBuilds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a recipe written in sh")
	}
	p := newPlace(t)
	gitEnv := []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=protocol.file.allow", "GIT_CONFIG_VALUE_0=always",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t"}
	p.env = append(append(p.env, python(t)...), gitEnv...)
	dir := t.TempDir()
	git := func(at string, args ...string) {
		cmd := exec.Command("git", append([]string{"-C", at}, args...)...)
		cmd.Env = append(os.Environ(), gitEnv...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	repo := func(name string, files map[string]string) string {
		at := filepath.Join(dir, name)
		for f, text := range files {
			_ = os.MkdirAll(filepath.Dir(filepath.Join(at, f)), 0o755)
			_ = os.WriteFile(filepath.Join(at, f), []byte(text), 0o755)
		}
		git(at, "init", "-q", "-b", "main")
		git(at, "add", ".")
		git(at, "commit", "-qm", "one")
		return at
	}
	part := repo("part", map[string]string{"part.txt": "a part\n"})
	lib := repo("lib", map[string]string{"hello.sh": "#!/bin/sh\necho hello one\n"})
	git(lib, "submodule", "add", "-q", "file://"+part, "part")
	git(lib, "commit", "-qm", "two")
	headers := filepath.Join(dir, "eigen-3.4.0", "Eigen")
	_ = os.MkdirAll(headers, 0o755)
	_ = os.WriteFile(filepath.Join(headers, "Core"), []byte("// core\n"), 0o644)
	archive := filepath.Join(dir, "eigen-3.4.0.tar.gz")
	if out, err := exec.Command("tar", "-czf", archive, "-C", dir, "eigen-3.4.0").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	packed, _ := os.ReadFile(archive)
	sum := sha256.Sum256(packed)
	p.write("errand-conf.py", `import errand
HELLO = errand.Build( "hello", sources = errand.Git( "file://`+lib+`", submodules = True ), run = "build.sh" )
EIGEN = errand.Archive( "file://`+archive+`", sha256 = "`+hex.EncodeToString(sum[:])+`" )
errand.add_env( "b", HELLO, EIGEN )
`)
	p.write("build.sh", `#!/bin/sh
set -e
mkdir -p "$ERRAND_PREFIX/bin"
cp hello.sh "$ERRAND_PREFIX/bin/hello"
cp part/part.txt "$ERRAND_PREFIX/"
echo "built with $ERRAND_CPUS cpus" >&2
`)
	run := []string{"run", "--env", "b", "--cpus", "2", "sh", "-c", `hello; cat "$HELLO_DIR/part.txt"; ls "$EIGEN_DIR"`}
	o := p.errand("", run...)
	if o.code != 0 || o.out != "hello one\na part\nEigen\n" || !strings.Contains(o.err, "building hello") {
		t.Fatalf("exit %d, %q %q", o.code, o.out, o.err)
	}
	// built once: the next run builds nothing, and a new commit of the branch is not taken
	_ = os.WriteFile(filepath.Join(lib, "hello.sh"), []byte("#!/bin/sh\necho hello two\n"), 0o755)
	git(lib, "commit", "-qam", "three")
	if o = p.errand("", run...); o.code != 0 || !strings.HasPrefix(o.out, "hello one\n") || strings.Contains(o.err, "building") || strings.Contains(o.err, "fetching") {
		t.Errorf("again: exit %d, %q %q", o.code, o.out, o.err)
	}
	// until it is asked for: the newest commit, built
	if o = p.errand("", "setup", "--env", "b", "--update"); o.code != 0 || !strings.Contains(o.err+o.out, "building hello") {
		t.Errorf("update: exit %d, %q %q", o.code, o.out, o.err)
	}
	if o = p.errand("", run...); o.code != 0 || !strings.HasPrefix(o.out, "hello two\n") {
		t.Errorf("after the update: exit %d, %q %q", o.code, o.out, o.err)
	}
	// a recipe that fails says so, with the end of what it said
	p.write("build.sh", "#!/bin/sh\necho the compiler is missing >&2\nexit 3\n")
	if o = p.errand("", run...); o.code == 0 || !strings.Contains(o.err, "the compiler is missing") || !strings.Contains(o.err, "exit 3") {
		t.Errorf("a recipe that fails: exit %d, %q %q", o.code, o.out, o.err)
	}
	// a directory of the project: built again when it changes
	p.write("errand-conf.py", read(t, filepath.Join(p.root, "errand-conf.py"))+`MINE = errand.Build( "mine", sources = "vendor/mine", run = [ "sh", "-c", "cp say.txt \"$ERRAND_PREFIX\"" ] )
errand.add_env( "m", MINE )
`)
	p.write("vendor/mine/say.txt", "first\n")
	mine := []string{"run", "--env", "m", "sh", "-c", `cat "$MINE_DIR/say.txt"`}
	if o = p.errand("", mine...); o.code != 0 || o.out != "first\n" {
		t.Errorf("a directory: exit %d, %q %q", o.code, o.out, o.err)
	}
	p.write("vendor/mine/say.txt", "second, longer\n")
	if o = p.errand("", mine...); o.code != 0 || o.out != "second, longer\n" || !strings.Contains(o.err, "building mine") {
		t.Errorf("a directory changed: exit %d, %q %q", o.code, o.out, o.err)
	}
	// errand caches shows them, and proposes nothing still used
	if o = p.errand("", "caches"); !strings.Contains(o.out, "builds: ") {
		t.Errorf("caches: %q %q", o.out, o.err)
	}
}
