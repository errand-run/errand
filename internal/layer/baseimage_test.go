package layer

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// an environment built inside the image of a base one names: the base is made first, with its setup run as root, and the image of the
// environment is made from it
func TestAnEnvironmentInsideANamedBase(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	base := project.Layer{"type": "Apptainer", "name": "manylinux", "base": "quay.io/pypa/manylinux_2_28_x86_64", "setup": "dnf -y install tree\n"}
	env := project.Layer{"type": "Micromamba", "name": "w", "packages": []any{"zlib"}, "within": map[string]any(base)}
	made := Artefacts([]project.Layer{env})
	if len(made) != 2 || made[0].Name != "image:manylinux ( quay.io/pypa/manylinux_2_28_x86_64 )" || made[1].Name != "micromamba:w" {
		t.Fatalf("%v", made)
	}
	steps := made[0].Steps(Context{Root: t.TempDir()})
	all := strings.Join(steps, "\n")
	for _, want := range []string{"'Bootstrap: docker' 'From: quay.io/pypa/manylinux_2_28_x86_64'", "dnf -y install tree", "bash -e /opt/errand/setup.sh", "manylinux-base-"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	image := project.Layer{"type": "Apptainer", "name": "w", "environment": map[string]any(env), "base_image": map[string]any(base)}
	if all := strings.Join(Artefact{Layer: image}.Steps(Context{Root: t.TempDir()}), "\n"); !strings.Contains(all, "'Bootstrap: localimage' 'From: "+filepath.Join(filepath.Dir(ImageOf(image, "")), filepath.Base(ImageOf(base, "")))+"'") {
		t.Errorf("the image of the environment is not made from the base's:\n%s", all)
	}
	other := project.Layer{"type": "Apptainer", "name": "manylinux", "base": "quay.io/pypa/manylinux_2_28_x86_64", "setup": "dnf -y install gcc\n"}
	if ImageOf(other, "") == ImageOf(base, "") {
		t.Error("another setup, the same image")
	}
}
