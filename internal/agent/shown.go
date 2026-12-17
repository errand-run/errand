package agent

import (
	"bytes"
	"path/filepath"
	"strings"

	"github.com/errand-run/errand/internal/filesync"
)

// What a run of this machine says of its place is said of the project ( ADR 0046 ): a path of a traceback is one a person, or
// an editor, opens, and it must be the file itself, not the copy the run read. Said so wherever it is read: on the terminal,
// on the run's page, in its files.

// shown passes what a run writes, the paths of its place made the project's. What is not text goes as it is.
type shown struct {
	from, to []byte // the directory of the place, the one the project is in: each with its last `/`
	held     []byte // the end of what came, which may be the beginning of `from`
	binary   bool
}

// shownOf: for a run in `root`; nil when it is in no place of this machine, and nothing is to be changed
func shownOf(root string) []*shown {
	live := filesync.LiveOf(root)
	if live == "" {
		return nil
	}
	from, to := placePrefixes(root, live)
	sep := string(filepath.Separator)
	out := []*shown{{from: []byte(from + sep), to: []byte(strings.TrimSuffix(to, sep) + sep)}}
	if real, err := filepath.EvalSymlinks(from); err == nil && real != from { // ( as a program that asks for real paths says it )
		out = append([]*shown{{from: []byte(real + sep), to: out[0].to}}, out...)
	}
	return out
}

func (s *shown) pass(b []byte) []byte {
	if s.binary = s.binary || bytes.IndexByte(b, 0) >= 0; s.binary {
		b = append(s.held, b...)
		s.held = nil
		return b
	}
	b = bytes.ReplaceAll(append(s.held, b...), s.from, s.to)
	s.held = nil
	for n := min(len(b), len(s.from)-1); n > 1; n-- { // ( one character alone is no beginning: a prompt may end with it )
		if bytes.HasSuffix(b, s.from[:n]) {
			s.held = append([]byte{}, b[len(b)-n:]...)
			return b[:len(b)-n]
		}
	}
	return b
}

// end: what was held back, nothing more coming
func (s *shown) end() []byte {
	b := s.held
	s.held = nil
	return b
}

// passed: through each, in order; `over`: nothing comes after
func passed(through []*shown, b []byte, over bool) []byte {
	for _, s := range through {
		b = s.pass(b)
		if over {
			b = append(b, s.end()...)
		}
	}
	return b
}
