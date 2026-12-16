package project

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTheRootIsTheNearestProject(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("HOME", filepath.Join(top, "home"))
	t.Setenv("ERRAND_CONFIG_DIR", filepath.Join(top, "user"))
	at := func(p string) string { return filepath.Join(top, filepath.FromSlash(p)) }
	put(t, at("home/errand-conf.py"), "import errand\nx = 1\n")
	put(t, at("home/pyproject.toml"), "[project]\nname = \"home\"\n")
	put(t, at("home/work/errand-conf.py"), "import errand\nerrand.project( src = [ ] )\n")
	put(t, at("home/work/plain/requirements.txt"), "numpy\n")
	put(t, at("home/work/plain/sub/x.py"), "")
	put(t, at("home/work/pkg/pyproject.toml"), "[project]\nname = \"pkg\"\n")
	put(t, at("home/work/pkg/errand-conf.py"), "# errand.project( ) is not said here\n")
	put(t, at("home/work/pkg/tools/pyproject.toml"), "[tool.ruff]\n")
	put(t, at("home/alone/requirements.txt"), "numpy\n")
	put(t, at("home/alone/sub/x.py"), "")
	put(t, at("home/none/x.py"), "")
	for from, want := range map[string]string{
		"home/work":           "home/work",
		"home/work/plain/sub": "home/work",     // a requirements.txt is in many a directory of a project
		"home/work/pkg/tools": "home/work/pkg", // a pyproject.toml says it, not one that configures tools
		"home/alone/sub":      "home/alone",    // with nothing above, it does
		"home/none":           "home/none",     // a home directory is no project for a file that is in it
	} {
		if got, declared := FindRoot(at(from)); got != at(want) || !declared {
			t.Errorf("%s: %s %v", from, got, declared)
		}
	}
}

func TestTheFormerFilesAreRefused(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	environ := []string{"HOME=" + top, "ERRAND_CONFIG_DIR=" + filepath.Join(top, "user")}
	root := filepath.Join(top, "up", "proj")
	put(t, filepath.Join(root, ConfFile), "import errand\n")
	put(t, filepath.Join(top, "up", ConfFile), "import errand\n")
	put(t, filepath.Join(top, "user", ConfFile), "import errand\n")
	put(t, filepath.Join(root, "errand-notes.py"), "print( 'mine' )\n") // nothing of errand's
	if err := refuseFormer(root, environ); err != nil {
		t.Error(err)
	}
	want := []string{filepath.Join(top, "user", ConfFile), filepath.Join(top, "up", ConfFile), filepath.Join(root, ConfFile)}
	if got := ConfFiles(root, environ); !reflect.DeepEqual(got, want) {
		t.Errorf("the nearest says last: %v", got)
	}
	put(t, filepath.Join(top, "up", "errand-envs.py"), "import errand\n")
	put(t, filepath.Join(root, "errand-vars.py"), "host = 1\n")
	put(t, filepath.Join(top, ".config", "errand", "errand-machines.py"), "import errand\n")
	err := refuseFormer(root, environ)
	if err == nil {
		t.Fatal("not refused")
	}
	for _, said := range []string{"up/errand-envs.py", "proj/errand-vars.py", "errand-machines.py", "errand.project(", filepath.Join(top, "user", ConfFile)} {
		if !strings.Contains(filepath.ToSlash(err.Error()), filepath.ToSlash(said)) {
			t.Errorf("%s is not said: %v", said, err)
		}
	}
}
