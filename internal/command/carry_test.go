package command

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/errand-run/errand/internal/data"
	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/reach"
)

// a link to an agent that serves what a carry asks ( `data_look`, `data_read`, `receive` ), cut when `cut` bytes have
// crossed in either way ( 0: never ). -> the link, and how many bytes went each way
type wire struct {
	l           *reach.Link
	down, up    atomic.Int64 // far -> near, near -> far
	cut         int64
	once        sync.Once
	nearW, farW *io.PipeWriter
}

func (w *wire) counting(to io.WriteCloser, n *atomic.Int64) io.WriteCloser {
	return closer{to, writerFunc(func(b []byte) (int, error) {
		if w.cut > 0 && n.Add(int64(len(b))) > w.cut {
			w.once.Do(func() { w.nearW.Close(); w.farW.Close() })
			return 0, io.ErrClosedPipe
		}
		if w.cut == 0 {
			n.Add(int64(len(b)))
		}
		return to.Write(b)
	})}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }

type closer struct {
	c io.Closer
	w io.Writer
}

func (c closer) Write(b []byte) (int, error) { return c.w.Write(b) }
func (c closer) Close() error                { return c.c.Close() }

func newWire(t *testing.T, cut int64) *wire {
	w := &wire{cut: cut}
	nearR, farW := io.Pipe()
	farR, nearW := io.Pipe()
	w.nearW, w.farW = nearW, farW
	go reach.ServeLink(farR, w.counting(farW, &w.down), func(req map[string]any, f *reach.FarChan) {
		switch kit.Text(req["op"]) {
		case "data_look":
			data.ServeLook(req, f)
		case "data_read":
			data.ServeRead(req, f)
		case "receive":
			s := filesync.NewSyncChan(req, f.Out, nil, nil)
			go func() {
				for {
					select {
					case m := <-f.Inbox:
						if m.Kind == kit.IN {
							s.Put(m.Payload)
						} else {
							s.Leave()
						}
					case <-f.Gone:
						s.Leave()
						return
					case <-s.Done:
						return
					}
				}
			}()
			s.Run()
		}
	})
	if err := reach.AwaitHello(nearR); err != nil {
		t.Fatal(err)
	}
	w.l = reach.NewLink(nearR, w.counting(nearW, &w.up), "far")
	t.Cleanup(w.l.Close)
	return w
}

// An image carried from its builder to where it is used, and the connection lost on the way, each way: the carry is
// taken up again on a new connection, from where it stopped -- nothing to launch again, and what came is not sent again.
func TestACutCarryIsTakenUp(t *testing.T) {
	dir := t.TempDir()
	image := make([]byte, 16<<20) // in blocks of 1 MiB; random, so that no codec makes it small on the way
	_, _ = rand.Read(image)
	builder := filepath.Join(dir, "builder", "torch.sif")
	_ = os.MkdirAll(filepath.Dir(builder), 0o755)
	if err := os.WriteFile(builder, image, 0o644); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(dir, "stage", "torch.sif")
	_ = os.MkdirAll(filepath.Dir(stage), 0o755)
	term := &reach.Term{Sigs: make(chan syscall.Signal)}
	said := []string{}
	say := func(s string) { said = append(said, s) }

	// from the builder: cut after 5 MiB, then a new connection
	first := newWire(t, 5<<20)
	var again *wire
	_, err := takenUp(term, say, "torch.sif from lmo", func() (*reach.Link, error) { again = newWire(t, 0); return again.l, nil }, first.l,
		func(l *reach.Link) error { return pullTakingUp(term, l, builder, stage, "lmo") })
	if err != nil {
		t.Fatalf("not taken up: %v ( said %v )", err, said)
	}
	if got, _ := os.ReadFile(stage); !bytes.Equal(got, image) {
		t.Fatalf("brought %d bytes, not the image", len(got))
	}
	if again == nil || len(said) != 1 {
		t.Fatalf("no new connection, or not said: %v", said)
	}
	if n := again.down.Load(); n > int64(len(image))-(3<<20) {
		t.Errorf("the new connection brought %d bytes again: it began over", n)
	}
	// brought already: a carry launched again does not bring it again
	idle := newWire(t, 0)
	if err := pullTakingUp(term, idle.l, builder, stage, "lmo"); err != nil || idle.down.Load() > 1<<14 {
		t.Errorf("brought again: %v, %d bytes", err, idle.down.Load())
	}

	// to where it is used, over an image already there ( kept as .prev ): cut after 5 MiB, then a new connection
	dest := filepath.Join(dir, "jz")
	_ = os.MkdirAll(dest, 0o755)
	_ = os.WriteFile(filepath.Join(dest, "torch.sif"), []byte("the old one"), 0o644)
	first = newWire(t, 5<<20)
	again, said = nil, nil
	_, err = takenUp(term, say, "torch.sif to jz", func() (*reach.Link, error) { again = newWire(t, 0); return again.l, nil }, first.l,
		func(l *reach.Link) error { return filesync.SendTakingUp(l, stage, dest, nil) })
	if err != nil {
		t.Fatalf("not taken up: %v ( said %v )", err, said)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "torch.sif")); !bytes.Equal(got, image) {
		t.Fatalf("sent %d bytes, not the image", len(got))
	}
	if prev, _ := os.ReadFile(filepath.Join(dest, "torch.sif.prev")); string(prev) != "the old one" {
		t.Errorf("the one it replaced: %q", prev)
	}
	if again == nil || again.up.Load() > int64(len(image))-(3<<20) {
		t.Errorf("the new connection sent it all again")
	}
	if ents, _ := os.ReadDir(dest); len(ents) != 2 {
		t.Errorf("left there: %v", ents)
	}
}
