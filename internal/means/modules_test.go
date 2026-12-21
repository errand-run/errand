package means

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTheModulesOfACluster(t *testing.T) {
	said := "/usr/share/modules/versions:\ngo/1.24.5\nJulia/1.11.6\nsingularity/4.3.3(default)\n\n/usr/share/modules/modulefiles:\ndot\nmodule-git\nnull\n" +
		"/opt/lmod:\ncuda/\ncuda/12.8.0\ncuda/12.8.0\n"
	if got := modulesIn(said); !reflect.DeepEqual(got, []string{"go/1.24.5", "Julia/1.11.6", "singularity/4.3.3", "cuda/12.8.0"}) {
		t.Errorf("%q", got)
	}
}

func TestTheModulesOfJeanZay(t *testing.T) {
	said := "/lustre/fshomisc/sup/hpe/pub/module-rh/modulefiles:\narch/h100\nbloom/torch-1.13.0(default)\ngcc/8.5.0(8.3.1:8.4.1)\ncuda/13.2.1\n" +
		"pytorch-gpu/py3/2.8.0\n"
	want := []string{"arch/h100", "bloom/torch-1.13.0", "gcc/8.5.0", "cuda/13.2.1", "pytorch-gpu/py3/2.8.0"}
	if got := modulesIn(said); !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}

// what a partition loads first goes in the same `module load`, before the module looked at, and what it provides is kept apart
func TestTheModulesLoadedFirst(t *testing.T) {
	first := []string{"arch/h100"}
	if got := loading(first, "cuda/13.0.3"); got != "module load arch/h100 cuda/13.0.3 >/dev/null 2>&1" {
		t.Errorf("%q", got)
	}
	if got := availLine(first); got != "module load arch/h100 >/dev/null 2>&1 && module -t avail 2>&1" {
		t.Errorf("%q", got)
	}
	if got := availLine(nil); got != "module -t avail 2>&1" {
		t.Errorf("%q", got)
	}
	if keptAs(first, "cuda/13.0.3") == keptAs(nil, "cuda/13.0.3") || keptAs(nil, "cuda/13.0.3") != "cuda/13.0.3" {
		t.Errorf("%q %q", keptAs(first, "cuda/13.0.3"), keptAs(nil, "cuda/13.0.3"))
	}
}

func TestTheModulesAreLookedAtAgainWhenErrandKnowsMore(t *testing.T) {
	// Jean Zay: the H100 nodes were looked at before errand knew the modules that carry a Python; before, never again
	mark := filepath.Join(t.TempDir(), "modules-looked-arch_h100")
	if !ModulesDue(mark) {
		t.Fatal("never looked at")
	}
	ModulesLooked(mark)
	if ModulesDue(mark) {
		t.Fatal("looked at with what errand knows")
	}
	_ = os.WriteFile(mark, []byte("1\n"), 0o644)
	if !ModulesDue(mark) {
		t.Fatal("looked at with less")
	}
}
