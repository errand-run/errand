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
