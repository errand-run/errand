package agent

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/reach"
)

// aGuest: a Windows up, its command gone, whose agent answers what `answer` says when asked how many runs it has
func aGuest(t *testing.T, answer func() (int, error)) *vmMachine {
	return &vmMachine{a: makePlace(t.TempDir(), 60, "", ""), want: reach.VmWant{Keep: "1"}, state: "ready", last: time.Now(),
		changed: make(chan struct{}), quit: make(chan struct{}), runs: answer}
}

func (m *vmMachine) stateNow() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// a run handed to a Windows goes on once its command went: a guest too busy to answer is not one that runs nothing,
// and the machine is neither stopped nor offered to a computation of this machine for it ( seen: a run of two hours
// lost, its guest's cpus all compiling, a few seconds after its command was killed )
func TestAWindowsWithARunInsideStaysUp(t *testing.T) {
	defer func(was time.Duration) { vmBusyEvery = was }(vmBusyEvery)
	vmBusyEvery = 50 * time.Millisecond
	var mu sync.Mutex
	runs, silent := 0, errors.New("no answer to hello within 60 s ( timed out )")
	m := aGuest(t, func() (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return runs, silent
	})
	m.handing(map[string]any{"op": "launch"})
	why := make(chan string, 1)
	go func() { why <- m.keepUp(nil, make(chan struct{})) }()
	select { // for longer than it is kept unused
	case w := <-why:
		t.Fatalf("a run inside, and it stopped: %s", w)
	case <-time.After(2500 * time.Millisecond):
	}
	if s := m.stateNow(); s != "busy" { // ( busy: its claim is firm, never asked to give way )
		t.Errorf("a run inside, and it is %q", s)
	}
	mu.Lock()
	runs, silent = 0, nil // it answers again: its run ended
	mu.Unlock()
	select {
	case w := <-why:
		if !strings.Contains(w, "unused") {
			t.Errorf("why it stopped: %s", w)
		}
	case <-time.After(5 * time.Second):
		m.stop()
		t.Fatal("its run ended, and it was kept")
	}
}

// what is only kept warm is not kept for good by a guest that does not answer: when nothing was handed to it, or when
// it has said nothing for too long
func TestASilentWindowsIsNotKeptForGood(t *testing.T) {
	silent := errors.New("the machine it goes through went")
	m := aGuest(t, func() (int, error) { return 0, silent })
	m.used = true
	if m.guestBusy() {
		t.Error("nothing was handed to it, and its silence kept it")
	}
	m.handing(map[string]any{"op": "launch"})
	now := time.Now()
	if !m.heard(0, silent, now) || !m.heard(0, silent, now.Add(vmGuestSilent/2)) {
		t.Error("a run handed to it, and its silence let it go")
	}
	if m.heard(0, silent, now.Add(vmGuestSilent+time.Second)) {
		t.Error("silent for good, and kept")
	}
	if !m.heard(2, nil, now) || m.heard(0, nil, now) || m.heard(0, silent, now) {
		t.Error("what it answered was not what was kept")
	}
}
