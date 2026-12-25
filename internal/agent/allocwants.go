package agent

// What the runs of an allocation ask for and have no way to ( ADR 0045 ): a file of the URL, data of another machine.
// The node of a cluster often has no way out where its login node, or whoever follows the run, has one; and no link
// is kept between the node and the login node ( slurm.go ). So the node's agent writes each request where the login
// node's agent reads it, which takes it as a request of its own runs: answered if it has a way, else passed on to
// whoever follows the run. A file of the URL is sent by them into the store; data at an errand:// address is copied
// by the login node's agent itself ( data.TakeOn ) -- whoever follows offers a way to the agent that waits, and the
// one they follow is the login node's. The answer comes back by the disk they share, where the run waits for it. ( A
// run inside a container on the node is a job of the node's agent all the same: the job enters the image itself. )
//
//	<alloc>/wants.jsonl    a line each: a request ( {"want": …} ), or one nobody waits for any more ( {"over": id} )

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/kit"
)

func wantsFile(alloc string) string { return filepath.Join(alloc, "wants.jsonl") }

// sayWant: a request of a run of this allocation, or that it is waited for no more, written where the login node reads
// it -- nothing for an agent that is not an allocation's
func (a *Place) sayWant(w download.Want, waited bool) {
	if a.alloc == "" {
		return
	}
	line := map[string]any{"over": w.ID}
	if waited {
		line = map[string]any{"want": w}
	}
	_ = kit.AppendLine(wantsFile(a.alloc), line)
}

// allocationWants: the requests of an allocation's runs that are still waited for, in the order they were made
func allocationWants(alloc string) []download.Want {
	data, err := os.ReadFile(wantsFile(alloc))
	if err != nil {
		return nil
	}
	var order []string
	byID := map[string]download.Want{}
	for _, line := range strings.Split(string(data), "\n") {
		var l struct {
			Want *download.Want `json:"want"`
			Over string         `json:"over"`
		}
		if json.Unmarshal([]byte(line), &l) != nil {
			continue
		}
		switch {
		case l.Over != "":
			delete(byID, l.Over)
		case l.Want != nil && l.Want.ID != "":
			if _, known := byID[l.Want.ID]; !known {
				order = append(order, l.Want.ID)
			}
			byID[l.Want.ID] = *l.Want
		}
	}
	var out []download.Want
	for _, id := range order {
		if w, ok := byID[id]; ok {
			out = append(out, w)
		}
	}
	return out
}

// busyAllocations: the allocations this agent handed runs to that have not ended
func (a *Place) busyAllocations() map[string]bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string]bool{}
	for _, b := range a.batch {
		b.mu.Lock()
		if b.code == nil && b.meta.Alloc != "" {
			out[b.meta.Alloc] = true
		}
		b.mu.Unlock()
	}
	return out
}
