package draw

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

type written struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (w *written) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *written) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// drawn: what a run's frames are on the screen of whoever drives, colours apart
func drawn(t *testing.T, chunks ...string) string {
	t.Helper()
	out := &written{}
	r := NewRenderer(out, out)
	r.Frame(kit.NOTE, []byte(`{"mode":{"drawn":true}}`))
	for _, c := range chunks {
		r.Frame(kit.OUT, []byte(c))
	}
	r.Frame(kit.EXIT, []byte(`{"code":0}`))
	return out.String()
}

const anError = "error[n3]      | operands\n message       | `+` does not apply\n at            | p.tl:2:5-6\n source        | 2 | a + b\n help          | convert it\n"

func TestChanRecordsAreDrawnOnTheTerminal(t *testing.T) {
	want := "    │ p.tl:2:5: error[operands]: `+` does not apply\n" +
		"    │   2 | a + b\n" +
		"    │     |     ^\n" +
		"    │   help: convert it\n"
	if got := drawn(t, anError); got != want {
		t.Errorf("an error:\n%q\nwant\n%q", got, want)
	}
	// the same, cut anywhere
	for _, size := range []int{1, 3, 7} {
		var pieces []string
		for s := anError; s != ""; s = s[min(size, len(s)):] {
			pieces = append(pieces, s[:min(size, len(s))])
		}
		if got := drawn(t, pieces...); got != want {
			t.Errorf("cut every %d bytes:\n%q", size, got)
		}
	}
}

func TestWhatIsNotChanPasses(t *testing.T) {
	in := "plain\n\n  indented | not a record\n| a | table |\nName: \r10%\r20%\n"
	want := "    │ plain\n    │\n    │   indented | not a record\n    │ | a | table |\n    │ Name: \r    │ 10%\r    │ 20%\n"
	if got := drawn(t, in); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	// blank lines around a record are the run's, those inside it are not
	if got := drawn(t, "step | a\n done | 1/2\n\n\nafter\n"); !strings.HasSuffix(got, "1/2\n    │\n    │\n    │ after\n") || !strings.HasPrefix(got, "    │ step: a  [") {
		t.Errorf("blanks: %q", got)
	}
}

func TestNothingIsHeldWhileARunIsQuiet(t *testing.T) {
	for in, want := range map[string]string{"step | halfway\n": "    │ step: halfway\n", "Password": "    │ Password"} {
		out := &written{}
		r := NewRenderer(out, out)
		r.Frame(kit.NOTE, []byte(`{"mode":{"drawn":true}}`))
		r.Frame(kit.OUT, []byte(in))
		if got := out.String(); got != "" {
			t.Errorf("%q: drawn before it could be told: %q", in, got)
		}
		for start := time.Now(); out.String() != want && time.Since(start) < 3*time.Second; {
			time.Sleep(10 * time.Millisecond)
		}
		if got := out.String(); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
		r.Close()
	}
}

// a prompt and what follows it: each byte once
func TestAPromptIsWrittenOnce(t *testing.T) {
	if got := drawn(t, "name? ", "name", " then\n", "Name", ": x\n"); got != "    │ name? name then\n    │ Name: x\n" {
		t.Errorf("%q", got)
	}
}

func TestOffADrawnTerminalChanStaysAsWritten(t *testing.T) {
	out := &written{}
	r := NewRenderer(out, out)
	r.Frame(kit.OUT, []byte(anError))
	if got := out.String(); got != anError {
		t.Errorf("%q", got)
	}
}

func TestAPositionIsALinkWhenItsFileIsHere(t *testing.T) {
	for here, want := range map[bool]bool{true: true, false: false} {
		out := &written{}
		r := NewRenderer(out, out)
		r.LinkFiles("/w", "editor://{abs}:{line}:{col}", func(string) bool { return here })
		r.Frame(kit.NOTE, []byte(`{"mode":{"drawn":true,"color":true}}`))
		r.Frame(kit.OUT, []byte(anError))
		r.Frame(kit.EXIT, []byte(`{"code":0}`))
		if got := strings.Contains(out.String(), "\x1b]8;;editor:///w/p.tl:2:5\x1b\\"); got != want {
			t.Errorf("here %v: %q", here, out.String())
		}
	}
}
