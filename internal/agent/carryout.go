package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
)

// CarryOut: what does what is typed ( package command, which stands on this one )
var CarryOut func(t *reach.Term, verb string, args []string) int

// serveCommand: a command line, on a channel -- what it says goes to whoever typed it, what that one sends is the
// command's to read
func (a *Place) serveCommand(req map[string]any, f *reach.FarChan) {
	a.mu.Lock()
	a.busy++
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.busy--
		a.idleSince = time.Now()
		a.mu.Unlock()
	}()
	ttyOut, _ := req["tty_out"].(bool)
	ttyIn, _ := req["tty_in"].(bool)
	t := &reach.Term{Cwd: kit.Text(req["cwd"]), Environ: kit.Strs(req["environ"]), TtyOut: ttyOut, TtyIn: ttyIn, Emit: f.Out,
		Stdin: make(chan []byte), Sigs: make(chan syscall.Signal, 4), Detach: make(chan struct{}, 1), Gone: f.Gone, Answers: make(chan map[string]any, 1),
		Cols: int(kit.Num(req["cols"], 0)), Rows: int(kit.Num(req["rows"], 0))}
	f.Reply(map[string]any{"ok": true})
	done := make(chan struct{})
	go func() { // what whoever typed sends: what it was given to read, kept until it is read; its signals, at once
		var kept [][]byte
		over, feed := false, t.Stdin
		for {
			var head []byte
			to := feed
			if len(kept) > 0 {
				head = kept[0]
			} else if over && feed != nil {
				close(feed)
				feed, to = nil, nil
			} else {
				to = nil
			}
			select {
			case m := <-f.Inbox:
				switch m.Kind {
				case kit.IN:
					kept = append(kept, m.Payload)
				case kit.EOF:
					over = true
				case kit.RESIZE: // its window changed size
					var size map[string]any
					if json.Unmarshal(m.Payload, &size) == nil {
						t.Resized(int(kit.Num(size["cols"], 0)), int(kit.Num(size["rows"], 0)))
					}
				case kit.SIGNAL:
					var said map[string]any
					_ = json.Unmarshal(m.Payload, &said)
					let, _ := said["detach"].(bool)
					leave, _ := said["leave"].(bool) // the command is being ended ( SIGTERM, SIGHUP ): the same, then it goes
					if let || leave {                // let go of the run: it is not stopped
						select {
						case t.Detach <- struct{}{}:
						default:
						}
						break
					}
					select {
					case t.Sigs <- syscall.SIGINT:
					default:
					}
				case kit.REPLY: // what it was asked ( the project's declarations )
					var got map[string]any
					if json.Unmarshal(m.Payload, &got) == nil {
						select {
						case t.Answers <- got:
						default:
						}
					}
				}
			case to <- head:
				kept = kept[1:]
			case <-f.Gone:
				return
			case <-done:
				return
			}
		}
	}()
	code := carriedOut(t, kit.Text(req["verb"]), kit.Strs(req["args"]), f)
	close(done)
	b, _ := json.Marshal(map[string]any{"code": code})
	f.Out(kit.EXIT, b)
}

// carriedOut: the command, and what it ended with -- a command that panics is said to whoever typed it, its stack in this agent's
// log, and ends: its terminal would otherwise wait for an end that never comes
func carriedOut(t *reach.Term, verb string, args []string, f *reach.FarChan) (code int) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "errand %s %v: %v\n%s\n", verb, args, r, debug.Stack())
			f.Out(kit.ERR, []byte(fmt.Sprintf("errand: an error of errand's own, in `errand %s`: %v ( its stack: %s )\n", verb, r, "the log of this machine's agent")))
			code = 70
		}
	}()
	return CarryOut(t, verb, args)
}
