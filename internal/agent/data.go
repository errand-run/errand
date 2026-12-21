// Data at an address ( ADR 0045 ): what this agent serves of it -- to its runs and to whoever types `errand local-path`
// here ( `data` ), to the agents of other machines when it holds the source ( `data_look`, `data_read` ), and to
// whoever follows one of its runs and offers a way to the source ( `data_via` ).

package agent

import (
	"encoding/json"
	"strings"

	"github.com/errand-run/errand/internal/data"
	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
)

func (a *Place) serveDataOp(req map[string]any, f *reach.FarChan) {
	switch kit.Text(req["op"]) {
	case "data_look":
		data.ServeLook(req, f)
	case "data_read":
		data.ServeRead(req, f)
	case "data_via":
		data.ServeVia(req, f)
	case "data":
		var r data.Request
		if err := reach.DecodeInto(req["request"], &r); err != nil || r.Address == "" {
			f.Fail("a request for data that cannot be read")
			return
		}
		note := func(v any) {
			b, _ := json.Marshal(v)
			f.Out(kit.NOTE, b)
		}
		served, err := data.Ensure(r, data.Hooks{
			Say:      func(text string) { note(map[string]any{"say": text}) },
			Progress: func(t data.Transfer) { note(map[string]any{"transfer": t}) },
			Want:     a.leaveWant,
			Stop:     f.Gone, // ( a wait for a way: what is copied goes on, the agent's )
		})
		if err != nil {
			f.Fail("%s", strings.TrimPrefix(err.Error(), "errand: "))
			return
		}
		f.Reply(map[string]any{"ok": true, "served": served})
	}
}

// leaveWant: a request of one of this agent's runs, left for whoever follows it -> taken back
func (a *Place) leaveWant(w download.Want) func() {
	a.wants.Mu.Lock()
	a.wants.Pending[w.ID] = w
	a.wants.Asked[w.ID] = true
	a.wants.Mu.Unlock()
	a.sayWant(w, true) // ( an allocation's: to the login node's agent as well, which may have a way, or a follower )
	a.wakeJobs()
	return func() {
		a.wants.Mu.Lock()
		delete(a.wants.Pending, w.ID)
		delete(a.wants.Asked, w.ID)
		a.wants.Mu.Unlock()
		a.sayWant(w, false)
		a.touched()
	}
}

// dataHooks: what a transfer this agent takes up again by itself says -- to its log
func (a *Place) dataHooks() data.Hooks {
	return data.Hooks{Want: a.leaveWant}
}
