package means

import (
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
