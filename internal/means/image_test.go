package means

import (
	"reflect"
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
	env := envOf(t, tools(`{ "tool": "Python", "python": "3.13", "pip": [ "numpy" ], "develop": [ "." ] }`, cpp, cudaToo))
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
