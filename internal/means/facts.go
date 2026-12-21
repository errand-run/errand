package means

import (
	"context"
	"math"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/project"
)

// Facts: what a place has, as it says it itself, with nothing installed there
type Facts struct {
	System string   `json:"system"` // macos, linux, windows
	Arch   string   `json:"arch"`   // arm64, x86_64
	CPUs   int      `json:"cpus"`
	Flags  []string `json:"flags"` // the instructions of its processor, the fewest that say them all
	Cards  int      `json:"cards"`
	Card   Card     `json:"card"` // one of them
	// what a node of a scheduler cannot be asked before a run is there, and nobody said
	CPUUnseen  bool   `json:"cpu_unseen,omitempty"`
	CardUnseen bool   `json:"card_unseen,omitempty"`
	Internet   bool   `json:"internet"` // it reaches conda-forge
	Images     string `json:"images"`   // the program it runs images with, apptainer or singularity; "": none on its PATH
	Qemu       bool   `json:"qemu"`     // it boots the Windows errand installs ( windows.go )
	// what is installed there that errand makes use of, as it is written ( installed.go ); the modules of a cluster, of a machine one
	// logs in to ( modules.go )
	Installed    []project.Installed `json:"installed"`
	OtherModules int                 `json:"other_modules,omitempty"` // those of its modules errand makes no use of: counted, not written
}

// Card: a card: what it can compute, its memory, how far its driver goes
type Card struct {
	Arch string `json:"arch"` // sm86
	RAM  int    `json:"ram"`  // in G
	Cuda string `json:"cuda"` // 13.2
}

// Here: the facts of this machine
func Here() Facts {
	f := Facts{System: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(), Flags: cpuFlags(), Internet: online(), Qemu: bootsWindows(),
		Installed: InstalledHere()}
	f.Images = imagesBy(f.Installed)
	if f.System == "darwin" {
		f.System = "macos"
	}
	if f.Arch == "amd64" {
		f.Arch = "x86_64"
	}
	if cards := smi("--query-gpu=compute_cap,memory.total", "--format=csv,noheader,nounits"); cards != "" {
		f.Cards, f.Card = cardsIn(cards)
		f.Card.Cuda = cudaIn(smi())
	}
	return f
}

// smi: what nvidia-smi says; "" where there is no card
func smi(args ...string) string {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return ""
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	out, err := exec.CommandContext(ctx, "nvidia-smi", args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// cardsIn: `8.6, 49140`, a line per card -> how many, and the first
func cardsIn(said string) (int, Card) {
	n, first := 0, Card{}
	for _, line := range strings.Split(said, "\n") {
		arch, ram, ok := strings.Cut(strings.TrimSpace(line), ",")
		mb, err := strconv.ParseFloat(strings.TrimSpace(ram), 64)
		if !ok || err != nil {
			continue
		}
		if n++; n == 1 {
			first = Card{Arch: "sm" + strings.ReplaceAll(strings.TrimSpace(arch), ".", ""), RAM: int(math.Round(mb / 1024))}
		}
	}
	return n, first
}

// ( `CUDA Version: 13.0`; `CUDA UMD Version: 13.2` since the drivers that tell the two apart )
var cudaSaid = regexp.MustCompile(`CUDA (?:UMD )?Version\s*:\s*([0-9]+(?:\.[0-9]+)?)`)

func cudaIn(said string) string {
	if m := cudaSaid.FindStringSubmatch(said); m != nil {
		return m[1]
	}
	return ""
}

// OfNode: a node of a scheduler, from what its login node is and what the scheduler says of it ( `scontrol show node` ): how
// many processors and cards; what they are is not seen from there
func (f Facts) OfNode(said string) Facts {
	f.Flags, f.Card, f.Cards, f.CPUs, f.CPUUnseen, f.CardUnseen = nil, Card{}, 0, 0, true, true
	if m := cpusOfNode.FindStringSubmatch(said); m != nil {
		f.CPUs, _ = strconv.Atoi(m[1])
		f.CardUnseen = false // ( it is known: no card, unless the line of its resources says one )
	}
	if m := cardsOfNode.FindStringSubmatch(said); m != nil {
		f.Cards, _ = strconv.Atoi(m[1])
		f.CardUnseen = f.Cards > 0
	}
	return f
}

var (
	cpusOfNode  = regexp.MustCompile(`\bCPUTot=(\d+)`)
	cardsOfNode = regexp.MustCompile(`(?m)^\s*Gres=(?:\S*,)?gpu(?::[^:,(\s]+)?:(\d+)`)
)

// There: the facts of a node of a scheduler, seen by a run that is on it, with what the scheduler says of it: the processors and the
// cards the run did not take are the node's all the same. Of cards it has and none of which was taken, nothing is seen
func (f Facts) There(said string) Facts {
	n := f.OfNode(said)
	if n.CPUs > 0 {
		f.CPUs = n.CPUs
	}
	if f.CardUnseen = f.Cards == 0 && (n.CardUnseen || n.Cards > 0); n.Cards > f.Cards {
		f.Cards = n.Cards
	}
	return f
}

// With: those facts, with what is declared of the place over them
func (f Facts) With(has project.Has) Facts {
	if c := has.CPU; c != nil {
		if c.Count > 0 {
			f.CPUs = c.Count
		}
		if len(c.Flags) > 0 {
			f.Flags, f.CPUUnseen = c.Flags, false
		}
	}
	if g := has.GPU; g != nil {
		if g.Count > 0 { // ( unsaid: as many as are seen )
			f.Cards = g.Count
		}
		if g.Arch != "" {
			f.Card.Arch = g.Arch
		}
		if n, err := strconv.ParseFloat(strings.TrimRight(g.RAM, "GB "), 64); err == nil {
			f.Card.RAM = int(math.Round(n))
		}
		if g.Cuda != "" {
			f.Card.Cuda = g.Cuda
		}
		f.CardUnseen = f.Cards > 0 && (f.Card.Arch == "" || f.Card.RAM == 0 || f.Card.Cuda == "")
	}
	return f
}

// Short: what a place has, in a few words
func (f Facts) Short() string {
	out := f.System + " " + f.Arch
	if len(f.Flags) > 0 {
		out += " ( " + strings.Join(f.Flags, ", ") + " )"
	}
	switch {
	case f.Cards > 0 && f.Card.Arch != "":
		out += ", " + strconv.Itoa(f.Cards) + " cards " + f.Card.Arch + " " + strconv.Itoa(f.Card.RAM) + "G, cuda " + f.Card.Cuda
	case f.Cards > 0:
		out += ", " + strconv.Itoa(f.Cards) + " cards"
	case !f.CardUnseen:
		out += ", no card"
	}
	return out
}

// online: whether this machine reaches the internet -- conda-forge's, which an environment errand builds is made of
func online() bool {
	c, err := net.DialTimeout("tcp", "conda.anaconda.org:443", 3*time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// imageProgram: the program this machine runs images with, as its PATH has it
func imageProgram() string {
	for _, p := range []string{"apptainer", "singularity"} {
		if _, err := exec.LookPath(p); err == nil {
			return p
		}
	}
	return ""
}
