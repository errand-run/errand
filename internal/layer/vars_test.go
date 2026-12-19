package layer

import (
	"os"
	"testing"

	"github.com/errand-run/errand/internal/project"
)

// A path the project says goes before what the variable has where it is set: in an image entered with `--nv`, apptainer's
// `/.singularity.d/libs`, which holds the driver ( before, jax's CUDA plugin crashed without it ). A word replaces it.
func TestAPathGoesBeforeWhatIsThere(t *testing.T) {
	sep := string(os.PathListSeparator)
	ctx := Context{Root: "/p", Environ: []string{"LD_LIBRARY_PATH=/.singularity.d/libs", "CXX=g++"}}
	got, err := Wrap([]project.Layer{{"type": "Vars", "values": map[string]any{"LD_LIBRARY_PATH": []any{"/a", "/b"}, "CXX": "clang++"}}},
		Command{Argv: []string{"true"}, Env: map[string]string{}}, ctx)
	if err != nil || got.Env["LD_LIBRARY_PATH"] != "/a"+sep+"/b"+sep+"/.singularity.d/libs" || got.Env["CXX"] != "clang++" {
		t.Errorf("%v %v", got.Env, err)
	}
}
