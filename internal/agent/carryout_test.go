package agent

import (
	"os"
	"strings"
	"testing"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
)

// a command that panics ends: what typed it is told so, and given its end -- it would otherwise wait for it for ever
func TestACommandThatPanicsEnds(t *testing.T) {
	saved := CarryOut
	defer func() { CarryOut = saved }()
	CarryOut = func(*reach.Term, string, []string) int { var m map[string]int; m["x"] = 1; return 0 }
	var said []string
	var kinds []byte
	f := &reach.FarChan{Inbox: make(chan reach.LinkMsg), Gone: make(chan struct{}), Said: make(chan struct{})}
	f.Out = func(kind byte, payload []byte) { kinds, said = append(kinds, kind), append(said, string(payload)) }
	stderr := os.Stderr
	os.Stderr, _ = os.Open(os.DevNull)
	defer func() { os.Stderr = stderr }()
	(&Place{}).serveCommand(map[string]any{"verb": "run"}, f)
	if n := len(kinds); n < 3 || kinds[n-2] != kit.ERR || !strings.Contains(said[n-2], "an error of errand's own") || kinds[n-1] != kit.EXIT || said[n-1] != `{"code":70}` {
		t.Errorf("%v %q", kinds, said)
	}
}
