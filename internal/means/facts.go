package means

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"time"
)

// Facts: what a machine has, as it says it itself, with nothing installed there
type Facts struct {
	System string `json:"system"` // macos, linux, windows
	Arch   string `json:"arch"`   // arm64, x86_64
	Cuda   string `json:"cuda"`   // how far the driver of its cards goes: `13.0`; "" with no card
}

// Here: the facts of this machine
func Here() Facts {
	f := Facts{System: runtime.GOOS, Arch: runtime.GOARCH}
	if f.System == "darwin" {
		f.System = "macos"
	}
	if f.Arch == "amd64" {
		f.Arch = "x86_64"
	}
	if _, err := exec.LookPath("nvidia-smi"); err == nil {
		ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if out, err := exec.CommandContext(ctx, "nvidia-smi").Output(); err == nil {
			f.Cuda = cudaIn(string(out))
		}
	}
	return f
}

// ( `CUDA Version: 13.0`; `CUDA UMD Version: 13.2` since the drivers that tell the two apart )
var cudaSaid = regexp.MustCompile(`CUDA (?:UMD )?Version\s*:\s*([0-9]+(?:\.[0-9]+)?)`)

func cudaIn(said string) string {
	if m := cudaSaid.FindStringSubmatch(said); m != nil {
		return m[1]
	}
	return ""
}
