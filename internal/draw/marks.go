package draw

import (
	"bytes"
	"io"
)

// What a run writes to be read by errand ( `errand.row`'s mark, ADR 0032: an escape a terminal reads to its end and
// shows nothing of, then the line as it reads ), taken out of what goes where no terminal hides it: a file, a pipe.
var (
	rowMark = []byte("\x1b]errand-row;")
	rowEnd  = []byte{0x07}
)

// WithoutMarks: `w`, the marks of rows left out -- also those cut between two writes
func WithoutMarks(w io.Writer) io.Writer { return &unmarked{w: w} }

type unmarked struct {
	w    io.Writer
	in   bool   // inside a mark
	held []byte // the start of what may be a mark, until what follows says
}

func (u *unmarked) Write(p []byte) (int, error) {
	b := append(u.held, p...)
	u.held = nil
	var out []byte
	for len(b) > 0 {
		if u.in {
			i := bytes.Index(b, rowEnd)
			if i < 0 {
				b = nil
				break
			}
			b, u.in = b[i+1:], false
			continue
		}
		if i := bytes.Index(b, rowMark); i >= 0 {
			out = append(out, b[:i]...)
			b, u.in = b[i+len(rowMark):], true
			continue
		}
		keep := 0 // the end that begins like a mark is held
		for n := min(len(b), len(rowMark)-1); n > 0; n-- {
			if bytes.HasSuffix(b, rowMark[:n]) {
				keep = n
				break
			}
		}
		out = append(out, b[:len(b)-keep]...)
		u.held = append([]byte(nil), b[len(b)-keep:]...)
		b = nil
	}
	if len(out) > 0 {
		if _, err := u.w.Write(out); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}
