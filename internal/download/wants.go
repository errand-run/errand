// The requests runs leave when they have no way to a URL ( download.go ), as a place's agent answers them ( ADR 0013,
// 0035 ). No link is kept for this: the agent looks, once a second, at the directories of the projects it has runs
// in -- a local listing -- and keeps those its own runs asked it for ( package data ).
//
// A request is answered by the first that has a way: this agent; the agent it depends on ( the machine's, for a
// container's ); whoever follows a run of that project from another machine, told by a note on the run's channel
// ( data.RelayWant ). With nobody that has a way, it stays where it is, and is tried again by this agent every minute.

package download

import (
	"encoding/json"
	"sync"
	"time"
)

type WantsBook struct {
	Mu      sync.Mutex
	Tried   map[string]time.Time     // when this agent last tried each
	Pending map[string]Want          // those nobody here has a way to: for whoever follows
	Asked   map[string]bool          // those its runs asked it for itself, not left in a directory
	Taken   map[string]chan struct{} // data a node's run waits for, copied by this agent ( data.TakeOn ): closed when given up
}

func WantFrom(payload any) (Want, bool) {
	var w Want
	b, _ := json.Marshal(payload)
	return w, json.Unmarshal(b, &w) == nil && w.ID != ""
}
