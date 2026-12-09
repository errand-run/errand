package reach

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

// ── the links of this command ────────────────────────────────────────────────

var (
	linksMu    sync.Mutex
	links      = map[string]*Link{}
	connecting = map[string]*sync.Mutex{} // one connection made at a time to a machine; to the others meanwhile, as they come
)

// LinkTo: the link to a place's agent -- a machine reached by ssh, kept between commands, or this one ( nil )
func LinkTo(t *Term, h *HostSpec) (*Link, error) {
	if h == nil { // this machine's: the command's own way to it, closed with the command
		if t.Here != nil {
			select {
			case <-t.Here.Dead:
			default:
				return t.Here, nil
			}
		}
		l, err := linkHere()
		if err == nil {
			t.Here = l
		}
		return l, err
	}
	if h.VM != nil {
		return t.MachineUp(h)
	}
	key := h.Key()
	alive := func() *Link { // ( under linksMu )
		if l := links[key]; l != nil {
			select {
			case <-l.Dead:
			default:
				return l
			}
		}
		return nil
	}
	linksMu.Lock()
	if l := alive(); l != nil {
		linksMu.Unlock()
		return l, nil
	}
	one := connecting[key]
	if one == nil {
		one = &sync.Mutex{}
		connecting[key] = one
	}
	linksMu.Unlock()
	// A machine slow to answer, or not at all, holds back only what goes to it: every command an agent carries out
	// comes through here, and one machine that does not answer held them all ( seen: node14 away, `errand status`,
	// `stop`, `attach` and the launches to lmo stuck behind it )
	one.Lock()
	defer one.Unlock()
	linksMu.Lock()
	l := alive() // made meanwhile, by whoever was connecting
	linksMu.Unlock()
	if l != nil {
		return l, nil
	}
	reached := *h // reached in the surroundings of whoever typed the command: its ssh, its keys
	reached.Environ, reached.Say = t.Environ, t.Say
	stop, done := make(chan struct{}), make(chan struct{})
	var stopped atomic.Bool
	go func() { // Ctrl-C, or whoever typed it gone: the tries again are left
		select {
		case s := <-t.Sigs:
			stopped.Store(true)
			close(stop)
			select { // ( given back to whoever waits for it next )
			case t.Sigs <- s:
			default:
			}
		case <-t.Gone:
			stopped.Store(true)
			close(stop)
		case <-done:
		}
	}()
	reached.Stop = stop
	l, err := reached.Connect()
	close(done)
	if err != nil {
		if stopped.Load() {
			return nil, ErrStopped
		}
		return nil, err
	}
	linksMu.Lock()
	links[key] = l
	linksMu.Unlock()
	return l, nil
}

// askInside: a request passed to another agent of this machine, which has one answer
func AskAgent(dir string, req map[string]any) (map[string]any, error) {
	l, err := LinkToAgent(dir)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	return l.Ask(req)
}

// ── reaching an agent of this machine ────────────────────────────────────────

func LinkToAgent(dir string) (*Link, error) {
	conn, err := kit.DialDir(dir, 3*time.Second)
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	if err := AwaitHello(conn); err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Time{})
	return NewLink(conn, conn, "this machine's agent"), nil
}

// linkHere: a link to this machine's agent, for a command it carries out itself: its own socket, as anybody's
func linkHere() (*Link, error) {
	conn, err := ReachAgent()
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second)) // ( an agent alive and stuck holds nobody for good )
	if err := AwaitHello(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("this machine's agent: %w", err)
	}
	_ = conn.SetReadDeadline(time.Time{})
	return NewLink(conn, conn, "this machine's agent"), nil
}
