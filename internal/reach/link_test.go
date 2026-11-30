package reach

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

type nowhere struct{}

func (nowhere) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }
func (nowhere) Close() error              { return nil }

// a request that could not be sent is said at once, not waited for
func TestUnsentIsSaid(t *testing.T) {
	r, _ := io.Pipe()
	l := NewLink(r, nowhere{}, "test")
	done := make(chan error, 1)
	go func() { _, err := l.Ask(map[string]any{"op": "x"}); done <- err }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "could not be sent") {
			t.Fatalf("got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the unsent request is waited for")
	}
}

type sink struct{}

func (sink) Write(b []byte) (int, error) { return len(b), nil }
func (sink) Close() error                { return nil }

// a channel nobody reads loses what comes: whoever comes back to it hears so, and the others are not held
func TestUnreadIsSaid(t *testing.T) {
	was := unread
	unread = 50 * time.Millisecond
	defer func() { unread = was }()
	r, w := io.Pipe()
	l := NewLink(r, sink{}, "test")
	slow, other := l.Open(map[string]any{"op": "watch"}), l.Open(map[string]any{"op": "y"})
	go func() {
		for i := 0; i < 70; i++ { // more than its inbox holds
			_, _ = w.Write(kit.Frame(slow.ch, kit.NOTE, []byte("{}")))
		}
		_, _ = w.Write(kit.Frame(other.ch, kit.REPLY, []byte(`{"ok":true}`)))
	}()
	if _, err := other.Reply(); err != nil {
		t.Fatalf("the other channel: %v", err)
	}
	for {
		_, _, err := slow.Recv()
		if err != nil {
			if !strings.Contains(err.Error(), "lost on the way") {
				t.Fatalf("got %v", err)
			}
			return
		}
	}
}
