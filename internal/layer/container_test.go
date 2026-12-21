package layer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// What an image is made from: its recipe, and what the recipe copies from the project ( ADR 0044 )
func TestAnImageIsMadeOfWhatItCopies(t *testing.T) {
	root := t.TempDir()
	write := func(rel, text string) {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
		_ = os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644)
	}
	write("c/main.def", "Bootstrap: docker\nFrom: ubuntu:24.04\n\n%files\n    scripts/setup.sh /opt/setup.sh\n    conf /etc/conf\n\n%files from build\n    /out /out\n\n%post\n    sh /opt/setup.sh\n")
	write("scripts/setup.sh", "echo one\n")
	write("conf/a.toml", "a = 1\n")
	write("Dockerfile", "FROM python:3.12\nCOPY --chown=1000 requirements.txt /r.txt\nCOPY --from=build /x /x\nADD [\"src\", \"/src\"]\nCOPY https://x/y /y\n")
	write("requirements.txt", "numpy\n")
	write("src/m.py", "x = 1\n")
	app := Artefact{Layer: project.Layer{"type": "Apptainer", "image": "c/main.sif", "recipe": "c/main.def"}}
	if got := strings.Join(app.Inputs(root), " "); got != "c/main.def scripts/setup.sh conf" {
		t.Errorf("apptainer: %s", got)
	}
	dock := Artefact{Layer: project.Layer{"type": "Docker", "image": "x:1", "recipe": "Dockerfile"}}
	if got := strings.Join(dock.Inputs(root), " "); got != "Dockerfile requirements.txt src" {
		t.Errorf("docker: %s", got)
	}
	ctx := Context{Root: root}
	before := app.Fingerprint(ctx)
	write("conf/b.toml", "b = 2\n")
	if app.Fingerprint(ctx) == before {
		t.Errorf("a file in a directory `%%files` copies changed nothing")
	}
	before = dock.Fingerprint(ctx)
	write("src/m.py", "x = 2\n")
	if dock.Fingerprint(ctx) == before {
		t.Error("a file COPY takes changed nothing")
	}
}

// An image built elsewhere is built with the builder's own apptainer: the name the place it is used gives the program
// ( `exe`, Jean Zay's `singularity` ), and how it is run there ( `flags` ), stay there
func TestTheBuilderBuildsWithItsOwnApptainer(t *testing.T) {
	a := Artefact{Name: "jax-cuda.sif", Layer: project.Layer{"type": "Apptainer", "image": "containers/jax-cuda.sif",
		"recipe": "containers/jax-cuda.def", "build_on": "lmo", "exe": "singularity", "flags": []any{"--nv"},
		"install": "idrcontmgr cp {image}", "run_from": "$SINGULARITY_ALLOWED_DIR/jax-cuda.sif"}}
	built := Artefact{Name: a.Name, Layer: a.Built()}
	steps := strings.Join(built.containerSteps(t.TempDir()), "\n")
	if !strings.Contains(steps, "apptainer build") || strings.Contains(steps, "singularity") || strings.Contains(steps, "idrcontmgr") {
		t.Fatalf("the builder's steps: %s", steps)
	}
	if _, ok := built.Layer["flags"]; ok {
		t.Fatal("the flags of where it runs went to the builder")
	}
	if a.Fingerprint(Context{Root: t.TempDir()}) != built.Fingerprint(Context{Root: t.TempDir()}) {
		t.Fatal("the image the builder makes is not the one that is used")
	}
}

// An image run from where its site installs it ( `run_from`, a path of that machine's: Jean Zay's
// $SINGULARITY_ALLOWED_DIR ) is entered with the command it is given -- through a shell, which expands the path.
func TestAnInstalledImageIsEnteredWithItsCommand(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "singularity")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	l := project.Layer{"type": "Apptainer", "image": "x.sif", "exe": bin, "run_from": "$ALLOWED/x.sif"}
	cmd, err := Enter(l, Context{Root: dir}, nil, []string{"errand", "place", "--dir", "a b"})
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(cmd.Argv[0], cmd.Argv[1:]...)
	c.Env = append(os.Environ(), "ALLOWED=/allowed")
	out, err := c.Output()
	if got := strings.TrimSpace(string(out)); err != nil || got != "exec /allowed/x.sif errand place --dir a b" {
		t.Fatalf("entered as %q ( %v )", got, err)
	}
}

// An image is built as root where the builder's apptainer builds it through sudo, and is then one's own
func TestAnImageIsBuiltThroughSudoWhereThatIsHow(t *testing.T) {
	a := Artefact{Name: "x.sif", Layer: project.Layer{"type": "Apptainer", "image": "c/x.sif", "recipe": "c/x.def", "build": "sudo"}}
	steps := strings.Join(a.containerSteps(t.TempDir()), "\n")
	if !strings.Contains(steps, "sudo -n -E apptainer build") || !strings.Contains(steps, "sudo -n chown") {
		t.Fatalf("built through sudo: %s", steps)
	}
	delete(a.Layer, "build")
	if steps := strings.Join(a.containerSteps(t.TempDir()), "\n"); strings.Contains(steps, "sudo") {
		t.Fatalf("built as oneself: %s", steps)
	}
}

func TestAnImageIsInstalledByALoginShellWithItsModule(t *testing.T) {
	// Jean Zay: `idrcontmgr` is on the PATH of a login shell, with `module load singularity`; before, `sh` did not find it ( exit 127 )
	a := Artefact{Layer: project.Layer{"type": "Apptainer", "image": "/w/x.sif", "install": "idrcontmgr cp {image}", "module": "singularity"}}
	if got := a.Installs("/"); len(got) != 1 || got[0] != `bash -lc 'module load singularity && idrcontmgr cp /w/x.sif'` {
		t.Errorf("%q", got)
	}
}

func TestAnImageWhoseInstallFailedIsNotThere(t *testing.T) {
	// Jean Zay: the image reached the store, `idrcontmgr cp` failed; before, the next run found it there and ran an image
	// the site did not have
	a := Artefact{Layer: project.Layer{"type": "Apptainer", "image": "/w/x.sif", "install": "idrcontmgr cp {image}",
		"module": "singularity", "run_in": "$ALLOWED"}}
	want := `test -e /w/x.sif && { test -e "$ALLOWED/x.sif" || bash -lc 'module load singularity && test -e "$ALLOWED/x.sif"'; }`
	if got := a.containerProbe("/"); got != want {
		t.Errorf("%s", got)
	}
}
