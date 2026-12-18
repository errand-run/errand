package command

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/errand-run/errand/internal/data"
	"github.com/errand-run/errand/internal/filesync"
	"github.com/errand-run/errand/internal/reach"
)

// An image made on one machine and used on another goes through this one, which can reach both, and stops nowhere on the way
// ( ADR 0057 ): it is sent on as it arrives. What arrived is kept here until it is where it goes, for a cut to be taken up
// from, on either side.

// relayed: the image `remote` of the builder `lb` leads to, sent on to `destImage` on `dest` as it is brought into `file` here
func relayed(t *reach.Term, say func(string), lb *reach.Link, builder reach.HostSpec, remote, file string, dest *reach.HostSpec, l *reach.Link, destImage string) (*reach.Link, error) {
	m, err := (data.LinkSource{L: lb, Path: remote, OfCopy: true}).Look(false)
	if err != nil {
		return l, err
	}
	if m.Kind != "file" || len(m.Files) != 1 {
		return l, fmt.Errorf("%s is not a file on %s", remote, builder.Host)
	}
	whole := m.Files[0]
	in := arriving{file: file, tag: fmt.Sprintf("%d-%d", whole.Size, whole.Mtime), whole: whole.Size, ended: make(chan struct{})}
	go func() {
		defer close(in.ended)
		_, in.err = takenUp(t, say, path.Base(remote)+" from "+builder.Host, func() (*reach.Link, error) { return reach.LinkTo(t, &builder) }, lb,
			func(lb *reach.Link) error { return pullTakingUp(t, lb, remote, file, builder.Host) })
	}()
	g := filesync.Growing{Size: whole.Size, Mtime: whole.Mtime, More: in.more(t), Open: in.open}
	l, err = takenUp(t, say, path.Base(destImage)+" to "+dest.Host, func() (*reach.Link, error) { return reach.LinkTo(t, dest) }, l,
		func(l *reach.Link) error {
			done := t.Working("work", "↑ relay "+path.Base(destImage)+" "+builder.Host+" → "+dest.Host)
			defer done()
			return filesync.SendGrowing(l, file, path.Base(destImage), path.Dir(destImage), g, nil)
		})
	<-in.ended
	return l, errors.Join(err, in.err)
}

// arriving: a file being brought here, read as it comes
type arriving struct {
	file, tag string
	whole     int64         // its size, once arrived
	ended     chan struct{} // the bringing is over; `err` says how
	err       error
}

// part: where it is while it comes, as `pullTakingUp` writes it
func (a *arriving) part() string { return a.file + "." + a.tag + ".part" }

// size: what has arrived, -1 for nothing yet
func (a *arriving) size() int64 {
	for _, p := range []string{a.part(), a.file} {
		if st, err := os.Stat(p); err == nil {
			return st.Size()
		}
	}
	return -1
}

// open: the file as it arrives, or as it is once arrived
func (a *arriving) open() (*os.File, error) {
	if f, err := os.Open(a.part()); err == nil {
		return f, nil
	}
	return os.Open(a.file)
}

// more: waits until more than `have` has arrived -> why nothing more will
func (a *arriving) more(t *reach.Term) func(have int64) error {
	return func(have int64) error {
		for have < a.whole {
			select {
			case <-a.ended:
				if a.err != nil {
					return a.err
				}
				if a.size() <= have {
					return fmt.Errorf("%s ended short", filepath.Base(a.file))
				}
				return nil
			case <-t.Sigs:
				return reach.ErrStopped
			case <-time.After(200 * time.Millisecond):
				if a.size() > have {
					return nil
				}
			}
		}
		return nil
	}
}
