package layer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// An image of an environment ( ADR 0057 ): the prefix the build runs in, copied whole at its own path, named inside; named by what it
// holds, and run from where a site puts it
func TestAnImageOfAnEnvironment(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	env := map[string]any{"type": "Micromamba", "name": "numpy", "python": "3.13", "pip": []any{"numpy"}}
	l := project.Layer{"type": "Apptainer", "name": "numpy", "environment": env, "build_on": []any{map[string]any{"type": "Ssh", "host": "lmo"}, env},
		"exe": "singularity", "install": "idrcontmgr cp {image}", "run_in": "$ALLOWED"}
	a := Artefact{Name: "image:numpy", Layer: l}
	image := a.ImagePath(t.TempDir())
	if !strings.HasPrefix(filepath.Base(image), "numpy-") || filepath.Dir(image) != ImagesStore() || !madeByErrand(l) || !a.Aside() {
		t.Fatalf("where it is: %s", image)
	}
	other := Artefact{Layer: project.Layer{"type": "Apptainer", "name": "numpy", "environment": map[string]any{"type": "Micromamba", "pip": []any{"scipy"}}}}
	if other.ImagePath("") == image {
		t.Error("two environments, one image")
	}
	// the builder writes the recipe where the environment is, and builds it with its own apptainer, in errand's store
	built := Artefact{Name: a.Name, Layer: a.Built()}
	steps := strings.Join(built.containerSteps(""), "\n")
	for _, want := range []string{"%files", "From: debian:trixie-slim", "ln -sfn $p " + ImageEnv, "apptainer build", "ERRAND_CACHE_DIR"} {
		if !strings.Contains(steps, want) {
			t.Errorf("no %q in the steps:\n%s", want, steps)
		}
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "apptainer")
	_ = os.WriteFile(fake, []byte("#!/bin/sh\nfor a; do out=$def; def=$a; done; cat \"$def\" > \""+dir+"/def\"; touch \"$out\"\n"), 0o755)
	c := exec.Command("sh", "-c", strings.ReplaceAll(steps, "apptainer build", fake+" build"))
	c.Env = append(os.Environ(), "CONDA_PREFIX=/store/envs/mamba/abc", "ERRAND_CACHE_DIR="+dir)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	def, _ := os.ReadFile(filepath.Join(dir, "def"))
	if !strings.Contains(string(def), "%files\n    /store/envs/mamba/abc\n") || !strings.Contains(string(def), "ln -sfn /store/envs/mamba/abc "+ImageEnv) {
		t.Errorf("the recipe:\n%s", def)
	}
	if _, err := os.Stat(image); err != nil {
		t.Errorf("not put in its place: %v", err)
	}
	_ = os.Remove(image)
	if got := runFrom(l, ""); got != "$ALLOWED/"+filepath.Base(image) {
		t.Errorf("run from %s", got)
	}
}

// What finds an environment in an image: its programs first, those asked for said, and the packages one works on from the project
func TestAnEnvironmentAlreadyThere(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "src"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "lib"), 0o755)
	l := project.Layer{"type": "Prefix", "path": ImageEnv, "programs": map[string]any{"CXX": "c++"}, "develop": []any{".[cuda]", "lib"}}
	ctx := Context{Root: root, Environ: []string{"PATH=/usr/bin:/bin"}}
	c, err := wrap(l, Command{Argv: []string{"python"}, Env: map[string]string{"CXX": "clang++"}}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	overlay := developOverlay(ImageEnv, []string{filepath.Join(root, "src"), filepath.Join(root, "lib")})
	want := map[string]string{"PATH": overlay + "/bin:" + ImageEnv + "/bin:/usr/bin:/bin", "APPTAINERENV_PREPEND_PATH": overlay + "/bin:" + ImageEnv + "/bin",
		"CXX": "clang++", "CONDA_PREFIX": ImageEnv}
	for k, v := range want {
		if c.Env[k] != v {
			t.Errorf("%s = %q, not %q", k, c.Env[k], v)
		}
	}
	// the overlay, made by the first run: a venv over the environment, which finds the project's packages
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 here")
	}
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	env := t.TempDir()
	_ = os.MkdirAll(filepath.Join(env, "bin"), 0o755)
	_ = os.Symlink(python, filepath.Join(env, "bin", "python"))
	_ = os.WriteFile(filepath.Join(root, "src", "mine.py"), []byte("WHO = 'mine'\n"), 0o644)
	l["path"] = env
	c, err = wrap(l, Command{Argv: []string{"python", "-c", "import mine; print( mine.WHO )"}}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // made, then found
		run := exec.Command(c.Argv[0], c.Argv[1:]...)
		run.Env = append(os.Environ(), "PATH="+c.Env["PATH"])
		if out, err := run.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "mine" {
			t.Fatalf("%v %s", err, out)
		}
	}
}
