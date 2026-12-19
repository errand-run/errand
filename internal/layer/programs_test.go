package layer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// ADR 0057: a compiler is asked by its language, and the run is told which program it is, and of which family
func TestARunIsToldItsCompilers(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	root, prefix := t.TempDir(), t.TempDir()
	l := project.Layer{"type": "Micromamba", "name": "e", "packages": []any{"cxx-compiler"}, "programs": map[string]any{"CC": "cc", "CXX": "c++", "FC": "gfortran"}}
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteRef(root, l, MambaRef{Name: "e", Prefix: prefix, Exe: "micromamba"}); err != nil {
		t.Fatal(err)
	}
	told := func(inner ...project.Layer) string {
		got, err := Wrap(append([]project.Layer{l}, inner...), Command{Argv: []string{"make"}}, Context{Root: root})
		if err != nil {
			t.Fatal(err)
		}
		_, after, _ := strings.Cut(strings.Join(got.Argv, " "), prefix+" ")
		return after
	}
	kind := map[bool]string{true: "clang", false: "gcc"}[runtime.GOOS == "darwin"]
	bin := filepath.Join(prefix, "bin")
	if got := told(); got != "env CC="+bin+"/cc CXX="+bin+"/c++ ERRAND_CXX_KIND="+kind+" FC="+bin+"/gfortran make" {
		t.Error(got)
	}
	// what the project says is heard
	if got := told(project.Layer{"type": "Vars", "values": map[string]any{"CXX": "mine"}}); !strings.HasPrefix(got, "env CC="+bin+"/cc CXX=mine ") {
		t.Error(got)
	}
}

// the machine's compiler, compiling against a conda environment of errand's, is told its headers and libraries, and links them to stay
// found at run time; what the machine had of these variables follows
func TestTheMachinesCompilerIsToldThePackages(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	t.Setenv("CPATH", "/mine/include")
	t.Setenv("LIBRARY_PATH", "")
	t.Setenv("LDFLAGS", "")
	root, prefix := t.TempDir(), t.TempDir()
	l := project.Layer{"type": "Micromamba", "name": "e", "packages": []any{"tbb-devel"}, "compiled_against": true}
	if err := WriteRef(root, l, MambaRef{Name: "e", Prefix: prefix, Exe: "micromamba"}); err != nil {
		t.Fatal(err)
	}
	got, err := Wrap([]project.Layer{l}, Command{Argv: []string{"make"}}, Context{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(strings.Join(got.Argv, " "), prefix+" ")
	lib := filepath.Join(prefix, "lib")
	want := "env CPATH=" + filepath.Join(prefix, "include") + ":/mine/include LDFLAGS=-Wl,-rpath," + lib + " LIBRARY_PATH=" + lib + " make"
	if runtime.GOOS != "windows" && after != want {
		t.Errorf("%s\nwant %s", after, want)
	}
}
