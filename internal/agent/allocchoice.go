package agent

// Which allocation a run goes to ( slurm.go ): one that is there and has room for it now; else another, where the node
// has room for both; else one that is there, where it waits its turn.
//
// An allocation has the size of the run it was asked for. Before, whatever fitted in that size went to it and waited
// there, however much of the node was free: two runs of 4 cpus and a card, on a node of 56 cpus and two cards, ran one
// after the other ( node22, 2026-12-27 ).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/layer"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/queue"
)

// allocNeed: what a run asks of an allocation
type allocNeed struct {
	queue.Needs
	Exclusive bool
	Ranks     int
	Time      string
}

// whole: it takes the allocation whole -- it said so, or nothing of what it needs ( serveAllocation )
func (n allocNeed) whole() bool {
	return n.Exclusive || (n.CPUs == 0 && n.RAM == 0 && n.GPUs == 0)
}

// chosen is the allocation a run goes to: one that is there, or a directory for one to ask for.
type chosen struct {
	al      allocation
	dir     string
	there   bool
	state   string // what the batch system says of it
	release func() // its lock given back ( the first's is held by whoever chooses )
}

// chosenAlloc: `first` is the directory named after the declaration, whose lock is held: one choice at a time. Those asked
// for beside it are `first-*`.
func chosenAlloc(first, id string, need allocNeed, want allocation, slurm project.Layer) (chosen, error) {
	free := func() {}
	var waits *chosen // one it fits in, once the runs that are there have ended
	var sizes []allocation
	for _, dir := range append([]string{first}, besides(first)...) {
		al, known := readAllocation(dir)
		if !known {
			continue
		}
		state, _, _, left := slurmSays(al.Slurm)
		if state == "" { // the batch system knows it no more: what is left of it is of before
			if dir == first {
				forget(dir)
			}
			continue
		}
		busy := activeIn(dir)
		fits := state != "?" && al.holds(need, left)
		if fits && al.roomFor(need, dir, busy) {
			if got, ok := taken(first, dir, state); ok {
				return got, nil
			}
			continue // ( it went meanwhile )
		}
		if len(busy) == 0 && !fits && state != "?" { // nothing runs in it: given back first, it may hold the very nodes
			_ = exec.Command("scancel", al.Slurm).Run()
			continue
		}
		sizes = append(sizes, al)
		if fits && waits == nil {
			waits = &chosen{dir: dir, state: state}
		}
	}
	if waits != nil && !nodeHasRoom(slurm, append(sizes, want)) {
		if got, ok := taken(first, waits.dir, waits.state); ok {
			return got, nil
		}
	}
	if _, known := readAllocation(first); !known {
		return chosen{dir: first, release: free}, nil
	}
	dir := first + "-" + id[:8]
	return chosen{dir: dir, release: free}, os.MkdirAll(dir, 0o755)
}

// besides: the allocations asked for beside the first
func besides(first string) []string {
	dirs, _ := filepath.Glob(first + "-*")
	var out []string
	for _, dir := range dirs {
		if at, err := os.Stat(dir); err == nil && at.IsDir() && !strings.Contains(filepath.Base(dir), ".") { // ( `….gone-…`: retireAlloc )
			out = append(out, dir)
		}
	}
	return out
}

// taken: an allocation kept from going while a run is handed to it: its lock, but for the first's, which is held
func taken(first, dir, state string) (chosen, bool) {
	release := func() {}
	if dir != first {
		var err error
		if release, err = lockAlloc(dir); err != nil {
			return chosen{}, false
		}
	}
	al, known := readAllocation(dir)
	if !known {
		release()
		return chosen{}, false
	}
	return chosen{al: al, dir: dir, there: true, state: state, release: release}, true
}

// forget: the files of an allocation that is over, before another takes its directory
func forget(dir string) {
	_ = os.Remove(filepath.Join(dir, "alloc.json"))
	_ = os.Remove(handedFile(dir))
	_ = os.RemoveAll(filepath.Join(dir, "runs"))
	_ = os.Remove(wantsFile(dir))
}

// holds: whether a run fits in the size of an allocation, and in the time it has left
func (al allocation) holds(n allocNeed, left string) bool {
	return (al.CPUs == 0 || n.CPUs <= al.CPUs) && n.GPUs <= al.GPUs && (!n.Exclusive || al.Exclusive) &&
		(al.RAM == 0 || n.RAM <= al.RAM) && n.Ranks <= max(1, al.Tasks) &&
		(n.Time == "" || left == "" || layer.SlurmSeconds(n.Time) <= layer.SlurmSeconds(left))
}

// roomFor: whether a run that fits in an allocation can start there now, beside the runs that are `busy` in it
func (al allocation) roomFor(n allocNeed, dir string, busy []string) bool {
	if len(busy) == 0 {
		return true
	}
	if n.whole() {
		return false
	}
	is := map[string]bool{}
	for _, run := range busy {
		is[run] = true
	}
	used := n.Needs
	lines, _ := readHanded(dir, 0)
	for _, h := range lines {
		if h.Spec == nil || !is[h.Run] {
			continue
		}
		if (allocNeed{Needs: h.Spec.Needs, Exclusive: h.Spec.Exclusive}).whole() {
			return false
		}
		used.CPUs, used.RAM, used.GPUs = used.CPUs+h.Spec.Needs.CPUs, used.RAM+h.Spec.Needs.RAM, used.GPUs+h.Spec.Needs.GPUs
	}
	return (al.CPUs == 0 || used.CPUs <= al.CPUs) && (al.RAM == 0 || used.RAM <= al.RAM) && used.GPUs <= al.GPUs
}

// nodeHasRoom: whether a node declared with what it has ( SlurmCPUs ) has room for all these allocations at once -- no
// where nothing says what it has: a run then waits its turn in the allocation that is there, and takes no more of the cluster
func nodeHasRoom(slurm project.Layer, sizes []allocation) bool {
	node, _ := slurm["node"].(map[string]any)
	cpus, _ := node["cpus"].(float64)
	gpus, _ := node["gpus"].(float64)
	if cpus == 0 {
		return false
	}
	for _, al := range sizes {
		if al.Exclusive || al.CPUs == 0 {
			return false
		}
		cpus, gpus = cpus-al.CPUs, gpus-float64(al.GPUs)
	}
	return cpus >= 0 && gpus >= 0
}
