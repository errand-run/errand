package agent

import (
	"time"

	"github.com/errand-run/errand/internal/data"
	"github.com/errand-run/errand/internal/download"
	"github.com/errand-run/errand/internal/reach"
)

// roots: the projects this agent has runs going in
func (a *Place) busyRoots() map[string]bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string]bool{}
	for _, j := range a.jobs {
		j.mu.Lock()
		if j.code == nil {
			out[j.rec.Project] = true
		}
		j.mu.Unlock()
	}
	for _, b := range a.batch { // a run on a node may have no way out, where this agent has one: it sees the same disk
		b.mu.Lock()
		if b.code == nil {
			out[b.meta.Project] = true
		}
		b.mu.Unlock()
	}
	return out
}

// watchWants: the requests of this agent's runs, looked for and answered, for as long as the agent lives
func (a *Place) watchWants() {
	for {
		time.Sleep(700 * time.Millisecond)
		seen := map[string]bool{}
		consider := func(w download.Want) {
			seen[w.ID] = true
			a.wants.Mu.Lock()
			last, tried := a.wants.Tried[w.ID]
			again := !tried || time.Since(last) > time.Minute
			if again {
				a.wants.Tried[w.ID] = time.Now()
			}
			a.wants.Mu.Unlock()
			if again {
				go a.answer(w)
			}
		}
		for root := range a.busyRoots() {
			for _, w := range download.WantsIn(root) {
				consider(w)
			}
		}
		for alloc := range a.busyAllocations() { // what the runs of a node ask for ( allocwants.go )
			for _, w := range allocationWants(alloc) {
				consider(w)
			}
		}
		a.wants.Mu.Lock()
		changed := false
		for id, stop := range a.wants.Taken { // answered, or given up by its run: what is copied goes on, the agent's
			if !seen[id] {
				close(stop)
				delete(a.wants.Taken, id)
				delete(a.wants.Tried, id)
			}
		}
		for id := range a.wants.Pending { // answered by somebody, or given up by its run
			if !seen[id] && !a.wants.Asked[id] {
				delete(a.wants.Pending, id)
				delete(a.wants.Tried, id)
				changed = true
			}
		}
		a.wants.Mu.Unlock()
		if changed {
			a.touched()
		}
	}
}

// answer: a request answered by this agent if it has a way, else by the agent it depends on; left for whoever
// follows otherwise. Data at an errand:// address is copied by this agent, once ( takeOn ).
func (a *Place) answer(w download.Want) {
	if data.Errand(w) {
		a.takeOn(w)
		return
	}
	if _, ok := download.AnswerWant(w); ok {
		return
	}
	if a.parent != "" {
		if got, err := reach.AskAgent(a.parent, map[string]any{"op": "want", "want": w}); err == nil && got["answered"] == true {
			return
		}
	}
	a.wants.Mu.Lock()
	_, known := a.wants.Pending[w.ID]
	a.wants.Pending[w.ID] = w
	a.wants.Mu.Unlock()
	if !known {
		a.wakeJobs()
	}
}

// takeOn: data another agent's run waits for, copied by this one ( data.TakeOn ) -- once, until its run gives it up
func (a *Place) takeOn(w download.Want) {
	a.wants.Mu.Lock()
	defer a.wants.Mu.Unlock()
	if _, taken := a.wants.Taken[w.ID]; taken {
		return
	}
	stop := make(chan struct{})
	a.wants.Taken[w.ID] = stop
	go data.TakeOn(w, data.Hooks{Want: a.leaveWant, Stop: stop})
}

// wakeJobs: whoever follows a run here looks again at what this agent has to say
func (a *Place) wakeJobs() {
	a.mu.Lock()
	all := make([]*job, 0, len(a.jobs))
	for _, j := range a.jobs {
		all = append(all, j)
	}
	a.mu.Unlock()
	for _, j := range all {
		j.mu.Lock()
		j.wake()
		j.mu.Unlock()
	}
}

// pendingFor: the requests of a project nobody here has a way to
func (a *Place) pendingFor(root string) []download.Want {
	a.wants.Mu.Lock()
	defer a.wants.Mu.Unlock()
	var out []download.Want
	for _, w := range a.wants.Pending {
		if w.Project == root || (len(w.Dir) >= len(root) && w.Dir[:len(root)] == root) {
			out = append(out, w)
		}
	}
	return out
}

// serveWant: a request of an agent that depends on this one
func (a *Place) serveWant(req map[string]any, f *reach.FarChan) {
	var w download.Want
	if err := reach.DecodeInto(req["want"], &w); err != nil || w.ID == "" {
		f.Fail("a request that cannot be read")
		return
	}
	ans, ok := download.AnswerWant(w)
	f.Reply(map[string]any{"ok": true, "answered": ok, "error": ans.Error})
}
