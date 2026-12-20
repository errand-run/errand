package means

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
)

// a place with no internet that runs images has its environment in one, made by another of one's machines; said, anywhere it runs them
func TestAnEnvironmentInAnImage(t *testing.T) {
	builder := []project.Layer{{"type": "Ssh", "host": "lmo"}}
	jz := place(Facts{System: "linux", Arch: "x86_64", Cards: 4, Card: Card{"sm90", 80, "13.0"}}, "jz")
	jz.Images = Imaging{Tool: &project.ImageTool{Program: "singularity", Module: "singularity", Install: "idrcontmgr cp {image}", RunFrom: "$SINGULARITY_ALLOWED_DIR"},
		Builder: func(Facts) (Builder, error) { return Builder{Name: "lmo", Reach: builder}, nil }}
	jz.Root = t.TempDir() // what the project works on: not fetched under its name, what it needs is in the image
	if err := os.WriteFile(filepath.Join(jz.Root, "pyproject.toml"), []byte("[project]\nname = \"waves\"\ndependencies = [ \"scipy\" ]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := envOf(t, tools(`{ "tool": "Python", "python": "3.13", "pip": [ "numpy", "waves" ], "develop": [ "." ] }`, cpp, cudaToo))
	env.Stack = []project.Layer{{"type": "Ssh", "host": "jz"}, {"type": "Slurm"}}
	got, err := Lower("torch", env, jz)
	if err != nil || !got.InImage {
		t.Fatalf("%v %v", got.InImage, err)
	}
	if got, err = Carried("torch", got, jz); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, l := range got.Stack {
		kinds = append(kinds, l.Type())
	}
	if !reflect.DeepEqual(kinds, []string{"Ssh", "ModuleLoad", "Slurm", "Apptainer", "Prefix"}) {
		t.Fatalf("%v", got.Stack)
	}
	image, inside := got.Stack[3], got.Stack[4]
	baked := image["environment"].(map[string]any)
	if !reflect.DeepEqual(baked["pip"], []any{"numpy", "scipy"}) {
		t.Errorf("what pip puts in the image: %v", baked["pip"])
	}
	if baked["type"] != "Micromamba" || baked["develop"] != nil || image["exe"] != "singularity" || image["run_in"] != "$SINGULARITY_ALLOWED_DIR" ||
		!reflect.DeepEqual(image["flags"], []any{"--nv"}) || len(image["build_on"].([]any)) != 2 {
		t.Errorf("the image: %v", image)
	}
	if inside["path"] != layer.ImageEnv || !reflect.DeepEqual(inside["develop"], []any{"."}) || inside["programs"] == nil {
		t.Errorf("what finds it: %v", inside)
	}
	// with the internet, it is built there; asked, it is in an image all the same; asked not to, it is not
	online := jz
	online.Facts = func() (Facts, error) {
		return Facts{System: "linux", Arch: "x86_64", Internet: true, Images: "apptainer"}, nil
	}
	for said, in := range map[string]bool{"": false, "image": true, "direct": false} {
		online.Images.Command = said
		if got, err := Lower("torch", env, online); err != nil || got.InImage != in {
			t.Errorf("%q: %v %v", said, got.InImage, err)
		}
	}
	// a place that runs no image cannot be asked to
	mac.Images.Command = "image"
	if _, err := Lower("torch", env, mac); err == nil {
		t.Error("an image on macOS")
	}
	mac.Images.Command = ""
}

// an image one names: its base made first, the environment built inside it, the image made from it; not where its processor is not
func TestAnEnvironmentInANamedImage(t *testing.T) {
	lmo := place(Facts{System: "linux", Arch: "x86_64", Internet: true, Images: "apptainer"}, "lmo")
	named := map[string]project.Image{"manylinux": {Base: "quay.io/pypa/manylinux_2_28_x86_64", Setup: "dnf -y install tree\n", Arch: "x86_64"}}
	lmo.Images = Imaging{Named: named, Builder: func(Facts) (Builder, error) { return Builder{Name: "lmo", Reach: []project.Layer{{"type": "Ssh", "host": "lmo"}}}, nil }}
	env := envOf(t, tools(`{ "tool": "Python", "python": "3.13", "pip": [ "numpy" ] }`))
	env.Asks.Via = "manylinux"
	got, err := Lower("wheels", env, lmo)
	if err != nil || !got.InImage || got.Image != "manylinux" {
		t.Fatalf("%v %q %v", got.InImage, got.Image, err)
	}
	if got, err = Carried("wheels", got, lmo); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(got.Stack, func(l project.Layer) bool { return l.Type() == "Apptainer" })
	image := got.Stack[i]
	base, _ := image["base_image"].(map[string]any)
	baked := image["environment"].(map[string]any)
	if base["base"] != "quay.io/pypa/manylinux_2_28_x86_64" || base["setup"] != "dnf -y install tree\n" || !reflect.DeepEqual(baked["within"], base) {
		t.Errorf("the image: %v", image)
	}
	built := image["build_on"].([]any)
	if last := built[len(built)-1].(map[string]any); !reflect.DeepEqual(last["within"], base) {
		t.Errorf("not built inside the base: %v", last)
	}
	// the command names it too; another processor, an image unknown: refused
	env.Asks.Via = ""
	lmo.Images.Command = "manylinux"
	if got, err := Lower("wheels", env, lmo); err != nil || got.Image != "manylinux" {
		t.Errorf("--via manylinux: %q %v", got.Image, err)
	}
	arm := lmo
	arm.Facts = func() (Facts, error) { return Facts{System: "linux", Arch: "arm64", Internet: true, Images: "apptainer"}, nil }
	if _, err := Lower("wheels", env, arm); err == nil || !Unsuited(err) {
		t.Errorf("an x86_64 image on arm64: %v", err)
	}
	lmo.Images.Command = "other"
	if _, err := Lower("wheels", env, lmo); err == nil {
		t.Error("an image nobody declared")
	}
}
