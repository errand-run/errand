package agent

import (
	"runtime"
	"testing"

	"github.com/errand-run/errand/internal/reach"
)

// a Windows is what the run asks, else half of the machine that boots it; one that is up and smaller comes back larger
func TestTheSizeOfAWindows(t *testing.T) {
	if got := sized(reach.VmWant{}); got.Cpus != max(1, runtime.NumCPU()/2) || got.Ram == "" {
		t.Errorf("unsaid: %+v", got)
	}
	if got := sized(reach.VmWant{Cpus: 8, Ram: "16G"}); got.Cpus != 8 || got.Ram != "16G" {
		t.Errorf("said: %+v", got)
	}
	up := reach.VmWant{Cpus: 4, Ram: "8G"}
	if !smaller(up, reach.VmWant{Cpus: 8, Ram: "8G"}) || !smaller(up, reach.VmWant{Cpus: 4, Ram: "16000M"}) || smaller(up, reach.VmWant{Cpus: 2, Ram: "4G"}) {
		t.Error("smaller")
	}
}
